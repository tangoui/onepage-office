package ai

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const reservedTokens = 2000

// ErrContextLimit indicates that a task cannot fit the configured context.
var ErrContextLimit = errors.New("AI input exceeds the model context limit")

// EstimateTokens charges one token per CJK rune and a quarter token per
// other rune, with a ten percent safety margin rounded up.
func EstimateTokens(text string) int {
	return (tokenWeight(text)*11 + 39) / 40
}

func tokenWeight(text string) int {
	weight := 0
	for _, r := range text {
		weight += runeWeight(r)
	}
	return weight
}

func runeWeight(r rune) int {
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) {
		return 4
	}
	return 1
}

// Section is a caller-supplied document boundary such as a heading, page, or
// worksheet region. Page is the optional one-based source page.
type Section struct {
	Text      string
	Page      int
	CSVPrefix string // Metadata for an indivisible worksheet CSV record in Text.
}

// Plan is a prepared request or a sequence of requests for a single task.
// It is safe to reuse for retries and performs no I/O until Run is called.
type Plan struct {
	requests     []Request
	templates    map[Operation]string
	pages        []int
	retrieved    bool
	preview      string
	mergeFanout  int
	summaryLimit int
	mergeTask    Task
	characters   int
}

// Prepare selects the Chinese templates for Chinese locales and English
// templates otherwise. It reserves 2,000 tokens for generation, batches
// summaries at section boundaries, and retrieves question context locally.
func Prepare(locale string, task Task, sections []Section, contextLimit int) (Plan, error) {
	var plan Plan
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		plan.templates = chinesePrompts()
	} else {
		plan.templates = englishPrompts()
	}
	if plan.templates[task.Operation] == "" || task.Operation == summarizeSection || task.Operation == mergeSummaries ||
		task.Operation == questionPages || task.Operation == analyzeSection || task.Operation == mergeAnalyses {
		return Plan{}, ErrRequest
	}
	switch task.Operation {
	case Question, Custom, Formula, Translate:
		if strings.TrimSpace(task.Instruction) == "" {
			return Plan{}, ErrRequest
		}
	}
	if contextLimit == 0 {
		contextLimit = DefaultContextTokens
	}
	if contextLimit <= reservedTokens {
		return Plan{}, ErrContextLimit
	}
	budget := contextLimit - reservedTokens
	sections = slices.DeleteFunc(slices.Clone(sections), func(section Section) bool {
		return strings.TrimSpace(section.Text) == ""
	})
	if len(sections) == 0 && task.Operation != Formula && task.Operation != Continue {
		return Plan{}, ErrRequest
	}
	if task.Operation == Question || task.Operation == Translate {
		plan.pages = sourcePages(sections)
	}
	task.pageCitations = task.Operation == Question && len(plan.pages) > 0
	// Translation may grow in the target language. Leave extra space
	// for the output when the caller supplies PDF pages.
	if task.Operation == Translate && len(plan.pages) > 0 {
		plan.pages = nil
		return plan.prepareTranslation(task, sections, min(budget, reservedTokens/2))
	}
	full := joinSections(sections)
	if task.Operation == AnalyzeRange {
		full = joinCSVSections(sections)
	}
	request := promptRequest(plan.templates, task, full, reservedTokens)
	if requestTokens(request) <= budget {
		plan.requests = []Request{request}
		plan.characters = utf8.RuneCountInString(full) + utf8.RuneCountInString(task.Context)
		return plan, nil
	}
	switch task.Operation {
	case Summarize, AnalyzeRange:
		return plan.prepareSummary(task, sections, budget)
	case Question:
		return plan.prepareQuestion(task, sections, budget)
	default:
		return Plan{}, ErrContextLimit
	}
}

func joinCSVSections(sections []Section) string {
	var out strings.Builder
	for i, section := range sections {
		if i == 0 || section.CSVPrefix != sections[i-1].CSVPrefix {
			if i > 0 {
				out.WriteByte('\n')
			}
			if section.CSVPrefix != "" {
				out.WriteString(section.CSVPrefix)
				out.WriteByte('\n')
			}
		}
		out.WriteString(section.Text)
	}
	return out.String()
}

func requestTokens(request Request) int {
	total := 3
	for _, message := range request.Messages {
		total += 4 + EstimateTokens(message.Content)
	}
	return total
}

func joinSections(sections []Section) string {
	var out strings.Builder
	for i, section := range sections {
		if i != 0 {
			out.WriteString("\n\n")
		}
		if section.Page > 0 {
			out.WriteString(pageMarker(section.Page))
		}
		out.WriteString(section.Text)
	}
	return out.String()
}

func pageMarker(page int) string { return "[第 " + strconv.Itoa(page) + " 页]\n" }

func sourcePages(sections []Section) []int {
	var pages []int
	for _, section := range sections {
		if section.Page > 0 {
			pages = append(pages, section.Page)
		}
	}
	slices.Sort(pages)
	return slices.Compact(pages)
}

func sectionWeight(section Section) int {
	weight := tokenWeight(section.Text)
	if section.Page > 0 {
		weight += tokenWeight(pageMarker(section.Page))
	}
	return weight
}

// splitSections uses a token-weight budget that leaves room for the prompt
// envelope. Oversized sections split at the last paragraph that fits, or at
// a rune boundary if the paragraph itself is too long.
func splitSections(sections []Section, weightLimit int) []Section {
	var result []Section
	for _, section := range sections {
		markerWeight := 0
		if section.Page > 0 {
			markerWeight = tokenWeight(pageMarker(section.Page))
		}
		if weightLimit-markerWeight < 4 {
			return nil
		}
		for section.Text != "" {
			end, weight, paragraphEnd := 0, markerWeight, 0
			for offset := 0; offset < len(section.Text); {
				r, size := utf8.DecodeRuneInString(section.Text[offset:])
				weight += runeWeight(r)
				if weight > weightLimit {
					break
				}
				end = offset + size
				if r == '\n' && offset > 0 && section.Text[offset-1] == '\n' {
					paragraphEnd = end
				}
				offset = end
			}
			if end < len(section.Text) && paragraphEnd > 0 {
				end = paragraphEnd
			}
			result = append(result, Section{Text: section.Text[:end], Page: section.Page})
			section.Text = section.Text[end:]
		}
	}
	return result
}

func (p Plan) prepareSummary(task Task, sections []Section, budget int) (Plan, error) {
	part := task
	part.Operation = summarizeSection
	p.mergeTask = Task{Operation: mergeSummaries}
	if task.Operation == AnalyzeRange {
		part.Operation = analyzeSection
		p.mergeTask.Operation = mergeAnalyses
	}
	empty := promptRequest(p.templates, part, "", 0)
	weightLimit := (budget - requestTokens(empty)) * 40 / 11
	merge := promptRequest(p.templates, p.mergeTask, "", 0)
	mergeBudget := budget - requestTokens(merge)
	if weightLimit < 4 || mergeBudget < 24 {
		return Plan{}, ErrContextLimit
	}
	p.summaryLimit = min(128, mergeBudget/4)
	p.mergeFanout = mergeBudget / (p.summaryLimit + 1)
	if task.Operation == AnalyzeRange {
		return p.prepareCSVBatches(part, sections, weightLimit)
	}
	return p.prepareBatches(part, sections, weightLimit, p.summaryLimit)
}

func (p Plan) prepareCSVBatches(task Task, sections []Section, weightLimit int) (Plan, error) {
	var batch []Section
	var weight int
	flush := func() {
		if len(batch) == 0 {
			return
		}
		source := joinCSVSections(batch)
		p.requests = append(p.requests, promptRequest(p.templates, task, source, p.summaryLimit))
		p.characters += utf8.RuneCountInString(source) + utf8.RuneCountInString(task.Context)
		batch, weight = batch[:0], 0
	}
	for _, section := range sections {
		recordWeight := tokenWeight(escapeBlocks.Replace(section.Text))
		prefixWeight := tokenWeight(escapeBlocks.Replace(section.CSVPrefix)) + 1
		if recordWeight+prefixWeight > weightLimit {
			return Plan{}, ErrContextLimit
		}
		added := recordWeight
		if len(batch) == 0 || batch[len(batch)-1].CSVPrefix != section.CSVPrefix {
			added += prefixWeight + 1
		}
		if len(batch) > 0 && weight+added > weightLimit {
			flush()
			added = recordWeight + prefixWeight
		}
		batch = append(batch, section)
		weight += added
	}
	flush()
	return p, nil
}

func (p Plan) prepareTranslation(task Task, sections []Section, budget int) (Plan, error) {
	empty := promptRequest(p.templates, task, "", 0)
	weightLimit := (budget - requestTokens(empty)) * 40 / 11
	return p.prepareBatches(task, sections, weightLimit, reservedTokens)
}

func (p Plan) prepareBatches(task Task, sections []Section, weightLimit, outputLimit int) (Plan, error) {
	parts := splitSections(sections, weightLimit)
	if len(parts) == 0 {
		return Plan{}, ErrContextLimit
	}
	var batch []Section
	var weight int
	flush := func() {
		if len(batch) == 0 {
			return
		}
		source := joinSections(batch)
		p.requests = append(p.requests, promptRequest(p.templates, task, source, outputLimit))
		p.characters += utf8.RuneCountInString(source) + utf8.RuneCountInString(task.Context)
		batch, weight = batch[:0], 0
	}
	for _, section := range parts {
		n := sectionWeight(section)
		if len(batch) > 0 && weight+2+n > weightLimit {
			flush()
		}
		if len(batch) > 0 {
			weight += 2
		}
		batch = append(batch, section)
		weight += n
	}
	flush()
	return p, nil
}

// RequestCount returns the number of sends, including all merge passes.
func (p Plan) RequestCount() int {
	total := len(p.requests)
	if p.summaryLimit == 0 {
		return total
	}
	remaining := total
	for remaining > p.mergeFanout {
		remaining = (remaining + p.mergeFanout - 1) / p.mergeFanout
		total += remaining
	}
	return total + 1
}

// Characters returns the number of original document characters in planned
// sends, including surrounding reference text and excluding model summaries.
func (p Plan) Characters() int { return p.characters }

// Pages returns the unique sorted source pages for a retrieved answer. It
// returns no page citations when the full document was used or pages are absent.
func (p Plan) Pages() []int {
	if !p.retrieved {
		return nil
	}
	return p.SourcePages()
}

// SourcePages lists the pages included in a question request.
func (p Plan) SourcePages() []int { return slices.Clone(p.pages) }

// Retrieved reports whether a question used excerpts to fit the context.
func (p Plan) Retrieved() bool { return p.retrieved }

// RetrievalPreview returns the first excerpt actually selected for a question.
func (p Plan) RetrievalPreview() string { return p.preview }

// StreamFunc streams one completion. Client.Stream implements this signature.
type StreamFunc func(context.Context, Request, func(string)) (Usage, error)

// Run sends the prepared requests, reports one-based progress, and streams
// only the final answer to delta. For question results, callers can format
// page citations from Pages using their interface language.
func (p Plan) Run(ctx context.Context, stream StreamFunc, progress func(current, total int), delta func(string)) error {
	if len(p.requests) == 0 {
		return ErrRequest
	}
	step, total := 0, p.RequestCount()
	send := func(request Request, receive func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		step++
		if progress != nil {
			progress(step, total)
		}
		_, err := stream(ctx, request, receive)
		return err
	}
	if p.summaryLimit == 0 {
		if len(p.requests) == 1 {
			return send(p.requests[0], delta)
		}
		for i, request := range p.requests {
			hasText := false
			err := send(request, func(chunk string) {
				if !hasText && strings.TrimSpace(chunk) != "" {
					hasText = true
					if i != 0 && delta != nil {
						delta("\n\n")
					}
				}
				if hasText && delta != nil {
					delta(chunk)
				}
			})
			if err != nil {
				return err
			}
			if !hasText {
				return ErrProtocol
			}
		}
		return nil
	}
	summarize := func(request Request) (Section, error) {
		var output strings.Builder
		weightLimit := p.summaryLimit * 40 / 11
		err := send(request, func(text string) {
			for _, r := range text {
				weightLimit -= runeWeight(r)
				if weightLimit < 0 {
					return
				}
				output.WriteRune(r)
			}
		})
		if err == nil && strings.TrimSpace(output.String()) == "" {
			err = ErrProtocol
		}
		return Section{Text: output.String()}, err
	}
	summaries := make([]Section, 0, len(p.requests))
	for _, request := range p.requests {
		summary, err := summarize(request)
		if err != nil {
			return err
		}
		summaries = append(summaries, summary)
	}
	for len(summaries) > p.mergeFanout {
		var merged []Section
		for batch := range slices.Chunk(summaries, p.mergeFanout) {
			summary, err := summarize(promptRequest(p.templates, p.mergeTask, joinSections(batch), p.summaryLimit))
			if err != nil {
				return err
			}
			merged = append(merged, summary)
		}
		summaries = merged
	}
	return send(promptRequest(p.templates, p.mergeTask, joinSections(summaries), reservedTokens), delta)
}
