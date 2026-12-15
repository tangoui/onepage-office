package shell

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
)

func TestAIPDFLongDocument(t *testing.T) {
	requests := make(chan string, 3)
	stopped := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		requests <- string(body)
		if strings.Contains(string(body), "alpinecrux?") {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Yes [第 137 页].\"}}]}\n\ndata: [DONE]\n\n")
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"brief\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-req.Context().Done()
		stopped <- struct{}{}
	}))
	defer server.Close()

	d, s := pdfAIDriver(t, makeAILongPDF(t), false)
	setPDFAIProvider(t, s, server.URL, 4096)
	tab, v := s.ws.Active(), s.activePDF()
	if len(v.Sizes) != 500 {
		t.Fatalf("PDF contains %d pages", len(v.Sizes))
	}
	engineStart := time.Now()
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	source, err := eng.Open(t.Context(), tab.Path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	t.Logf("AI_PDF_LONG compiled_engine_and_open=%s", time.Since(engineStart))
	textStart := time.Now()
	sections, err := loadPDFSections(t.Context(), source, nil, "eng", nil, nil)
	extraction := time.Since(textStart)
	if err != nil || len(sections) != 500 || !strings.Contains(sections[136].Text, "alpinecrux") {
		t.Fatalf("extracted %d pages, err = %v", len(sections), err)
	}
	start := time.Now()
	plan, err := ai.Prepare(i18n.Locale(), ai.Task{Operation: ai.Summarize}, sections, 4096)
	segmentation := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("AI_PDF_LONG extract=%s plan=%s sends=%d chars=%d", extraction, segmentation, plan.RequestCount(), plan.Characters())
	if plan.RequestCount() != 180 {
		t.Fatalf("sends = %d, expected 167 segments and 13 merges", plan.RequestCount())
	}

	v.PageSelection = make(map[int]bool, 500)
	for i := range 500 {
		v.PageSelection[i] = true
	}
	begin := time.Now()
	s.beginAI(ai.Summarize, "")
	t.Logf("AI_PDF_LONG capture=%s", time.Since(begin))
	draft := waitPDFDraft(t, d, s)
	waitAISidebarText(t, d, i18n.T("ai.requestSegments", "count", i18n.FormatNumber(plan.RequestCount()),
		"characters", i18n.FormatNumber(plan.Characters())))
	if draft.plan.RequestCount() != plan.RequestCount() {
		t.Fatal("UI and core plans differ")
	}
	saveAISidebarShot(t, d, "pdf-ai-segments.png")
	aiClick(t, d, "ai.send")
	waitAISidebarText(t, d, i18n.T("ai.segmentProgress", "current", i18n.FormatNumber(1),
		"total", i18n.FormatNumber(plan.RequestCount())))
	select {
	case <-requests:
	case <-time.After(10 * time.Second):
		t.Fatal("first segment did not reach the service")
	}
	aiClick(t, d, "ai.stop")
	waitAISidebarText(t, d, i18n.T("ai.canceled"))
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stopping the request did not close the stream")
	}
	if len(requests) != 0 {
		t.Fatal("another segment was sent after stopping")
	}

	s.beginAI(ai.Question, "alpinecrux?")
	draft = waitPDFDraft(t, d, s)
	waitAISidebarText(t, d, i18n.T("ai.pdfRetrieved"))
	if !strings.HasPrefix(draft.input.sample, "[第 137 页]\n") || !strings.Contains(draft.input.sample, "alpinecrux") {
		t.Fatal("preview did not show the retrieved text")
	}
	if !slices.Equal(draft.plan.Pages(), []int{137}) || draft.plan.Characters() >= plan.Characters() {
		t.Fatalf("unexpected retrieval: %v, %d characters", draft.plan.Pages(), draft.plan.Characters())
	}
	saveAISidebarShot(t, d, "pdf-ai-retrieval.png")
	aiClick(t, d, "ai.send")
	entry := waitPDFResult(t, d, s)
	if !entry.complete || !strings.Contains(entry.output.String(), i18n.T("ai.sourcePages", "pages", "137")) {
		t.Fatalf("missing answer coverage: %q / %s", entry.output.String(), entry.errorKey)
	}
	body := <-requests
	if !strings.Contains(body, "[第 137 页]") || strings.Contains(body, "[第 138 页]") {
		t.Fatal("question sent pages outside the retrieved excerpts")
	}
	s.close(tab.ID)
	if s.aiChats[tab] != nil {
		t.Fatal("closed PDF retained its conversation")
	}
}

func makeAILongPDF(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ai-step4-long-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	const pages = 500
	var pdf strings.Builder
	var offsets [4 + 2*pages]int
	object := func(id int, content string) {
		offsets[id] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", id, content)
	}
	pdf.WriteString("%PDF-1.4\n")
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 4+2*i)
	}
	object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	object(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String()))
	object(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := range pages {
		id := 4 + 2*i
		object(id, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", id+1))
		word := "regularxxx"
		if i == 136 {
			word = "alpinecrux"
		}
		line := fmt.Sprintf("OnePage Office page %03d with selectable text %s.", i+1, word)
		stream := "BT /F1 12 Tf 40 785 Td 19 TL\n" + strings.Repeat("("+line+") Tj T*\n", 32) + "ET\n"
		object(id+1, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	path := filepath.Join(dir, "500-pages.pdf")
	if err := os.WriteFile(path, []byte(pdf.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
