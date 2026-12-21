package shell

import (
	"context"
	"errors"
	"github.com/tangoui/tango/ui"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
)

// aiFormat binds the shared sidebar to the active document. Capture runs on
// the UI thread and returns source text or a loader that owns its captured
// inputs. Only the UI thread may invoke the write actions.
type aiFormat interface {
	eligible(ai.Operation) bool
	capture(ai.Operation, string) (aiInput, error)
}

type aiInput struct {
	sourceCurrent func() bool
	recapture     func() (aiInput, error)
	task          ai.Task
	sections      []ai.Section
	load          func(context.Context) ([]ai.Section, error)
	sample        string
	write         aiWriteback
	review        func(context.Context, string) (string, error)
	notice        string
	locale        string
	pdf           *pdfAIInput
}

type aiWriteback struct {
	valid           func() bool
	replace, insert func(string) bool
	insertLabel     string
	target          string
}

type aiConversation struct {
	markdownView  *aiView
	lastSent      int
	open          bool
	markdown      bool
	draft         *aiDraft
	entries       []*aiResult
	active        *aiResult
	cancel        context.CancelFunc
	host          string
	scrollEnd     bool
	questionState *ui.Signal[string]
}

func (d *aiConversation) questionSignal() *ui.Signal[string] {
	return formSignal(&d.questionState)
}

type aiDraft struct {
	prepareCancel context.CancelFunc
	format        aiFormat
	operation     ai.Operation
	input         aiInput
	provider      ai.Provider
	plan          ai.Plan
	ready         bool
	errorKey      string
	form          *ui.Signal[aiDraftFormValues]
}

type aiDraftFormValues struct {
	instruction string
	trust       bool
}

func (d *aiDraft) instructionSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *aiDraftFormValues) *string { return &v.instruction })
}

func (d *aiDraft) trustSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *aiDraftFormValues) *bool { return &v.trust })
}

type aiResult struct {
	sequence       int
	operation      ai.Operation
	input          aiInput
	output         strings.Builder
	errorKey       string
	current, total int
	complete       bool
	written        bool
	pages          []int
	preview        string
}

func (s *Shell) aiEnabled() bool { return !s.st.Policy().DisableAI }

func (s *Shell) aiFor(doc *workspace.Doc) aiFormat {
	if !s.aiEnabled() {
		return nil
	}
	switch doc.Kind {
	case kind.DOC:
		if view := s.activeDocument(); view != nil && view.editor != nil && !doc.PartialContent {
			return wordAI{shell: s, doc: doc, view: view}
		}
	case kind.PDF:
		if view, ok := doc.Payload.(*pdfDocument); ok && view.Session != nil && !view.closed && len(view.Sizes) > 0 {
			return pdfAI{shell: s, doc: doc, view: view}
		}
	case kind.XLS:
		if x, ok := doc.Payload.(*xlsDocument); ok && x.book != nil && !doc.PartialContent {
			return workbookAI{shell: s, x: x}
		}
	}
	return nil
}

func (s *Shell) openAIConversation(doc *workspace.Doc) *aiConversation {
	if s.aiChats == nil {
		s.aiChats = make(map[*workspace.Doc]*aiConversation)
	}
	chat := s.aiChats[doc]
	if chat == nil {
		chat = &aiConversation{}
		s.aiChats[doc] = chat
	}
	if !chat.open {
		chat.open = true
		s.changed()
	}
	return chat
}

func (s *Shell) closeAIConversation(doc *workspace.Doc) {
	if chat := s.aiChats[doc]; chat != nil {
		chat.stop()
		chat.discardDraft()
		if view := chat.markdownView; view != nil && view.cancel != nil {
			view.cancel()
		}
		delete(s.aiChats, doc)
	}
	if s.pdf.ai.word != nil && doc.Payload == s.pdf.ai.word {
		s.pdf.ai.word = nil
	}
}

func (s *Shell) beginAI(operation ai.Operation, arg string) {
	doc := s.ws.Active()
	format := s.aiFor(doc)
	fromCellMenu := operation == ai.ExplainFormula && arg != ""
	if format == nil || operation != "" && !fromCellMenu && !format.eligible(operation) {
		return
	}
	chat := s.openAIConversation(doc)
	chat.markdown = false
	if operation == "" || chat.active != nil {
		return
	}
	defer s.changed()
	chat.discardDraft()
	chat.draft = &aiDraft{format: format, operation: operation, form: ui.NewSignal(aiDraftFormValues{instruction: arg})}
	if !aiNeedsInstruction(operation) || strings.TrimSpace(arg) != "" {
		s.prepareAIDraft(chat)
	}
	chat.scrollEnd = true
}

func aiNeedsInstruction(operation ai.Operation) bool {
	return operation == ai.Custom || operation == ai.Question || operation == ai.Formula
}

func (s *Shell) prepareAIDraft(chat *aiConversation) {
	draft := chat.draft
	if draft.prepareCancel != nil {
		return
	}
	draft.ready = false
	draft.errorKey = ""
	draft.trustSignal().Set(false)
	provider := aiDefaultProvider(s.st.Settings().AI)
	endpoint, err := ai.NormalizeEndpoint(provider.Endpoint)
	if err != nil || strings.TrimSpace(provider.Model) == "" {
		return
	}
	draft.provider = provider
	draft.provider.Endpoint = endpoint
	if draft.input.task.Operation == "" {
		draft.input, err = draft.format.capture(draft.operation, draft.instructionSignal().Peek())
		if err != nil {
			draft.errorKey = aiChatError(err)
			return
		}
	}
	if draft.input.recapture != nil && !draft.input.sourceCurrent() {
		fresh, err := draft.input.recapture()
		if err != nil {
			draft.errorKey = aiChatError(err)
			return
		}
		draft.input = fresh
	}
	locale := i18n.Locale()
	apply := func(input aiInput, plan ai.Plan, err error) {
		if err != nil {
			draft.errorKey = aiChatError(err)
			return
		}
		draft.input, draft.plan, draft.ready = input, plan, true
	}
	input := draft.input
	if input.load != nil && s.pdf.post != nil {
		parent := s.aiServices.window
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		draft.prepareCancel = cancel
		post := s.pdf.post
		go func() {
			input, plan, err := prepareAIInput(ctx, input, locale, provider.ContextTokens)
			post(func() {
				if chat.draft != draft || ctx.Err() != nil {
					return
				}
				cancel()
				draft.prepareCancel = nil
				apply(input, plan, err)
			})
		}()
		return
	}
	if input.pdf != nil && input.load != nil {
		return
	}
	input, plan, err := prepareAIInput(context.Background(), input, locale, provider.ContextTokens)
	apply(input, plan, err)
}

func prepareAIInput(ctx context.Context, input aiInput, locale string, budget int) (aiInput, ai.Plan, error) {
	input.locale = locale
	if input.load != nil {
		sections, err := input.load(ctx)
		if err != nil {
			return input, ai.Plan{}, err
		}
		input.sections = sections
		input.load = nil
		if len(sections) > 0 {
			input.sample = sections[0].Text
			if sections[0].CSVPrefix != "" {
				input.sample = sections[0].CSVPrefix + "\n" + input.sample
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return input, ai.Plan{}, err
	}
	plan, err := ai.Prepare(locale, input.task, input.sections, budget)
	if input.pdf != nil && plan.Retrieved() {
		input.sample = plan.RetrievalPreview()
	}
	return input, plan, err
}

func (chat *aiConversation) discardDraft() {
	if chat.draft != nil && chat.draft.prepareCancel != nil {
		chat.draft.prepareCancel()
	}
	chat.draft = nil
}

func (s *Shell) retryAI(chat *aiConversation, result *aiResult) {
	if chat.active != nil {
		return
	}
	chat.discardDraft()
	chat.draft = &aiDraft{operation: result.operation, input: result.input}
	s.prepareAIDraft(chat)
	chat.scrollEnd = true
}

func (s *Shell) sendAI(chat *aiConversation) {
	draft := chat.draft
	post := s.pdf.post
	if !s.aiEnabled() || chat.active != nil || draft == nil || !draft.ready || post == nil {
		return
	}
	if draft.input.pdf != nil && !draft.input.pdf.valid() {
		draft.ready, draft.errorKey = false, "ai.pdfChanged"
		return
	}
	if draft.input.sourceCurrent != nil && !draft.input.sourceCurrent() {
		s.prepareAIDraft(chat)
		return
	}
	settings := s.st.Settings().AI
	current := aiDefaultProvider(settings)
	if endpoint, err := ai.NormalizeEndpoint(current.Endpoint); err == nil {
		current.Endpoint = endpoint
	}
	if current != draft.provider {
		s.prepareAIDraft(chat)
		return
	}
	remote := !ai.IsLocal(current.Endpoint)
	if remote && draft.trustSignal().Peek() && !slices.Contains(settings.TrustedIDs, current.ID) && current.ID != "" {
		if err := s.st.UpdateAI(func(v *store.AISettings) error {
			p := aiDefaultProvider(*v)
			endpoint, _ := ai.NormalizeEndpoint(p.Endpoint)
			if p.ID != current.ID || endpoint != current.Endpoint {
				return ai.ErrRequest
			}
			if !slices.Contains(v.TrustedIDs, current.ID) {
				v.TrustedIDs = append(v.TrustedIDs, current.ID)
			}
			return nil
		}); err != nil {
			draft.errorKey = "ai.errorTrust"
			return
		}
	}
	parent := s.aiServices.window
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	entry := &aiResult{sequence: len(chat.entries) + 1, operation: draft.operation, input: draft.input,
		total: draft.plan.RequestCount(), pages: draft.plan.SourcePages()}
	chat.entries = append(chat.entries, entry)
	chat.active, chat.cancel, chat.draft, chat.scrollEnd = entry, cancel, nil, true
	services, plan := s.aiServices, draft.plan
	host := ""
	if remote {
		endpoint, _ := url.Parse(current.Endpoint)
		host = endpoint.Hostname()
	}
	go runAIChat(ctx, post, chat, entry, services, settings, ai.Client{Provider: current, HTTP: s.aiHTTP}, plan, host)
}

func (chat *aiConversation) stop() {
	if chat.cancel != nil {
		chat.cancel()
		chat.active.errorKey = "ai.canceled"
		chat.active, chat.cancel = nil, nil
	}
}

func runAIChat(ctx context.Context, post func(func()), chat *aiConversation, entry *aiResult, services aiSettingsServices, settings store.AISettings, client ai.Client, plan ai.Plan, host string) {
	// Accumulate deltas behind one pending UI callback so a fast stream
	// cannot enqueue one full UI update for every token.
	var mu sync.Mutex
	var pending strings.Builder
	var scheduled bool
	var current int
	var sent, done, hasOutput bool
	var failure, preview string
	var reviewedValue string
	var answer strings.Builder
	citePDF := entry.input.pdf != nil && entry.operation == ai.Question
	pages := plan.Pages()
	var citation string
	if len(pages) > 0 {
		values := make([]string, len(pages))
		for i, page := range pages {
			values[i] = strconv.Itoa(page)
		}
		citation = "\n\n" + i18n.T("ai.sourcePages", "pages", strings.Join(values, ", "))
	}
	update := func(change func()) {
		mu.Lock()
		change()
		queue := !scheduled
		scheduled = true
		mu.Unlock()
		if !queue {
			return
		}
		post(func() {
			mu.Lock()
			output, step, finished, errorKey, dispatched, value := pending.String(), current, done, failure, sent, preview
			pending.Reset()
			scheduled = false
			mu.Unlock()
			if dispatched && host != "" && entry.sequence >= chat.lastSent {
				chat.host, chat.lastSent = host, entry.sequence
			}
			if chat.active != entry {
				return
			}
			entry.output.WriteString(output)
			entry.current = step
			if finished {
				entry.complete, entry.errorKey = errorKey == "", errorKey
				entry.preview = value
				chat.cancel()
				chat.active, chat.cancel = nil, nil
			}
		})
	}
	key, err := services.readKey(settings, client.Provider)
	if err == nil {
		client.APIKey = key
		if host != "" {
			ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
				if info.Err == nil {
					update(func() { sent = true })
				}
			}})
		}
		progress := func(step, _ int) {
			update(func() { current = step })
		}
		receive := func(delta string) {
			if citePDF {
				answer.WriteString(delta)
			}
			hasOutput = hasOutput || strings.TrimSpace(delta) != ""
			update(func() {
				sent = true
				pending.WriteString(delta)
			})
		}
		stream := client.Stream
		if entry.input.sourceCurrent != nil {
			stream = func(ctx context.Context, req ai.Request, delta func(string)) (ai.Usage, error) {
				if !entry.input.sourceCurrent() {
					return ai.Usage{}, sheet.ErrAISourceChanged
				}
				return client.Stream(ctx, req, delta)
			}
		}
		if entry.input.review == nil {
			err = plan.Run(ctx, stream, progress, receive)
		} else {
			var output string
			output, reviewedValue, err = reviewAIFormula(ctx, stream, client.Provider.ContextTokens, plan, entry.input, progress, func() {
				update(func() { sent = true })
			})
			if err == nil {
				receive(output)
			}
		}
		if err == nil && !hasOutput {
			err = ai.ErrProtocol
		}
	}
	var resultError string
	if err != nil {
		resultError = aiChatError(err)
	} else if citePDF {
		if _, valid := pdfAIAnswerSpans(answer.String(), entry.pages, false); !valid {
			resultError = "ai.pdfMissingCitation"
		}
	}
	update(func() {
		done = true
		if err == nil {
			preview = reviewedValue
			pending.WriteString(citation)
		}
		failure = resultError
	})
}

func aiChatError(err error) string {
	if key := workbookAIError(err); key != "" {
		return key
	}
	switch {
	case errors.Is(err, errAIPDFChanged):
		return "ai.pdfChanged"
	case errors.Is(err, errAIPDFCopy):
		return "pdf.find.thisDocumentDoesNotAllowCopying"
	case errors.Is(err, errAIPDFOCR):
		return "ai.pdfOCRError"
	}
	if errors.Is(err, ai.ErrContextLimit) {
		return "ai.errorContext"
	}
	if errors.Is(err, ai.ErrRequest) {
		return "ai.emptySource"
	}
	// Reuse the settings error catalogue. Service details may contain source
	// text or replies, so only the localized category is displayed.
	var state aiSettingsState
	state.applyProbe(aiTestModel, aiProbeResult{err: err})
	return state.status
}
