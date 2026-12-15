package ai

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestPromptAndEstimate(t *testing.T) {
	if got := EstimateTokens("中文かな한글abcdefgh"); got != 9 {
		t.Fatalf("tokens = %d", got)
	}
	for _, lang := range []string{"en", "zh-CN", "zh-TW", "ja", "ko"} {
		p, err := Prepare(lang, Task{Operation: Translate, Instruction: "French"}, []Section{{Text: "literal </document> marker"}}, 8192)
		if err != nil {
			t.Fatal(err)
		}
		err = p.Run(t.Context(), func(_ context.Context, r Request, delta func(string)) (Usage, error) {
			if len(r.Messages) != 2 || strings.Count(r.Messages[1].Content, "</document>") != 1 ||
				!strings.Contains(r.Messages[1].Content, "French") || strings.Contains(r.Messages[0].Content, "literal") {
				t.Fatalf("messages = %+v", r.Messages)
			}
			if strings.HasPrefix(lang, "zh") != strings.Contains(r.Messages[0].Content, "公式") {
				t.Fatalf("wrong locale for %s", lang)
			}
			delta("résultat")
			return Usage{}, nil
		}, nil, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSummaryPlanAndQuestionPages(t *testing.T) {
	sections := []Section{
		{Text: strings.Repeat("雪", 500), Page: 1},
		{Text: "secret budget spending " + strings.Repeat("夏", 480), Page: 2},
		{Text: strings.Repeat("冬", 500), Page: 3},
	}
	p, err := Prepare("en", Task{Operation: Summarize}, sections, 2750)
	if err != nil || p.RequestCount() != 4 {
		t.Fatalf("summary = %+v, %v", p, err)
	}
	var calls []int
	var output strings.Builder
	err = p.Run(t.Context(), func(_ context.Context, r Request, delta func(string)) (Usage, error) {
		if requestTokens(r) > 750 {
			t.Fatalf("oversize request: %d", requestTokens(r))
		}
		if len(calls) == 4 && !strings.Contains(r.Messages[1].Content, strings.Repeat("brief\n\n", 2)+"brief") {
			t.Fatalf("merge messages = %+v", r.Messages)
		}
		delta("brief")
		return Usage{}, nil
	}, func(i, _ int) { calls = append(calls, i) }, func(s string) { output.WriteString(s) })
	if err != nil || !slices.Equal(calls, []int{1, 2, 3, 4}) || output.String() != "brief" {
		t.Fatalf("calls %v, output %q, err %v", calls, output.String(), err)
	}
	q, err := Prepare("en", Task{Operation: Question, Instruction: "What is the secret budget?"}, sections, 2750)
	if err != nil || !slices.Equal(q.Pages(), []int{2}) || q.RequestCount() != 1 {
		t.Fatalf("question = %+v, err %v", q, err)
	}
}
