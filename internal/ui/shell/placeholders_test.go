package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/pdfview"
)

func TestWordSpellingPreferenceControlsPaint(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	s.ws.Active().Payload = newWordDocument()
	v := s.activeDocument()
	v.editor.Type("mispeling word", time.Now())
	d := driverFor(s)
	waves := func() int {
		n := 0
		for _, op := range d.Runner().List().Ops {
			if line, ok := op.(paint.FillPath); ok && line.Color.R == 220 && line.Color.G == 47 {
				n++
			}
		}
		return n
	}
	if waves() == 0 {
		t.Fatal("spelling checker did not underline a misspelled word")
	}
	prefs := s.st.Settings()
	prefs.DisableLiveSpelling = true
	if err := s.st.SaveSettings(prefs); err != nil {
		t.Fatal(err)
	}
	d.Runner().Post(s.changed)
	d.Settle()
	if waves() != 0 {
		t.Fatal("spelling underline still present after disabling it")
	}
	s.openWordSpelling(v)
	if !v.review.spelling.open || len(v.review.spelling.issues) != 1 {
		t.Fatal("on-demand spelling should work with live checks disabled")
	}
}

func TestHomePDFWordToolAndResolveAnnotation(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.opener = func(k kind.Kind) ([]string, error) {
		if k != kind.PDF {
			t.Fatalf("picked non-PDF kind %v", k)
		}
		return []string{pdfFixture("simple")}, nil
	}
	if err := s.reg.Run("conv"); err != nil {
		t.Fatal(err)
	}
	v := s.activePDF()
	if v == nil || !v.conversion.open || v.conversion.format != "doc" {
		t.Fatal("home tool did not open the Word conversion dialog")
	}
	a, ok := buildPDFAnnot("note", engine.Point{X: 33, Y: 45}, engine.Point{}, nil, pdfview.TextSelection{}, defaultPDFInk, 2)
	if !ok {
		t.Fatal("failed to create the fixture annotation")
	}
	s.addPDFAnnot(v, pdfAnnotation{0, a})
	check := func(want bool, menuLabel string) {
		t.Helper()
		annots, err := v.Session.Doc().Annotations(t.Context(), 0)
		if err != nil || len(annots) != 1 || annots[0].Resolved != want {
			t.Fatalf("annotations %+v, error %v", annots, err)
		}
		for _, item := range s.pdfAnnotMenu(v, pdfAnnotation{0, annots[0]}) {
			if item.Label == menuLabel && item.Run != nil && item.Stage == "" {
				item.Run()
				return
			}
		}
		t.Fatalf("missing annotation action %q", menuLabel)
	}
	check(false, "标为完成")
	check(true, "重新打开批注")
	check(false, "标为完成")
}

func TestWorkbookReviewShowsSpellingAndCellChanges(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	doc := s.ws.Active()
	after, before := sheet.NewWorkbook(), sheet.NewWorkbook()
	defer before.Close()
	doc.Payload = newXLSDocument(doc, after)
	defer s.releaseXLS(doc)
	for book, word := range map[*sheet.Workbook]string{after: "mispeling", before: "spelling"} {
		if err := book.Do(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: word}}}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.reg.Run("x:spell"); err != nil {
		t.Fatal(err)
	}
	if r := s.proofing.results; len(r) != 1 || r[0].location != "Sheet1 · A1" || r[0].text != "mispeling" {
		t.Fatalf("spelling review = %+v", r)
	}
	if r := compareWorkbookCells(before, after); len(r) != 1 || r[0].result.text != "spelling → mispeling" {
		t.Fatalf("comparison = %+v", r)
	}
}

func TestPinnedTabsAndNewWindowMenu(t *testing.T) {
	s := newTestShell(t, kind.Home)
	first, _ := s.ws.Open(filepath.Join(t.TempDir(), "first.docx"))
	second, _ := s.ws.Open(filepath.Join(t.TempDir(), "second.docx"))
	var opened string
	s.openWindow = func(path string) { opened = path }
	items := s.tabMenu(nil, 2, second)
	items[len(items)-2].Run()
	if item := items[len(items)-1]; item.Run == nil || item.Stage != "" || item.Disabled {
		t.Fatalf("pin menu unavailable: %+v", item)
	}
	s.ws.Pin(second.ID)
	if opened != second.Path || s.ws.Docs()[1] != second || !second.Pinned {
		t.Fatalf("new window sent %q, pinned tabs %+v", opened, s.ws.Docs())
	}
	s.ws.Move(1, 2)
	if s.ws.Docs()[1] != second {
		t.Fatal("pinned tab crossed into the unpinned tabs")
	}
	s.ws.Pin(second.ID)
	s.ws.Move(1, 2)
	if s.ws.Docs()[1] != first || second.Pinned {
		t.Fatal("unpinning should restore normal tab movement")
	}
}

func TestFileMenuWordPageSetupAndImageExport(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	doc := s.ws.Active()
	doc.Payload = newWordDocument()
	s.activeDocument().editor.Type("Export this page", time.Now())
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "文件")
	click(t, d, a11y.RoleMenuItem, "页面设置…")
	if _, ok := d.A11yFind(a11y.RoleDialog, "页面设置"); !ok {
		t.Fatal("page setup did not open")
	}
	out := filepath.Join(t.TempDir(), "page.png")
	if err := s.writeOfficeImages(t.Context(), doc, out); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if im, err := png.DecodeConfig(file); err != nil || im.Width == 0 || im.Height == 0 {
		t.Fatalf("exported image config = %+v, %v", im, err)
	}
}
