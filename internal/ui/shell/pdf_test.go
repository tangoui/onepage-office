package shell

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/pdfview"
)

func pdfFixture(name string) string {
	return filepath.Join("..", "..", "core", "pdf", "testdata", name+".pdf")
}

func TestOpenEncryptedPrompts(t *testing.T) {
	s := newTestShell(t, kind.Home)
	driver := driverFor(s)
	s.OpenPaths([]string{pdfFixture("encrypted")})
	driver.Settle()
	if _, ok := driver.A11yFind(a11y.RoleDialog, "输入密码"); !ok || len(s.ws.Docs()) != 1 {
		t.Fatal("encrypted document should prompt before opening a tab")
	}
	click(t, driver, a11y.RoleButton, "取消")
	if len(s.ws.Docs()) != 1 {
		t.Fatal("cancel opened a document tab")
	}
	s.OpenPaths([]string{pdfFixture("encrypted")})
	driver.Settle()
	s.pdf.passwordSignal().Set("incorrect")
	click(t, driver, a11y.RoleButton, "打开")
	if !s.pdf.passwordOpen || len(s.ws.Docs()) != 1 {
		t.Fatal("incorrect password should leave the prompt open")
	}
	s.pdf.passwordSignal().Set("1234")
	click(t, driver, a11y.RoleButton, "打开")
	if s.pdf.passwordOpen || s.activePDF() == nil || len(s.ws.Docs()) != 2 {
		t.Fatal("valid password did not open the document")
	}
}

func TestRenderOnlySettledPages(t *testing.T) {
	calls := make(chan int, 100)
	var q pdfRenderQueue
	defer q.stop()
	for i := range 50 {
		q.request(50*time.Millisecond, []int{i, i + 1, i + 2}, func(_ context.Context, page int) {
			calls <- page
		})
	}
	var got []int
	limit := time.NewTimer(250 * time.Millisecond)
	defer limit.Stop()
	for {
		select {
		case n := <-calls:
			got = append(got, n)
		case <-limit.C:
			if !reflect.DeepEqual(got, []int{49, 50, 51}) {
				t.Fatalf("rendered pages = %v", got)
			}
			return
		}
	}
}

func TestPDFPrefetchYieldsToNewVisiblePages(t *testing.T) {
	var q pdfRenderQueue
	defer q.stop()
	calls := make(chan int, 3)
	render := func(_ context.Context, page int) { calls <- page }
	q.requestWithPrefetch(0, []int{1, 2}, 1, render)
	select {
	case page := <-calls:
		if page != 1 {
			t.Fatalf("prefetched %d before the visible page", page)
		}
	case <-time.After(time.Second):
		t.Fatal("visible page was not rendered")
	}
	q.requestWithPrefetch(0, []int{3}, 1, render)
	select {
	case page := <-calls:
		if page != 3 {
			t.Fatalf("stale prefetch ran before the latest visible page: %d", page)
		}
	case <-time.After(time.Second):
		t.Fatal("updated visible page was not rendered")
	}
}

func TestZoomHugePage(t *testing.T) {
	e, err := sharedPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := e.Open(t.Context(), pdfFixture("big"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	var img *image.RGBA
	img, err = doc.Render(t.Context(), 0, 4, engine.RenderOpt{MaxPixels: pdfMaxPixels})
	if err != nil || img.Bounds().Dx()*img.Bounds().Dy() > pdfMaxPixels {
		t.Fatalf("huge page rendered outside the image budget: %v", err)
	}
}

func TestStatusPageTracksScroll(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	if _, ok := d.FindText("页面 1 / 3"); !ok {
		t.Fatal("first page not in status bar")
	}
	d.Scroll(geom.Pt(650, 500), 900)
	d.Settle()
	if _, ok := d.FindText("页面 2 / 3"); !ok {
		t.Fatal("status did not track the visible page")
	}
}

func TestThumbDragReorders(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	s.movePDFThumbs(v, 0, 3)
	text, err := v.Session.Doc().Text(t.Context(), 2)
	if err != nil || !strings.Contains(string(text.Runes), "page 1") || !s.ws.Active().Dirty {
		t.Fatalf("last page = %q, error = %v, dirty = %v", string(text.Runes), err, s.ws.Active().Dirty)
	}
}

func TestThumbMultiSelectRotate(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	v.SelectPage(0, true, false)
	v.SelectPage(2, true, false)
	s.rotatePDFPages(v, 90)
	if !reflect.DeepEqual(v.Rotations, []int{90, 0, 90}) {
		t.Fatalf("rotations = %v", v.Rotations)
	}
}

func TestOutlineJumps(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("outline")})
	v := s.activePDF()
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "目录")
	if len(v.Outline) < 1 {
		t.Fatal("fixture has no outline")
	}
	entry := v.Outline[0]
	if len(entry.Children) > 0 {
		entry = entry.Children[0]
	}
	click(t, d, a11y.RoleButton, entry.Title)
	if v.Current != entry.Page {
		t.Fatalf("current page = %d, want %d", v.Current, entry.Page)
	}
}

func TestFindNextPrev(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	s.findPDF(v, "GoOffice")
	if len(v.Hits) != 3 || v.Hit != 0 {
		t.Fatalf("find returned %+v at %d", v.Hits, v.Hit)
	}
	v.StepHit(-1)
	if v.Hit != 2 {
		t.Fatalf("previous = %d", v.Hit)
	}
	v.StepHit(1)
	if v.Hit != 0 {
		t.Fatalf("next = %d", v.Hit)
	}
}

func TestSelectAndCopy(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	page := s.pdfPageText(v, 0)
	v.SelectText(0, page, page.Boxes[0].Min, page.Boxes[3].Max)
	var clipboard string
	copyPDFSelection(v, func(text string) { clipboard = text })
	if clipboard != "This" || len(v.Selection.Rects) != 1 {
		t.Fatalf("selection copied %q, boxes = %v", clipboard, v.Selection.Rects)
	}
}

func TestEachToolCreatesAnnot(t *testing.T) {
	start, end := engine.Point{X: 40, Y: 200}, engine.Point{X: 90, Y: 230}
	selection := pdfview.TextSelection{Page: 0, Rects: []engine.Rect{{Min: start, Max: end}}, Text: "预算"}
	for _, tt := range []struct{ tool, kind string }{
		{"select", ""}, {"hand", ""}, {"hl", "highlight"}, {"ul", "underline"}, {"st", "strike"},
		{"note", "note"}, {"pen", "ink"}, {"rect", "rect"}, {"ellipse", "ellipse"}, {"line", "line"},
		{"arrow", "arrow"}, {"text", "text"}, {"img", "image"}, {"link", "link"},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			a, ok := buildPDFAnnot(tt.tool, start, end, []engine.Point{start, end}, selection, defaultPDFInk, 2)
			if ok != (tt.kind != "") || a.Type != tt.kind {
				t.Fatalf("tool %q created %+v", tt.tool, a)
			}
			if ok && (a.Rect.Min.X > start.X || a.Rect.Max.X <= start.X || a.Rect.Max.Y <= a.Rect.Min.Y) {
				t.Fatalf("invalid placement %+v", a.Rect)
			}
		})
	}
}

func TestMoveResizeAnnot(t *testing.T) {
	from, to := engine.Point{X: 20, Y: 40}, engine.Point{X: 80, Y: 90}
	a, ok := buildPDFAnnot("arrow", from, to, nil, pdfview.TextSelection{}, defaultPDFInk, 2)
	if !ok {
		t.Fatal("arrow was not created")
	}
	moved := transformPDFAnnot(a, engine.Point{X: 10, Y: 5}, false)
	if moved.Line[0] != (engine.Point{X: 30, Y: 45}) || moved.Rect.Max.X != a.Rect.Max.X+10 {
		t.Fatalf("moved arrow %+v", moved)
	}
	resized := transformPDFAnnot(moved, engine.Point{X: 20, Y: 30}, true)
	if resized.Rect.Min != moved.Rect.Min || resized.Line[1].Y <= moved.Line[1].Y {
		t.Fatalf("resized arrow %+v", resized)
	}
}

func TestAnnotOnRotatedPage(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("rotated")})
	v := s.activePDF()
	from, to := engine.Point{X: 100, Y: 360}, engine.Point{X: 50, Y: 280}
	for _, tool := range []string{"rect", "arrow"} {
		a, ok := buildPDFAnnot(tool, from, to, nil, pdfview.TextSelection{}, defaultPDFInk, 2)
		if !ok {
			t.Fatal(tool)
		}
		if _, err := v.Session.AddAnnot(t.Context(), 1, a); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "rotated.pdf")
	if err := v.Session.SaveAs(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	eng, _ := sharedPDFEngine()
	doc, err := eng.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	items, err := doc.Annotations(t.Context(), 1)
	if err != nil || len(items) != 2 || items[1].Line != ([2]engine.Point{from, to}) || items[0].Rect.Min != to {
		t.Fatalf("rotated annots: %+v, %v", items, err)
	}
}

func TestShowHideAnnots(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("annots")})
	for _, want := range []bool{true, false} {
		if err := s.reg.Run("pd:showann"); err != nil || s.activePDF().HideAnnots != want {
			t.Fatalf("show/hide state = %t, error = %v", s.activePDF().HideAnnots, err)
		}
	}
}

func TestSignaturePersist(t *testing.T) {
	dir := t.TempDir()
	st, warnings := store.Open(dir)
	if len(warnings) > 0 {
		t.Fatal(warnings)
	}
	image, err := pdfSignaturePNG("张明远", nil, pdfInkColors[4])
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSignature(image); err != nil {
		t.Fatal(err)
	}
	reopened, _ := store.Open(dir)
	items, err := reopened.Signatures()
	if err != nil || len(items) != 1 || !bytes.Equal(items[0], image) {
		t.Fatalf("saved signatures = %d, %v", len(items), err)
	}
}

func TestStampPlaced(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	start := engine.Point{X: 190, Y: 280}
	s.placePDFStamp(v, 0, start, pdfStamps()[0])
	path := filepath.Join(t.TempDir(), "stamp.pdf")
	if err := v.Session.SaveAs(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	e, _ := sharedPDFEngine()
	doc, err := e.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	as, err := doc.Annotations(t.Context(), 0)
	if err != nil || len(as) != 1 || as[0].Type != "stamp" || as[0].Rect.Min != start || as[0].Contents != "已审核" {
		t.Fatalf("stamp = %+v, %v", as, err)
	}
	img, err := doc.Render(t.Context(), 0, 1, engine.RenderOpt{Annotations: true})
	if err != nil {
		t.Fatal(err)
	}
	for y := 280; y < 324; y++ {
		for x := 190; x < 310; x++ {
			p := img.RGBAAt(x, y)
			if int(p.R)-int(p.G) > 100 {
				return
			}
		}
	}
	t.Fatal("stamp has no red pixels")
}

func TestUndoAcrossPageOps(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	a, _ := buildPDFAnnot("note", engine.Point{X: 33, Y: 45}, engine.Point{}, nil, pdfview.TextSelection{}, defaultPDFInk, 2)
	s.addPDFAnnot(v, pdfAnnotation{0, a})
	s.applyPDFPageOp(v, v.Session.DeletePages([]int{1}))
	if v.Session.Doc().PageCount() != 2 {
		t.Fatal("delete did not remove the annotated page")
	}
	s.travelPDF(v, false)
	if v.Session.Doc().PageCount() != 3 {
		t.Fatal("undo did not restore page")
	}
	items, err := v.Session.Doc().Annotations(t.Context(), 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("restored annotations = %v, %v", items, err)
	}
	s.travelPDF(v, false)
	items, err = v.Session.Doc().Annotations(t.Context(), 0)
	if err != nil || len(items) != 0 || s.ws.Active().Dirty {
		t.Fatalf("undo annotation = %v, %v, dirty %t", items, err, s.ws.Active().Dirty)
	}
}

func TestExtractRangeParse(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  []int
	}{
		{"1,3-5", []int{1, 3, 4, 5}}, {"5-3", []int{3, 4, 5}}, {"1，2, 3 3", []int{1, 2, 3}},
		{"0,5-1000000000,99,99x", []int{5, 6}}, {"a,8,999999999999999999999999999", nil},
	} {
		if got := parsePDFRange(tt.input, 6); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestDeleteConfirm(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	v := s.activePDF()
	if err := s.reg.Run("pd:pg:del"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, "删除页面"); !ok || len(v.Sizes) != 3 {
		t.Fatal("delete should wait for confirmation")
	}
	click(t, d, a11y.RoleButton, "取消")
	if len(v.Sizes) != 3 {
		t.Fatal("cancel deleted the page")
	}
	if err := s.reg.Run("pd:pg:del"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleButton, "删除")
	if len(v.Sizes) != 2 {
		t.Fatal("confirmation did not delete the page")
	}
}

func TestSaveDetectsExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.pdf")
	original, err := os.ReadFile(pdfFixture("simple"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{path})
	v := s.activePDF()
	if err := os.WriteFile(path, []byte("another program edited this file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.Session.Save(t.Context()); !errors.Is(err, pdfview.ErrExternalChange) {
		t.Fatalf("save = %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "another program edited this file" {
		t.Fatalf("external data changed: %q, %v", got, err)
	}
}

func TestCloseDirtyPrompts(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	a, _ := buildPDFAnnot("note", engine.Point{X: 20, Y: 20}, engine.Point{}, nil, pdfview.TextSelection{}, defaultPDFInk, 2)
	s.addPDFAnnot(v, pdfAnnotation{0, a})
	d := driverFor(s)
	s.close(s.ws.Active().ID)
	d.Settle()
	for _, name := range []string{"保存", "不保存", "取消"} {
		if _, ok := d.A11yFind(a11y.RoleButton, name); !ok {
			t.Errorf("missing close option %q", name)
		}
	}
	click(t, d, a11y.RoleButton, "取消")
	if len(s.ws.Docs()) != 2 {
		t.Fatal("cancel closed document")
	}
	s.close(s.ws.Active().ID)
	d.Settle()
	click(t, d, a11y.RoleButton, "不保存")
	if len(s.ws.Docs()) != 1 {
		t.Fatal("discard did not close document")
	}
}

func TestPrintRangeBuildsPDF(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	s.pdf.print = func(data []byte, copies int) error {
		e, _ := sharedPDFEngine()
		d, err := e.OpenBytes(t.Context(), data, "")
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		if d.PageCount() != 1 || copies != 2 {
			t.Fatalf("print pages=%d copies=%d", d.PageCount(), copies)
		}
		text, err := d.Text(t.Context(), 0)
		if err != nil || !strings.Contains(string(text.Runes), "page 2") {
			t.Fatalf("printed text %q, %v", text.Runes, err)
		}
		return nil
	}
	if err := s.printPDF(t.Context(), v, []int{2}, false, false, 2); err != nil {
		t.Fatal(err)
	}
}

func TestToolMergeSplitCompress(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := pdfFixture("simple")
	merged := filepath.Join(dir, "merged.pdf")
	if _, err := runPDFTool(ctx, pdfToolJob{mode: "merge", files: []pdfToolFile{{path: path, pages: 3}, {path: path, pages: 3}}, out: merged}); err != nil {
		t.Fatal(err)
	}
	if _, err := runPDFTool(ctx, pdfToolJob{mode: "split", files: []pdfToolFile{{path: merged, pages: 6}}, out: dir, ranges: [][2]int{{1, 3}, {4, 6}}}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "compressed.pdf")
	result, err := runPDFTool(ctx, pdfToolJob{mode: "compress", files: []pdfToolFile{{path: merged, pages: 6}}, out: out})
	if err != nil || result.before <= 0 || result.after > result.before {
		t.Fatalf("compress = %+v, %v", result, err)
	}
	for name, want := range map[string]int{"merged.pdf": 6, "merged-pages-1-3.pdf": 3, "merged-pages-4-6.pdf": 3, "compressed.pdf": 6} {
		e, _ := sharedPDFEngine()
		d, err := e.Open(ctx, filepath.Join(dir, name), "")
		if err != nil {
			t.Fatal(err)
		}
		count := d.PageCount()
		d.Close()
		if count != want {
			t.Fatalf("%s has %d pages, want %d", name, count, want)
		}
	}
}

func TestPDFSelectAllShortcut(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	d.Key(input.KeyA, input.ModMeta)
	d.Key(input.KeyC, input.ModMeta)
	if !strings.Contains(d.Clipboard(), "page 1 of the GoOffice PDF fixture") {
		t.Fatalf("selected text copied %q", d.Clipboard())
	}
}

func TestCloseOtherTabsReleasesPDFSession(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	pdf := s.ws.Active()
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "ooxml", "testdata", "basic.docx")})
	d := driverFor(s)
	s.closePDFTabGroup(s.ws.Active().ID, false)
	d.Settle()
	if pdf.Payload != nil || len(s.ws.Docs()) != 2 {
		t.Fatal("closing other tabs left the PDF session open")
	}
}

func TestExportPDFAnnotationFormats(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("annots")})
	v := s.activePDF()
	s.loadPDFAnnots(v)
	markdown := pdfAnnotationSummary(v.annotations, true)
	if !strings.Contains(markdown, "### 第 1 页") || !strings.Contains(markdown, "Existing highlight") {
		t.Fatalf("Markdown summary = %q", markdown)
	}
	xlsx, err := pdfAnnotationWorkbook(v.annotations)
	if err != nil || !bytes.HasPrefix(xlsx, []byte("PK")) {
		t.Fatalf("XLSX export = %d bytes, %v", len(xlsx), err)
	}
	fdf, err := engine.ExportFDF(t.Context(), v.Session.Doc())
	if err != nil || !bytes.HasPrefix(fdf, []byte("%FDF-")) || !bytes.Contains(fdf, []byte("/Page 0")) {
		t.Fatalf("FDF export = %q, %v", fdf, err)
	}
}

func TestPDFAnnotationSidebarKeepsStartToolsEnabled(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("annots")})
	d := driverFor(s)
	s.activePDF().SideTab = 2
	s.loadPDFAnnots(s.activePDF())
	s.changed()
	d.Settle()
	for _, name := range []string{"选择", "抓手", "高亮", "下划线"} {
		n, ok := d.A11yFind(a11y.RoleButton, name)
		if !ok || n.States&a11y.Disabled != 0 {
			t.Errorf("PDF toolbar %q unavailable with annotation sidebar", name)
		}
	}
	if _, ok := d.A11yFind(a11y.RoleButton, "高亮批注"); !ok {
		t.Fatal("annotation entry needs a distinct accessible name")
	}
}

func TestPDFTextAnnotationEditsOnPageWithIME(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "文本框")
	d.Click(geom.Pt(560, 360))
	d.Settle()
	field, ok := d.A11yFind(a11y.RoleTextbox, "编辑文本框批注")
	if !ok || field.Bounds.Y < 349 || field.Bounds.Y > 375 {
		t.Fatalf("inline text field missing at page click: %+v", field)
	}
	if _, ok := d.A11yFind(a11y.RoleDialog, "文本框"); ok {
		t.Fatal("editing raised a dialog")
	}
	if on, _ := d.TextInputActive(); !on {
		t.Fatal("input method client is inactive")
	}
	d.Compose("yu", 2)
	d.Type("预算报告")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	items, err := s.activePDF().Session.Doc().Annotations(t.Context(), 0)
	if err != nil || len(items) != 1 || items[0].Contents != "预算报告" {
		t.Fatalf("annotation after inline edit = %+v, %v", items, err)
	}
}

func TestPDFInlineTextCommitsWhenSwitchingTabs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		finish func(*testing.T, *ui.Driver)
	}{
		{"switch tab", func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleTab, "首页") }},
		{"press outside", func(_ *testing.T, d *ui.Driver) { d.Click(geom.Pt(660, 420)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t, kind.Home)
			s.OpenPaths([]string{pdfFixture("simple")})
			d := driverFor(s)
			t.Cleanup(d.Runner().Close)
			view := s.activePDF()
			click(t, d, a11y.RoleButton, "文本框")
			d.Click(geom.Pt(560, 360))
			d.Settle()
			d.Type("切换标签前保存")
			tc.finish(t, d)
			items, err := view.Session.Doc().Annotations(t.Context(), 0)
			if err != nil || len(items) != 1 || items[0].Contents != "切换标签前保存" || view.inlineText != nil {
				t.Fatalf("inline text after committing = %+v, %v", items, err)
			}
		})
	}
}

func TestPDFAnnotationCardReservesBothCommentLines(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("2026 年度预算报告")})
	v := s.activePDF()
	v.SideTab = 2
	s.loadPDFAnnots(v)
	d := driverFor(s)
	body, ok := d.FindText("这个比例要在董事会上重点说明")
	reply, found := d.FindText("1 条答复")
	if !ok || !found || reply.Y < body.Y+32 {
		t.Fatalf("comment and reply must reserve separate rows: %+v, %+v", body, reply)
	}
}
