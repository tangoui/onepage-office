package shell

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/perfmeasure"
)

func TestAIPDFPerfSidebar(t *testing.T) {
	if !testing.Verbose() && os.Getenv("ONEPAGE_AI_PERF_OUTPUT") == "" {
		t.Skip("run with -v or set ONEPAGE_AI_PERF_OUTPUT for performance data")
	}
	deltas := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Summary\"}}]}\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case delta := <-deltas:
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", delta)
				w.(http.Flusher).Flush()
			case <-req.Context().Done():
				return
			}
		}
	}))
	defer server.Close()
	d, s := pdfAIDriver(t, pdfFixture("simple"), false)
	chat := s.openAIConversation(s.ws.Active())
	defer chat.stop()
	setPDFAIProvider(t, s, server.URL, 0)
	var first, capture, building []time.Duration
	for i := range 40 {
		begin := time.Now()
		s.beginAI(ai.Summarize, "")
		capture = append(capture, time.Since(begin))
		waitPDFDraft(t, d, s)
		button, ok := d.A11yFind(a11y.RoleButton, i18n.T("ai.send"))
		if !ok {
			t.Fatal("send button is missing")
		}
		begin = time.Now()
		at := center(button.Bounds)
		d.Inject(input.Pointer{Kind: input.Move, Pos: at})
		d.Inject(input.Pointer{Kind: input.Press, Pos: at})
		d.Inject(input.Pointer{Kind: input.Release, Pos: at})
		waitAISidebarText(t, d, "Summary")
		first = append(first, time.Since(begin))
		if i < 39 {
			chat.stop()
			chat.entries = nil
		}
	}
	view := s.activePDF()
	if err := s.reg.Run("find"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleTextbox, i18n.T("pdf.find.findInDocument"))
	stream := chat.active
	var rows []perfmeasure.Row
	s.frameObserve = func(phase string, elapsed time.Duration) {
		if phase == "document" {
			building = append(building, elapsed)
		}
	}
	point := geom.Pt(580, 510)
	for _, mode := range []string{"streaming", "idle"} {
		var scroll, typing []time.Duration
		building = nil
		if mode == "idle" {
			chat.stop()
		}
		for i := range 80 {
			if mode == "streaming" {
				select {
				case deltas <- " text":
				default:
				}
			}
			begin := time.Now()
			d.Inject(input.Scroll{Pos: point, DY: float32((i%2)*30 - 15)})
			d.Frame()
			scroll = append(scroll, time.Since(begin))
			begin = time.Now()
			d.Inject(input.TextInput{Text: "x"})
			d.Frame()
			typing = append(typing, time.Since(begin))
		}
		rows = append(rows,
			perfmeasure.Row{Case: mode, Metric: "scroll.frame", Time: perfmeasure.Summarize(scroll)},
			perfmeasure.Row{Case: mode, Metric: "type.frame", Time: perfmeasure.Summarize(typing)},
			perfmeasure.Row{Case: mode, Metric: "document.build", Time: perfmeasure.Summarize(building)},
		)
	}
	if len(view.Query) != 160 || stream.output.Len() <= len("Summary") {
		t.Fatalf("did not exercise typing and streaming, query=%d bytes, output=%d bytes", len(view.Query), stream.output.Len())
	}
	rows = append(rows,
		perfmeasure.Row{Case: "localhost SSE", Metric: "send.first_character", Time: perfmeasure.Summarize(first)},
		perfmeasure.Row{Case: "one selected page", Metric: "request.capture", Time: perfmeasure.Summarize(capture)},
	)
	for _, row := range rows {
		t.Logf("AI_PDF_PERF %s %s n=%d p50=%s p95=%s p99=%s", row.Case, row.Metric, row.Time.N, row.Time.P50, row.Time.P95, row.Time.P99)
	}
	if dir := os.Getenv("ONEPAGE_AI_PERF_OUTPUT"); dir != "" {
		if err := perfmeasure.Write(dir, "ai-pdf-sidebar", rows); err != nil {
			t.Fatal(err)
		}
	}
}
