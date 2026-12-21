package shell

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
)

func openPDFParityFixture(t *testing.T) *Shell {
	t.Helper()
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	return s
}

func TestPDFParityReadingAndPlayback(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	v := s.activePDF()
	click(t, d, a11y.RoleButton, "阅读模式")
	if !v.Reading {
		t.Fatal("reading mode did not open")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "播放")
	click(t, d, a11y.RoleButton, "下一页")
	if v.Current != 1 {
		t.Fatalf("playback page = %d", v.Current)
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	if v.Reading || v.Current != 1 {
		t.Fatalf("playback exit: reading=%t, page=%d", v.Reading, v.Current)
	}
	click(t, d, a11y.RoleButton, "背景色")
	click(t, d, a11y.RoleMenuItem, "护眼绿")
	if v.Session.Dirty() {
		t.Fatal("a reading tint must not edit the PDF")
	}
}

func TestPDFParityInsertionRibbon(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "插入")
	v := s.activePDF()
	pages := len(v.Sizes)
	click(t, d, a11y.RoleButton, "插入页面")
	click(t, d, a11y.RoleMenuItem, "空白页")
	if len(v.Sizes) != pages+1 {
		t.Fatalf("page count = %d after insertion", len(v.Sizes))
	}
	click(t, d, a11y.RoleButton, "页码")
	if !v.advanced.headerOpen {
		t.Fatal("page number dialog did not open")
	}
	click(t, d, a11y.RoleButton, "取消")
	click(t, d, a11y.RoleButton, "水印")
	click(t, d, a11y.RoleMenuItem, "内部资料")
	page, err := v.Session.Doc().Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(page.Runes), "内部资料") {
		t.Fatalf("watermarked page text = %q, %v", string(page.Runes), err)
	}
}

func TestPDFParityCommentTransfer(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	file := filepath.Join(t.TempDir(), "comments.json")
	s.pdf.exportOutput = func(_, _ string) (string, error) { return file, nil }
	s.pdf.pickAnnotations = func() ([]string, error) { return []string{file}, nil }
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "批注")
	click(t, d, a11y.RoleButton, "打字机")
	d.Click(geom.Pt(560, 360))
	d.Type("Typewriter note")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "批注管理")
	click(t, d, a11y.RoleMenuItem, "筛选批注")
	if _, ok := d.A11yFind(a11y.RoleCombobox, "批注类型"); !ok {
		t.Fatal("comment type filter did not open")
	}
	click(t, d, a11y.RoleButton, "批注管理")
	click(t, d, a11y.RoleMenuItem, "导出可导入的批注 (JSON)")
	if data, err := os.ReadFile(file); err != nil || !bytes.Contains(data, []byte("Typewriter note")) {
		t.Fatalf("comment export = %s, %v", data, err)
	}
	click(t, d, a11y.RoleButton, "批注管理")
	click(t, d, a11y.RoleMenuItem, "导入批注")
	items, err := v.Session.Doc().Annotations(t.Context(), 0)
	if err != nil || len(items) != 2 || items[0].Contents != items[1].Contents || items[0].ID == items[1].ID {
		t.Fatalf("annotations after import = %+v, %v", items, err)
	}
}

func TestPDFParityTextExport(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "转换")
	click(t, d, a11y.RoleButton, "转 TXT")
	v := s.activePDF()
	path := filepath.Join(t.TempDir(), "document.txt")
	v.conversion.destinationSignal().Set(path)
	v.conversion.recognizeSignal().Set(false)
	click(t, d, a11y.RoleButton, "开始转换")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "page 1") {
		t.Fatalf("exported text = %q, %v", data, err)
	}
}

func TestPDFParityReversePages(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "逆序")
	v := s.activePDF()
	p, err := v.Session.Doc().Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(p.Runes), "page 3") {
		t.Fatalf("first page = %q, %v", string(p.Runes), err)
	}
	s.travelPDF(v, false)
	p, err = v.Session.Doc().Text(t.Context(), 0)
	if err != nil || !strings.Contains(string(p.Runes), "page 1") {
		t.Fatalf("first page after undo = %q, %v", string(p.Runes), err)
	}
}

func TestPDFParityAutoScroll(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "自动滚动")
	click(t, d, a11y.RoleMenuItem, "+1×")
	v := s.activePDF()
	before := v.ScrollY
	d.Advance(100 * time.Millisecond)
	d.Frame()
	if v.ScrollY <= before {
		t.Fatalf("auto scroll did not advance from %.2f", before)
	}
	click(t, d, a11y.RoleButton, "自动滚动")
	click(t, d, a11y.RoleMenuItem, "停止滚动")
	if v.reader.speed != 0 {
		t.Fatal("autoscroll did not stop")
	}
}

func TestPDFParitySplitResizeAndDeskew(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	v := s.activePDF()
	click(t, d, a11y.RoleTab, "页面")
	width, height := v.Sizes[0][0], v.Sizes[0][1]
	n := len(v.Sizes)
	click(t, d, a11y.RoleButton, "拆分单页")
	click(t, d, a11y.RoleButton, "确定")
	if len(v.Sizes) != n+1 || math.Abs(v.Sizes[0][0]-width/2) > 1 || math.Abs(v.Sizes[1][0]-width/2) > 1 {
		t.Fatalf("split sizes: %v", v.Sizes)
	}
	s.travelPDF(v, false)
	d.Settle()
	click(t, d, a11y.RoleButton, "页面尺寸")
	v.pageAdjust.choiceSignal().Set("letter")
	click(t, d, a11y.RoleButton, "确定")
	if size := v.Sizes[0]; math.Abs(size[0]-612) > 1 || math.Abs(size[1]-792) > 1 {
		t.Fatalf("Letter dimensions = %v", size)
	}
	s.travelPDF(v, false)
	d.Settle()
	before, err := v.Session.Doc().Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "纠偏")
	v.pageAdjust.choiceSignal().Set("4")
	click(t, d, a11y.RoleButton, "确定")
	after, err := v.Session.Doc().Text(t.Context(), 0)
	if err != nil || len(after.Boxes) == 0 || !strings.Contains(string(after.Runes), "page 1") {
		t.Fatalf("deskew text = %q, %v", string(after.Runes), err)
	}
	if after.Boxes[0] == before.Boxes[0] || v.Sizes[0] != [2]float64{width, height} {
		t.Fatalf("deskew bounds = %v, dimensions = %v", after.Boxes[0], v.Sizes[0])
	}
}

func TestPDFParityAddAndFillFormField(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	v := s.activePDF()
	click(t, d, a11y.RoleTab, "表单编辑")
	click(t, d, a11y.RoleButton, "添加域")
	d.Drag(geom.Pt(560, 360), geom.Pt(740, 390))
	d.Settle()
	click(t, d, a11y.RoleTextbox, "域名称")
	d.Type("Customer")
	click(t, d, a11y.RoleButton, "确定")
	bounds, err := engine.PDFFormBounds(t.Context(), v.Session.Doc())
	if err != nil || len(bounds[0]) != 1 {
		t.Fatalf("added field bounds = %v, %v, dialog error %q, name %q", bounds, err, v.formEditor.err, v.formEditor.labelSignal().Peek())
	}
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, "高亮表单域")
	if !v.formView.highlight || len(v.formView.bounds[0]) != 1 {
		t.Fatal("field highlight did not load the new widget")
	}
	click(t, d, a11y.RoleButton, "填写表单")
	click(t, d, a11y.RoleTextbox, "Customer")
	d.Type("Ada Lovelace")
	click(t, d, a11y.RoleButton, "确定")
	out := filepath.Join(t.TempDir(), "filled.pdf")
	if err := v.Session.WriteCopy(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := eng.Open(t.Context(), out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	value, err := engine.ReadFillableForm(t.Context(), reopened)
	if err != nil || value.Forms[0].TextFields[0].Value != "Ada Lovelace" {
		t.Fatalf("filled fields = %+v, %v", value, err)
	}
}

func TestPDFParityAutomaticDeskew(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	if !s.runPDFRewrite(v, "", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.ApplyDeskew(ctx, doc, []engine.DeskewPage{{Page: 0, Angle: 6}, {Page: 1, Angle: -5}})
	}) {
		t.Fatal("could not create tilted pages")
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "纠偏")
	click(t, d, a11y.RoleButton, "自动检测")
	p := &v.pageAdjust.deskew
	if angle, _ := pdfDeskewAngle(v.pageAdjust.choiceSignal().Peek()); math.Abs(angle+6) > 1 || p.image == nil || p.image == p.source {
		t.Fatalf("preview angle = %q, preview = %t", v.pageAdjust.choiceSignal().Peek(), p.image != nil && p.image != p.source)
	}
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "10-deskew.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(t, d, a11y.RoleCheckbox, "全部页面")
	click(t, d, a11y.RoleButton, "确定")
	out := filepath.Join(t.TempDir(), "deskewed.pdf")
	if err := v.Session.WriteCopy(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := eng.Open(t.Context(), out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	for page := range 2 {
		angle, err := engine.DetectDeskew(t.Context(), doc, page)
		if err != nil || math.Abs(angle) > 1 {
			t.Fatalf("page %d still tilted by %v degrees (%v)", page+1, angle, err)
		}
	}
}

func TestPDFParityBatchOperations(t *testing.T) {
	s := openPDFParityFixture(t)
	var printed []byte
	s.pdf.print = func(data []byte, _ int) error { printed = data; return nil }
	source, err := os.ReadFile(pdfFixture("simple"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")}
	for _, path := range files {
		if err := os.WriteFile(path, source, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s.opener = func(kind.Kind) ([]string, error) { return files, nil }
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "工具")
	click(t, d, a11y.RoleButton, "批量打印")
	click(t, d, a11y.RoleButton, i18n.T("batch.files"))
	click(t, d, a11y.RoleButton, i18n.T("shell.commands.print"))
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	job, err := eng.OpenBytes(t.Context(), printed, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := job.PageCount(); got != 6 {
		t.Errorf("combined print job contains %d pages", got)
	}
	job.Close()
	click(t, d, a11y.RoleButton, "批量重命名")
	click(t, d, a11y.RoleButton, i18n.T("batch.files"))
	click(t, d, a11y.RoleTextbox, "文件名前缀")
	d.Type("renamed")
	click(t, d, a11y.RoleButton, "批量重命名")
	for _, file := range []string{"renamed-01.pdf", "renamed-02.pdf"} {
		if data, err := os.ReadFile(filepath.Join(dir, file)); err != nil || !bytes.Equal(data, source) {
			t.Fatalf("renamed PDF %q: %v", file, err)
		}
	}
}

func TestCapturePDFParityRibbon(t *testing.T) {
	dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE")
	if dir == "" {
		t.Skip("explicit offline evidence capture")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	s := openPDFParityFixture(t)
	s.pdf.print = func([]byte, int) error { return nil }
	v := s.activePDF()
	img, err := v.Session.Doc().Render(t.Context(), 0, 1, engine.RenderOpt{Annotations: true})
	if err != nil {
		t.Fatal(err)
	}
	key := cache.Key{DocID: v.id, Page: 0, Annotations: true}
	s.pdf.images.Put(key, img)
	v.renderer.previous[0] = key
	d := driverFor(s)
	for _, tab := range [][2]string{
		{"开始", "01-home.png"}, {"批注", "02-comments.png"}, {"编辑", "03-edit.png"}, {"插入", "04-insert.png"},
		{"页面", "05-page.png"}, {"转换", "06-convert.png"}, {"保护", "07-protect.png"}, {"工具", "08-tools.png"},
		{"表单编辑", "09-form.png"},
	} {
		click(t, d, a11y.RoleTab, tab[0])
		if err := d.SavePNG(filepath.Join(dir, tab[1])); err != nil {
			t.Fatal(err)
		}
	}
}
