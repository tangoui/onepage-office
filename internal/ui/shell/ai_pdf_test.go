package shell

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
)

func pdfAIDriver(t *testing.T, path string, disabled bool) (*ui.Driver, *Shell) {
	t.Helper()
	s := newTestShell(t, kind.Home)
	if disabled {
		s.st, _ = store.OpenWithPolicy(s.st.DataDir(), policy.Rules{DisableAI: true})
	}
	s.OpenPaths([]string{path})
	if s.activePDF() == nil {
		t.Fatal("PDF did not open")
	}
	posted := make(chan func(), 128)
	d := ui.NewDriver(func(c *ui.Context) {
		for {
			select {
			case fn := <-posted:
				fn()
			default:
				s.Draw(c)
				return
			}
		}
	}, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	s.BindRunner(d.Runner())
	s.pdf.post = func(fn func()) {
		posted <- fn
		s.changed()
	}
	d.Settle()
	return d, s
}

func setPDFAIProvider(t *testing.T, s *Shell, endpoint string, limit int) {
	t.Helper()
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.Providers = []ai.Provider{{ID: "test", Endpoint: endpoint, Model: "mock", ContextTokens: limit}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAIPDFAnswerLinksAndExport(t *testing.T) {
	const answer = "See [第 3 页] for the answer."
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		requests <- string(raw)
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", answer)
	}))
	defer server.Close()
	d, s := pdfAIDriver(t, pdfFixture("simple"), false)
	setPDFAIProvider(t, s, server.URL, 0)
	out := filepath.Join(t.TempDir(), "answer.docx")
	s.docSave.pick = func(_ string) (string, error) { return out, nil }

	if err := s.reg.Run("ai:assistant"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleTextbox, i18n.T("ai.pdfQuestion"))
	d.Type("Where is page three?")
	aiClick(t, d, "ai.preview")
	waitPDFDraft(t, d, s)
	if len(requests) != 0 {
		t.Fatal("request started before preview confirmation")
	}
	aiClick(t, d, "ai.send")
	entry := waitPDFResult(t, d, s)
	if !entry.complete || entry.output.String() != answer {
		t.Fatalf("answer = %q, error = %q", entry.output.String(), entry.errorKey)
	}
	payload := <-requests
	for _, part := range []string{"Where is page three?", "[第 1 页]", "[第 2 页]", "[第 3 页]", "[第 n 页]"} {
		if !strings.Contains(payload, part) {
			t.Fatalf("missing %q from request", part)
		}
	}
	saveAISidebarShot(t, d, "pdf-ai-answer.png")
	click(t, d, a11y.RoleLink, "[第 3 页]")
	if v := s.activePDF(); v.JumpPage != 2 || v.ScrollY <= 0 {
		t.Fatalf("page jump = %d, offset = %f", v.JumpPage, v.ScrollY)
	}
	aiClick(t, d, "ai.copy")
	if got := d.Clipboard(); got != answer {
		t.Fatalf("clipboard = %q", got)
	}
	aiClick(t, d, "ai.pdfExport")
	waitPDFAI(t, d, "DOCX export", func() bool {
		_, err := os.Stat(out)
		return err == nil
	})
	word, err := docx.Open(t.Context(), out)
	if err != nil || len(word.Body) != 1 || word.Body[0].(*docx.Paragraph).Text() != answer {
		t.Fatalf("could not reopen result as a DOCX: %v", err)
	}
}

func TestAIPDFSelectedPagesAndStalePreview(t *testing.T) {
	d, s := pdfAIDriver(t, pdfFixture("simple"), false)
	setPDFAIProvider(t, s, "http://localhost:11434", 0)
	v := s.activePDF()
	v.SelectPage(0, true, false)
	v.SelectPage(2, true, false)
	if err := s.reg.Run("ai:translate:japanese"); err != nil {
		t.Fatal(err)
	}
	draft := waitPDFDraft(t, d, s)
	if pages := draft.input.sections; len(pages) != 2 || pages[0].Page != 1 || pages[1].Page != 3 ||
		!strings.Contains(pages[0].Text, "page 1") || !strings.Contains(pages[1].Text, "page 3") {
		t.Fatalf("translation pages = %+v", pages)
	}
	s.applyPDFPageOp(v, v.Session.InsertBlank(0))
	aiClick(t, d, "ai.send")
	waitAISidebarText(t, d, i18n.T("ai.pdfChanged"))
	if len(s.aiChats[s.ws.Active()].entries) != 0 {
		t.Fatal("stale request was sent")
	}
}

func TestAIPDFOCRNoticeAndCancel(t *testing.T) {
	d, s := pdfAIDriver(t, pdfFixture("simple"), false)
	setPDFAIProvider(t, s, "http://localhost:11434", 0)
	v := s.activePDF()
	s.applyPDFPageOp(v, v.Session.InsertBlank(0))
	v.SelectPage(0, true, false)
	var canceled = make(chan struct{})
	allowOCR := make(chan struct{})
	s.pdf.ocrRecognizer = func(ctx context.Context, lang string) (ocr.Recognizer, error) {
		select {
		case <-ctx.Done():
			close(canceled)
			return nil, ctx.Err()
		case <-allowOCR:
		}
		return parityOCRRecognizer(func(context.Context, image.Image, string) ([]engine.TextOverlay, error) {
			return []engine.TextOverlay{{Text: "Text from the scan"}}, nil
		}), nil
	}
	if err := s.reg.Run("ai:summarize"); err != nil {
		t.Fatal(err)
	}
	waitAISidebarText(t, d, i18n.T("ai.preparing"))
	waitAISidebarText(t, d, i18n.T("ai.pdfOCR"))
	saveAISidebarShot(t, d, "pdf-ai-ocr.png")
	aiClick(t, d, "ai.stop")
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("OCR did not receive cancellation")
	}
	close(allowOCR)
	if err := s.reg.Run("ai:summarize"); err != nil {
		t.Fatal(err)
	}
	draft := waitPDFDraft(t, d, s)
	if !slices.Equal(draft.input.sections, []ai.Section{{Text: "Text from the scan", Page: 1}}) || !draft.input.pdf.ocr.Load() {
		t.Fatal("OCR did not supply the selected page text")
	}
}

func TestAIPDFDisabled(t *testing.T) {
	d, s := pdfAIDriver(t, pdfFixture("simple"), true)
	for _, id := range []string{"ai:assistant", "ai:summarize", "ai:question", "ai:translate:english", "ai:markdown"} {
		cmd, ok := s.reg.Lookup(id)
		if !ok || cmd.Enabled() {
			t.Fatalf("%s available under DisableAI", id)
		}
	}
	for _, query := range []string{"ai:assistant", "ai:summarize", "ai:question", "ai:translate", "ai:markdown"} {
		s.paletteQuery = query
		if results := s.paletteItems(); len(results) != 0 {
			t.Fatalf("palette shows %s while disabled: %v", query, results)
		}
	}
	for _, key := range []string{"ai.tab", "ai.summarize", "ai.question", "ai.pdfQuestion", "ai.markdownTab"} {
		if _, ok := d.FindText(i18n.T(key)); ok {
			t.Fatalf("disabled AI shows %s", key)
		}
	}
}

func TestAIPDFCitationParsing(t *testing.T) {
	text := "literal [example](https://example.com) [第0页] [第 2 页] [第 4 頁] [第 9999999999999999999 页]"
	spans, valid := pdfAIAnswerSpans(text, []int{2, 4}, true)
	var rebuilt strings.Builder
	var links []string
	for _, span := range spans {
		rebuilt.WriteString(span.Text)
		if span.Link != "" {
			links = append(links, span.Link)
		}
	}
	if valid || rebuilt.String() != text || !slices.Equal(links, []string{"2", "4"}) {
		t.Fatalf("valid = %v, links = %v, spans = %+v", valid, links, spans)
	}
	if _, valid := pdfAIAnswerSpans("See [第 2 页].", []int{2, 4}, false); !valid {
		t.Fatal("valid citation was rejected")
	}
}

func waitPDFAI(t *testing.T, d *ui.Driver, name string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		d.Frame()
		if ready() {
			d.Settle()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", name)
}

func waitPDFDraft(t *testing.T, d *ui.Driver, s *Shell) *aiDraft {
	t.Helper()
	chat := s.aiChats[s.ws.Active()]
	if chat == nil || chat.draft == nil {
		t.Fatal("could not open PDF request preview")
	}
	draft := chat.draft
	waitPDFAI(t, d, "request preparation", func() bool { return draft.ready || draft.errorKey != "" })
	if !draft.ready {
		t.Fatalf("PDF request preparation failed: %s", draft.errorKey)
	}
	return draft
}

func waitPDFResult(t *testing.T, d *ui.Driver, s *Shell) *aiResult {
	t.Helper()
	chat := s.aiChats[s.ws.Active()]
	waitPDFAI(t, d, "model response", func() bool { return len(chat.entries) > 0 && chat.active == nil })
	return chat.entries[len(chat.entries)-1]
}
