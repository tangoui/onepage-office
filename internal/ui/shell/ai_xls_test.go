package shell

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/sheetview"
)

func xlsAIDriver(t *testing.T, disabled bool) (*ui.Driver, *Shell) {
	t.Helper()
	s := newTestShell(t, kind.XLS)
	if disabled {
		s.st, _ = store.OpenWithPolicy(s.st.DataDir(), policy.Rules{DisableAI: true})
	}
	posted := make(chan func(), 32)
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
	}, ui.DriverOptions{Width: 1800, Height: 900, Accessibility: true})
	s.BindRunner(d.Runner())
	s.pdf.post = func(fn func()) {
		posted <- fn
		s.changed()
	}
	d.Settle()
	doc := s.ws.Active()
	t.Cleanup(func() {
		s.closeAIConversation(doc)
		if x, ok := doc.Payload.(*xlsDocument); ok && x.book != nil {
			_ = x.book.Close()
		}
	})
	return d, s
}

func xlsAIService(t *testing.T, s *Shell, reply func(int) string) <-chan ai.Request {
	t.Helper()
	requests := make(chan ai.Request, 8)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request ai.Request
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		requests <- request
		w.Header().Set("Content-Type", "text/event-stream")
		payload, err := json.Marshal(reply(int(count.Add(1))))
		if err != nil {
			t.Error(err)
		}
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\ndata: [DONE]\n\n", payload)
	}))
	t.Cleanup(server.Close)
	if err := s.st.UpdateAI(func(cfg *store.AISettings) error {
		cfg.Providers = []ai.Provider{{ID: "xls-test", Endpoint: server.URL, Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return requests
}

func TestAIXLSFormulaRetryWriteUndo(t *testing.T) {
	d, s := xlsAIDriver(t, false)
	requests := xlsAIService(t, s, func(attempt int) string {
		if attempt == 1 {
			return "=SUM(A2:B2"
		}
		return "=SUM(A2:B2)"
	})
	x := s.activeXLS()
	ws, view := x.current()
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{
		{{Value: sheet.Value{Kind: sheet.String, Str: "Sales"}}, {Value: sheet.Value{Kind: sheet.String, Str: "Tax"}}},
		{{Value: sheet.Value{Kind: sheet.Number, Num: 8}}, {Value: sheet.Value{Kind: sheet.Number, Num: 4}},
			{Value: sheet.Value{Kind: sheet.String, Str: "Original"}}},
	}}, sheet.SetCells{Sheet: ws.Name(), At: sheet.Ref{Row: 21}, Cells: [][]sheet.Cell{xlsAITextRow("Beyond sample")}}); err != nil {
		t.Fatal(err)
	}
	view.Select(ws, 1, 2, sheetview.Cell, false, false)
	view.Select(ws, 21, 0, sheetview.Cell, true, false)
	before := xlsAIXLSXBytes(t, x)
	d.Settle()
	aiClick(t, d, "ai.xlsFormulaBar")
	input, ok := d.A11yFind(a11y.RoleTextbox, i18n.T("ai.xlsFormulaInstruction"))
	if !ok {
		t.Fatal("formula instruction field is missing")
	}
	d.Click(center(input.Bounds))
	d.Type("Add sales and tax")
	aiClick(t, d, "ai.preview")
	waitAIXLS(t, d, func() bool { return s.aiChats[x.doc].draft.ready })
	aiClick(t, d, "ai.send")
	waitAIXLS(t, d, func() bool { return s.aiChats[x.doc].active == nil })
	entry := s.aiChats[x.doc].entries[0]
	if !entry.complete || entry.output.String() != "=SUM(A2:B2)" || entry.preview != "12" {
		t.Fatalf("formula result = %q, %q, %q", entry.output.String(), entry.preview, entry.errorKey)
	}
	if count := len(requests); count != 2 {
		t.Fatalf("sent %d requests, want exactly 2", count)
	}
	first, second := (<-requests).Messages[1].Content, (<-requests).Messages[1].Content
	for _, required := range []string{"Add sales and tax", "Sheet1", "Target cell: C2", "A1:C22", "Sales,Tax", "8,4,Original"} {
		if !strings.Contains(first, required) {
			t.Errorf("request missing %q: %q", required, first)
		}
	}
	if strings.Contains(first, "Beyond sample") || !strings.Contains(second, "close all quotes, references and parentheses") {
		t.Fatalf("unexpected sample/retry: %q / %q", first, second)
	}
	if cell := ws.Cell(1, 2); cell.Formula != "" {
		t.Fatal("formula was applied before confirmation")
	}
	saveAISidebarShot(t, d, "xlsx-ai-formula.png")
	aiClick(t, d, "ai.xlsWriteFormula")
	waitAIXLS(t, d, func() bool { return !x.calculating })
	if cell := ws.Cell(1, 2); cell.Formula != "SUM(A2:B2)" || cell.Value.Num != 12 {
		t.Fatalf("written cell = %+v", cell)
	}
	if !x.book.Undo() || !bytes.Equal(before, xlsAIXLSXBytes(t, x)) {
		t.Fatal("one undo did not restore the workbook bytes")
	}
}

func TestAIXLSAnalyzeAndExplain(t *testing.T) {
	d, s := xlsAIDriver(t, false)
	const analysis = "=Only plain text.\nSecond line."
	requests := xlsAIService(t, s, func(n int) string {
		if n == 1 {
			return "The formula sums A1 and B1."
		}
		return analysis
	})
	x := s.activeXLS()
	ws, view := x.current()
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{{
		{Value: sheet.Value{Kind: sheet.Number, Num: 8}}, {Value: sheet.Value{Kind: sheet.Number, Num: 4}},
		{Formula: "SUM(A1:B1)", Value: sheet.Value{Kind: sheet.Number, Num: 12}},
	}}}, sheet.SetCells{Sheet: ws.Name(), At: sheet.Ref{Row: 1000}, Cells: [][]sheet.Cell{xlsAITextRow("Beyond limit")}}); err != nil {
		t.Fatal(err)
	}
	if err := view.GoTo(ws, "A1:C3"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	grid, ok := d.A11yFind(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
	if !ok {
		t.Fatal("grid is missing")
	}
	r := view.grid.RectOf(0, 2).Offset(grid.Bounds.X, grid.Bounds.Y)
	d.RightClick(geom.Pt(r.X+r.W/2, r.Y+r.H/2))
	click(t, d, a11y.RoleMenuItem, i18n.T("ai.explainFormula"))
	waitAIXLS(t, d, func() bool { return s.aiChats[x.doc].draft.ready })
	aiClick(t, d, "ai.send")
	waitAISidebarText(t, d, "The formula sums A1 and B1.")
	chat := s.aiChats[x.doc]
	if chat.entries[0].input.write.insert != nil {
		t.Fatal("explanation exposed a write action")
	}
	select {
	case req := <-requests:
		for _, expected := range []string{"=SUM(A1:B1)", "Sheet1!A1,8", "Sheet1!B1,4"} {
			if !strings.Contains(req.Messages[1].Content, expected) {
				t.Fatalf("missing %q in %q", expected, req.Messages[1].Content)
			}
		}
	default:
		t.Fatal("missing explanation request")
	}
	if err := view.GoTo(ws, "A1:B2001"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	aiClick(t, d, "ai.analyzeRange")
	waitAIXLS(t, d, func() bool { return chat.draft.ready })
	waitAISidebarText(t, d, i18n.T("ai.xlsSelectionTruncated", "count", i18n.FormatNumber(2000)))
	saveAISidebarShot(t, d, "xlsx-ai-selection.png")
	aiClick(t, d, "ai.send")
	waitAIXLS(t, d, func() bool { return chat.active == nil })
	if len(requests) != 1 {
		t.Fatalf("analysis sent %d requests", len(requests))
	}
	req := (<-requests).Messages[1].Content
	if !strings.Contains(req, "truncated to the first 2000 cells") || strings.Contains(req, "Beyond limit") {
		t.Fatalf("analysis included the wrong scope")
	}
	copyButtons := d.A11yFindAll(a11y.RoleButton, i18n.T("ai.copy"))
	if len(copyButtons) < 2 {
		t.Fatalf("found %d Copy buttons", len(copyButtons))
	}
	d.Click(center(copyButtons[len(copyButtons)-1].Bounds))
	if got := d.Clipboard(); got != analysis {
		t.Fatalf("analysis clipboard = %q", got)
	}
	before := xlsAIXLSXBytes(t, x)
	aiClick(t, d, "ai.xlsInsertSheet")
	inserted := x.book.ActiveSheet()
	if cell := inserted.Cell(0, 0); cell.Formula != "" || cell.Value.Str != "=Only plain text." {
		t.Fatalf("inserted first cell = %+v", cell)
	}
	if cell := inserted.Cell(1, 0); cell.Value.Str != "Second line." {
		t.Fatalf("inserted second cell = %+v", cell)
	}
	if !x.book.Undo() || !bytes.Equal(before, xlsAIXLSXBytes(t, x)) {
		t.Fatal("undo did not restore workbook bytes after inserting a result sheet")
	}
}

func TestAIXLSPolicy(t *testing.T) {
	d, s := xlsAIDriver(t, true)
	x := s.activeXLS()
	ws, _ := x.current()
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{{{Formula: "1+2"}}}}); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("ai.xlsFormulaBar")); ok {
		t.Fatal("formula bar AI is visible under DisableAI")
	}
	for _, operation := range workbookAIOperations {
		if err := s.reg.Run("ai:" + string(operation)); err == nil {
			t.Fatalf("AI command %s is enabled under DisableAI", operation)
		}
	}
	s.paletteQuery = "ai:"
	if len(s.aiRibbon(x.doc)) != 0 || len(s.xlsAIContextItems(x, &sheet.Ref{})) != 0 || len(s.paletteItems()) != 0 {
		t.Fatal("AI ribbon, context items or palette survived DisableAI")
	}
}

func TestAIXLSProtectedHiddenFormula(t *testing.T) {
	d, s := xlsAIDriver(t, false)
	requests := xlsAIService(t, s, func(int) string { return "analysis" })
	x := s.activeXLS()
	ws, view := x.current()
	hidden := true
	unlocked := false
	if err := x.mutate(
		sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{{{Formula: `LEN("private-expression")`, Value: sheet.Value{Kind: sheet.Number, Num: 18}}}}},
		sheet.SetStyle{Sheet: ws.Name(), Rng: xlsRange(0, 0, 0, 0), Patch: sheet.StylePatch{FormulaHidden: &hidden}},
		sheet.SetStyle{Sheet: ws.Name(), Rng: xlsRange(0, 1, 0, 1), Patch: sheet.StylePatch{Locked: &unlocked}},
		sheet.ProtectSheet{Name: ws.Name(), Enable: true},
	); err != nil {
		t.Fatal(err)
	}
	ws, _ = x.current()
	if _, err := (workbookAI{shell: s, x: x}).capture(ai.ExplainFormula, "A1"); err == nil {
		t.Fatal("explicit address exposed hidden formula")
	}
	if err := s.reg.Run("ai:explainFormula"); err == nil {
		t.Fatal("command exposed hidden formula")
	}
	for _, item := range s.xlsAIContextItems(x, &sheet.Ref{}) {
		if item.Label == aiOperationLabel(ai.ExplainFormula) {
			t.Fatal("context menu exposed hidden formula")
		}
	}
	if err := view.GoTo(ws, "B1"); err != nil {
		t.Fatal(err)
	}
	for _, op := range []ai.Operation{ai.Formula, ai.AnalyzeRange} {
		if op == ai.AnalyzeRange {
			if err := view.GoTo(ws, "A1:B1"); err != nil {
				t.Fatal(err)
			}
		}
		req, err := (workbookAI{shell: s, x: x}).capture(op, "Calculate the value")
		if err != nil {
			t.Fatal(err)
		}
		s.openAIConversation(x.doc).draft = &aiDraft{operation: op, input: req}
		chat := s.aiChats[x.doc]
		s.prepareAIDraft(chat)
		waitAIXLS(t, d, func() bool { return chat.draft.ready })
		s.sendAI(chat)
		waitAIXLS(t, d, func() bool { return chat.active == nil })
		select {
		case req := <-requests:
			if body := req.Messages[1].Content; strings.Contains(body, "private-expression") || !strings.Contains(body, "18") {
				t.Fatalf("request did not contain only the safe value: %q", body)
			}
		default:
			t.Fatal("missing request")
		}
	}
}

func TestAIXLSStaleSendAndRetry(t *testing.T) {
	d, s := xlsAIDriver(t, false)
	requests := xlsAIService(t, s, func(int) string { return "=1" })
	x := s.activeXLS()
	ws, _ := x.current()
	set := func(text string) {
		t.Helper()
		if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{xlsAITextRow(text)}}); err != nil {
			t.Fatal(err)
		}
	}
	set("before")
	s.beginAI(ai.Formula, "Write one")
	chat := s.aiChats[x.doc]
	s.prepareAIDraft(chat)
	waitAIXLS(t, d, func() bool { return chat.draft.ready })
	set("after")
	s.sendAI(chat)
	waitAIXLS(t, d, func() bool { return chat.draft.ready })
	if len(requests) != 0 || !strings.Contains(chat.draft.input.sample, "after") {
		t.Fatal("stale Send did not rebuild the preview before dispatch")
	}
	s.sendAI(chat)
	waitAIXLS(t, d, func() bool { return chat.active == nil })
	if req := (<-requests).Messages[1].Content; !strings.Contains(req, "Write one") || !strings.Contains(req, "after") || strings.Contains(req, "before") {
		t.Fatalf("wrong request submitted: %q", req)
	}
	set("latest")
	s.retryAI(chat, chat.entries[0])
	waitAIXLS(t, d, func() bool { return chat.draft.ready })
	if len(requests) != 0 || !strings.Contains(chat.draft.input.sample, "latest") || chat.draft.input.task.Instruction != "Write one" {
		t.Fatal("Retry did not rebuild the preview with the original instruction")
	}
}

func waitAIXLS(t *testing.T, d *ui.Driver, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		d.Frame()
		if ready() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for worksheet AI")
}

func xlsAIXLSXBytes(t *testing.T, x *xlsDocument) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workbook.xlsx")
	if err := x.book.WriteCopy(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
