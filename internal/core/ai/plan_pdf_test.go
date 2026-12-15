package ai

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestPagedQuestionMarksEveryFragment(t *testing.T) {
	sections := []Section{
		{Page: 1, Text: strings.Repeat("夏", 500) + "\n\nunique alpine answer"},
		{Page: 2, Text: strings.Repeat("冬", 500)},
	}
	task := Task{Operation: Question, Instruction: "unique alpine"}
	p, err := Prepare("en", task, sections, 2400)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Retrieved() || !slices.Equal(p.Pages(), []int{1}) || !slices.Equal(p.SourcePages(), []int{1}) {
		t.Fatalf("retrieved = %v, pages = %v, source = %v", p.Retrieved(), p.Pages(), p.SourcePages())
	}
	request := p.requests[0]
	if !strings.Contains(request.Messages[1].Content, "<document>\n[第 1 页]\n") ||
		!strings.Contains(request.Messages[1].Content, "unique alpine answer\n</document>") ||
		!strings.Contains(request.Messages[1].Content, "[第 n 页]") ||
		requestTokens(request) > 400 {
		t.Fatalf("unexpected question request: %+v", request)
	}
	p, err = Prepare("en", task, sections, 8192)
	if err != nil || p.Retrieved() || len(p.Pages()) != 0 || !slices.Equal(p.SourcePages(), []int{1, 2}) {
		t.Fatalf("full plan = %+v, err = %v", p, err)
	}
}

func TestPagedTranslationStreamsEachPart(t *testing.T) {
	task := Task{Operation: Translate, Instruction: "English"}
	source := []Section{{Page: 3, Text: strings.Repeat("雪", 900)}, {Page: 9, Text: strings.Repeat("夏", 450)}}
	p, err := Prepare("zh-CN", task, source, 2750)
	if err != nil || p.RequestCount() != 3 {
		t.Fatalf("translation = %d requests, %v", p.RequestCount(), err)
	}
	var output strings.Builder
	var steps []int
	pages := []string{"[第 3 页]", "[第 3 页]", "[第 9 页]"}
	err = p.Run(t.Context(), func(_ context.Context, r Request, delta func(string)) (Usage, error) {
		if requestTokens(r) > 750 || !strings.Contains(r.Messages[1].Content, pages[len(steps)-1]) {
			t.Fatalf("unexpected part %d: %d tokens", len(steps), requestTokens(r))
		}
		delta("translation")
		return Usage{}, nil
	}, func(step, _ int) { steps = append(steps, step) }, func(s string) { output.WriteString(s) })
	if err != nil || !slices.Equal(steps, []int{1, 2, 3}) || output.String() != "translation\n\ntranslation\n\ntranslation" {
		t.Fatalf("steps = %v, output = %q, err = %v", steps, output.String(), err)
	}
}
