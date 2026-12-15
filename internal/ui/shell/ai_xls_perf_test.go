package shell

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/store"
	"onepage-office/internal/perfmeasure"
)

func TestAIXLSLargeSelection(t *testing.T) {
	if os.Getenv("ONEPAGE_AI_XLS_PERF") == "" {
		t.Skip("set ONEPAGE_AI_XLS_PERF to generate and test a temporary 100,000-row workbook")
	}
	const rows = 100_000
	dir, err := os.MkdirTemp("", "ai-step3-stress-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "selection.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	writer, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	for r := 1; r <= rows; r++ {
		if err := writer.SetRow(fmt.Sprintf("A%d", r), []any{r, r * 2, r * 3, "sample"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	book, err := sheet.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	source := book.AISource()
	rng := xlsRange(0, 0, rows-1, 3)
	var formula, csv, capture []time.Duration
	for range 40 {
		start := time.Now()
		sections, err := xlsAIFormulaContext(t.Context(), source, "Sheet1", sheet.Ref{Col: 4}, rng)
		formula = append(formula, time.Since(start))
		if err != nil || !strings.Contains(sections[0].Text, "A1:D100000") || !strings.Contains(sections[0].Text, "\n20,40,60,sample\n") ||
			strings.Contains(sections[0].Text, "\n21,42,63,sample\n") {
			t.Fatalf("formula sample mismatch: %v", err)
		}
		start = time.Now()
		sections, err = xlsAIAnalysisContext(t.Context(), source, "Sheet1", []sheet.Range{rng}, true)
		csv = append(csv, time.Since(start))
		if err != nil || !strings.Contains(sections[0].Text, "\n500,1000,1500,sample\n") ||
			strings.Contains(sections[0].Text, "\n501,1002,1503,sample\n") {
			t.Fatalf("CSV sample mismatch: %v", err)
		}
	}
	d, s := xlsAIDriver(t, false)
	x := s.activeXLS()
	_ = x.book.Close()
	x.book = book
	xlsAIService(t, s, func(int) string { return "analysis" })
	ws, view := x.current()
	if err := view.GoTo(ws, "A1:D100000"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	var frames []time.Duration
	for range 30 {
		start := time.Now()
		s.beginAI(ai.AnalyzeRange, "")
		capture = append(capture, time.Since(start))
		start = time.Now()
		d.Frame()
		frames = append(frames, time.Since(start))
		waitAIXLS(t, d, func() bool { return s.aiChats[x.doc].draft.ready })
	}
	for _, result := range []struct {
		name string
		data []time.Duration
	}{{"formula.sample", formula}, {"analysis.csv", csv}, {"ui.begin", capture}, {"ui.frame", frames}} {
		stats := perfmeasure.Summarize(result.data)
		t.Logf("%s %+v", result.name, stats)
	}
}

func TestAIXLSStreamingPerf(t *testing.T) {
	if os.Getenv("ONEPAGE_AI_XLS_PERF") == "" {
		t.Skip("set ONEPAGE_AI_XLS_PERF for streaming timings")
	}
	ready, chunks := make(chan struct{}, 1), make(chan string, 80)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"字\"}}]}\n\n")
		w.(http.Flusher).Flush()
		ready <- struct{}{}
		for {
			select {
			case next := <-chunks:
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", next)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	defer server.Close()
	d, s := xlsAIDriver(t, false)
	x := s.activeXLS()
	chat := s.openAIConversation(x.doc)
	defer chat.stop()
	if err := s.st.UpdateAI(func(cfg *store.AISettings) error {
		cfg.Providers = []ai.Provider{{ID: "xls-perf", Endpoint: server.URL, Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var first []time.Duration
	for i := range 40 {
		s.beginAI(ai.AnalyzeRange, "")
		waitAIXLS(t, d, func() bool { return chat.draft.ready })
		button, found := d.A11yFind(a11y.RoleButton, i18n.T("ai.send"))
		if !found {
			t.Fatal("Send button missing")
		}
		start := time.Now()
		d.Click(center(button.Bounds))
		waitAISidebarText(t, d, "字")
		first = append(first, time.Since(start))
		<-ready
		if i < 39 {
			chat.stop()
			chat.entries = nil
		}
	}
	entry := chat.active
	grid, found := d.A11yFind(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
	if !found {
		t.Fatal("could not locate grid")
	}
	point := geom.Pt(grid.Bounds.X+70, grid.Bounds.Y+44)
	d.Click(point)
	var scroll, typing, document []time.Duration
	s.frameObserve = func(phase string, elapsed time.Duration) {
		if phase == "document" {
			document = append(document, elapsed)
		}
	}
	for i := range 80 {
		chunks <- " text"
		start := time.Now()
		d.Inject(input.Scroll{Pos: point, DY: float32((i%2)*30 - 15)})
		d.Frame()
		scroll = append(scroll, time.Since(start))
		start = time.Now()
		d.Inject(input.TextInput{Text: "x"})
		d.Frame()
		typing = append(typing, time.Since(start))
	}
	if entry.output.Len() <= len("字") || x.edit == nil {
		t.Fatal("probe did not exercise editing during streaming")
	}
	t.Logf("send.first_character %+v", perfmeasure.Summarize(first))
	t.Logf("scroll.frame %+v", perfmeasure.Summarize(scroll))
	t.Logf("type.frame %+v", perfmeasure.Summarize(typing))
	t.Logf("document.build %+v", perfmeasure.Summarize(document))
}
