package ai

import (
	"context"
	"errors"
	"slices"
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
	Text string
	Page int
}

// Plan is a prepared request or a sequence of requests for a single task.
// It is safe to reuse for retries and performs no I/O until Run is called.
type Plan struct {
	requests     []Request
	templates    map[Operation]string
	pages        []int
	mergeFanout  int
	summaryLimit int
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
	if plan.templates[task.Operation] == "" || task.Operation == summarizeSection || task.Operation == mergeSummaries {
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
	full := joinSections(sections)
	request := promptRequest(plan.templates, task, full, reservedTokens)
	if requestTokens(request) <= budget {
		plan.requests = []Request{request}
		plan.characters = utf8.RuneCountInString(full) + utf8.RuneCountInString(task.Context)
		return plan, nil
	}
	switch task.Operation {
	case Summarize:
		return plan.prepareSummary(task, sections, budget)
	case Question:
		return plan.prepareQuestion(task, sections, budget)
	default:
		return Plan{}, ErrContextLimit
	}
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
		out.WriteString(section.Text)
	}
	return out.String()
}

// splitSections uses a token-weight budget that leaves room for the prompt
// envelope. Oversized sections split at the last paragraph that fits, or at
// a rune boundary if the paragraph itself is too long.
func splitSections(sections []Section, weightLimit int) []Section {
	var result []Section
	for _, section := range sections {
		for section.Text != "" {
			end, weight, paragraphEnd := 0, 0, 0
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
	empty := promptRequest(p.templates, part, "", 0)
	weightLimit := (budget - requestTokens(empty)) * 40 / 11
	merge := promptRequest(p.templates, Task{Operation: mergeSummaries}, "", 0)
	mergeBudget := budget - requestTokens(merge)
	if weightLimit < 4 || mergeBudget < 24 {
		return Plan{}, ErrContextLimit
	}
	p.summaryLimit = min(128, mergeBudget/4)
	p.mergeFanout = mergeBudget / (p.summaryLimit + 1)

	var batch []Section
	var weight int
	flush := func() {
		if len(batch) == 0 {
			return
		}
		source := joinSections(batch)
		p.requests = append(p.requests, promptRequest(p.templates, part, source, p.summaryLimit))
		p.characters += utf8.RuneCountInString(source) + utf8.RuneCountInString(task.Context)
		batch, weight = batch[:0], 0
	}
	for _, section := range splitSections(sections, weightLimit) {
		n := tokenWeight(section.Text)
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
func (p Plan) Pages() []int { return slices.Clone(p.pages) }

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
		return send(p.requests[0], delta)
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
	merge := Task{Operation: mergeSummaries}
	for len(summaries) > p.mergeFanout {
		var merged []Section
		for batch := range slices.Chunk(summaries, p.mergeFanout) {
			summary, err := summarize(promptRequest(p.templates, merge, joinSections(batch), p.summaryLimit))
			if err != nil {
				return err
			}
			merged = append(merged, summary)
		}
		summaries = merged
	}
	return send(promptRequest(p.templates, merge, joinSections(summaries), reservedTokens), delta)
}
