package ai

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestAnalyzeRangePreservesCSVRecords(t *testing.T) {
	const budget = 2350
	prefix := "Worksheet: Sales\nSelected range: B1:C25\nCSV:"
	field := strings.Repeat("line, with a quote \"\"and newline\"\"\n", 10)
	var sections []Section
	for i := range 25 {
		text := fmt.Sprintf("%d,\"%s\"\n", i+1, field)
		sections = append(sections, Section{Text: text, CSVPrefix: prefix})
	}
	task := Task{Operation: AnalyzeRange}
	plan, err := Prepare("en", task, sections, budget)
	if err != nil || plan.RequestCount() < 3 {
		t.Fatalf("want segmented analysis, got %d requests, %v", plan.RequestCount(), err)
	}
	var rows int
	for _, req := range plan.requests {
		if requestTokens(req) > budget-reservedTokens {
			t.Fatal("request exceeds context budget")
		}
		_, data, ok := strings.Cut(req.Messages[1].Content, prefix+"\n")
		if !ok {
			t.Fatal("batch missing sheet and column context")
		}
		data, _, _ = strings.Cut(data, "\n</document>")
		records, err := csv.NewReader(strings.NewReader(data)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range records {
			rows++
			if len(record) != 2 || record[0] != strconv.Itoa(rows) || record[1] != strings.ReplaceAll(field, "\"\"", "\"") {
				t.Fatalf("wrong row %d: %q", rows, record)
			}
		}
	}
	if rows != len(sections) {
		t.Fatalf("got %d rows, want %d", rows, len(sections))
	}
	sections[0].Text = strings.Repeat("x", 4000)
	if _, err := Prepare("en", task, sections[:1], budget); !errors.Is(err, ErrContextLimit) {
		t.Fatalf("oversized record: %v", err)
	}
}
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
