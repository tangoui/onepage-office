package shell

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/store"
	"onepage-office/internal/perfmeasure"
)

func TestAISentStatusSurvivesStopBeforePost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := ai.Client{Provider: ai.Provider{Endpoint: server.URL, Model: "mock"}}
	plan, err := ai.Prepare("en", ai.Task{Operation: ai.Summarize}, []ai.Section{{Text: "source"}}, ai.DefaultContextTokens)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entry := &aiResult{sequence: 1}
	chat := &aiConversation{active: entry, cancel: cancel}
	var callbacks []func()
	post := func(fn func()) { callbacks = append(callbacks, fn) }
	runAIChat(ctx, post, chat, entry, aiSettingsServices{}, store.AISettings{}, client, plan, "configured.example")
	if len(callbacks) == 0 || chat.host != "" {
		t.Fatal("expected a dispatch callback waiting for the UI thread")
	}
	chat.stop()
	for _, apply := range callbacks {
		apply()
	}
	if chat.host != "configured.example" || chat.lastSent != entry.sequence {
		t.Fatalf("stop discarded remote dispatch status: %q, %d", chat.host, chat.lastSent)
	}
	if entry.errorKey != "ai.canceled" || entry.complete || entry.output.Len() != 0 {
		t.Fatal("queued result overwrote the canceled request")
	}
}

func TestAIStreamDoesNotRepaginateWord(t *testing.T) {
	deltas := make(chan string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for {
			select {
			case delta, ok := <-deltas:
				if !ok {
					fmt.Fprint(w, "data: [DONE]\n\n")
					return
				}
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", delta)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	defer server.Close()
	d, s := wordAIDriver(t, false)
	defer s.closeAIConversation(s.ws.Active())
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.Providers = []ai.Provider{{ID: "test", Endpoint: server.URL, Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	view := s.activeDocument()
	s.setWordView(view, wordWeb)
	s.beginAI(ai.Polish, "")
	d.Settle()
	editor := view.editor
	page, web := editor.Layout, editor.VisibleLayout()
	if page == web || page.PaginationPasses() == 0 || web.PaginationPasses() == 0 {
		t.Fatal("expected both page and web layouts to be initialized")
	}
	pagePasses, webPasses := page.PaginationPasses(), web.PaginationPasses()
	revision := editor.Revision()

	aiClick(t, d, "ai.send")
	for i := range 10 {
		delta := fmt.Sprintf("delta%02d ", i)
		select {
		case deltas <- delta:
		case <-time.After(2 * time.Second):
			t.Fatal("stream did not accept another delta")
		}
		waitAISidebarText(t, d, delta)
		d.Scroll(geom.Pt(630, 370), 12)
	}
	close(deltas)
	chat := s.aiChats[s.ws.Active()]
	deadline := time.Now().Add(2 * time.Second)
	for chat.active != nil && time.Now().Before(deadline) {
		d.Frame()
		time.Sleep(time.Millisecond)
	}
	if chat.active != nil || len(chat.entries) != 1 || !chat.entries[0].complete {
		t.Fatal("stream did not finish")
	}
	if editor.Revision() != revision || editor.Layout != page || editor.VisibleLayout() != web ||
		page.PaginationPasses() != pagePasses || web.PaginationPasses() != webPasses {
		t.Fatalf("stream changed DOCX layout: page %d -> %d, web %d -> %d",
			pagePasses, editor.Layout.PaginationPasses(), webPasses, editor.VisibleLayout().PaginationPasses())
	}
	t.Logf("10 SSE deltas plus scrolling: page pagination passes %d -> %d, web %d -> %d",
		pagePasses, page.PaginationPasses(), webPasses, web.PaginationPasses())
}

func TestAIPreparationCanStopBeforePreview(t *testing.T) {
	d, s := wordAIDriver(t, false)
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.Providers = []ai.Provider{{ID: "test", Endpoint: "http://localhost:11434/v1", Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 1)
	s.pdf.post = func(fn func()) { posted <- fn }
	chat := s.openAIConversation(s.ws.Active())
	defer chat.discardDraft()
	chat.draft = &aiDraft{operation: ai.Summarize, input: aiInput{
		task: ai.Task{Operation: ai.Summarize},
		load: func(ctx context.Context) ([]ai.Section, error) {
			<-ctx.Done()
			return []ai.Section{{Text: "stale source"}}, ctx.Err()
		},
	}}
	s.prepareAIDraft(chat)
	d.Settle()
	waitAISidebarText(t, d, i18n.T("ai.preparing"))
	if _, found := d.A11yFind(a11y.RoleButton, i18n.T("ai.send")); found {
		t.Fatal("Send was available while preparing")
	}
	aiClick(t, d, "ai.stop")
	select {
	case completion := <-posted:
		completion()
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not cancel the loader")
	}
	if chat.draft != nil {
		t.Fatal("canceled preparation restored its draft")
	}
}

func TestAIWordSummaryPreparationTiming(t *testing.T) {
	path := os.Getenv("ONEPAGE_AI_DOCX_FIXTURE")
	if path == "" {
		t.Skip("set ONEPAGE_AI_DOCX_FIXTURE to the 200-page performance fixture")
	}
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.DOC)
	s.ws.Active().Payload = newWordDocumentFor(doc)
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.Providers = []ai.Provider{{ID: "timing", Endpoint: "http://localhost:11434/v1", Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 1)
	s.pdf.post = func(fn func()) { posted <- fn }
	run := false
	var samples []time.Duration
	d := ui.NewDriver(func(c *ui.Context) {
		s.Draw(c)
		if run {
			run = false
			start := time.Now()
			s.beginAI(ai.Summarize, "")
			samples = append(samples, time.Since(start))
		}
	}, ui.DriverOptions{Width: 1400, Height: 900})
	d.Settle()
	for range 50 {
		run = true
		d.Frame()
		select {
		case completion := <-posted:
			completion()
		case <-time.After(2 * time.Second):
			t.Fatal("background summary preview did not finish")
		}
		draft := s.aiChats[s.ws.Active()].draft
		if !draft.ready || draft.plan.RequestCount() != 10 || len(draft.input.sections) != 200 {
			t.Fatalf("wrong plan: ready=%v sends=%d sections=%d", draft.ready, draft.plan.RequestCount(), len(draft.input.sections))
		}
	}
	summary := perfmeasure.Summarize(samples)
	t.Logf("summary UI action N=%d P50=%s P95=%s P99=%s", summary.N, summary.P50, summary.P95, summary.P99)
}
