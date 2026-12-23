package shell

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
)

func testPresentation(t *testing.T) *pptDocument {
	t.Helper()
	p, err := pptx.Open(context.Background(), "../../core/ooxml/testdata/basic.pptx")
	if err != nil {
		t.Fatal(err)
	}
	return newPPTDocument(p)
}

func TestPPTBackgroundApplyToAllUpdatesThumbnails(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	p := pptx.New()
	p.AddSlide(nil, 1)
	p.Slides[0].Background = dml.Paint{Kind: "solidFill", Color: pptRGB("EA580C")}
	p.Slides[1].Background = dml.Paint{Kind: "solidFill", Color: pptRGB("1E4FD8")}
	v := newPPTDocument(p)
	tab.Payload = v
	d := driverFor(s)
	t.Cleanup(d.Runner().Close)

	first, second := p.Slides[0], p.Slides[1]
	before := v.thumbs[second]
	if before == nil {
		t.Fatal("missing second slide thumbnail")
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.design"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.background"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.design.fill"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.applyToAll"))

	if second.Background != first.Background || !tab.Dirty {
		t.Fatalf("background = %+v, dirty = %t", second.Background, tab.Dirty)
	}
	img, reference := v.thumbs[second], v.thumbs[first]
	if img == nil || reference == nil || img == before || img.At(10, 10) != reference.At(10, 10) {
		t.Fatal("second slide thumbnail did not pick up the background")
	}
	path := filepath.Join(t.TempDir(), "backgrounds.pptx")
	if err := p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if saved := reopened.Slides[1].Background.Color; saved != first.Background.Color {
		t.Fatalf("saved second slide background = %+v", saved)
	}
}

func TestPPTSharedDocumentCommands(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	path := filepath.Join(t.TempDir(), "first.pptx")
	s.pptSave.pick = func(string) (string, error) { return path, nil }
	run := func(action string) {
		t.Helper()
		if err := s.reg.Run(action); err != nil {
			t.Fatal(err)
		}
	}

	run("save")
	if tab.Path != path {
		t.Fatalf("save wrote to %q, want %q", tab.Path, path)
	}
	path = filepath.Join(t.TempDir(), "copy.pptx")
	run("saveas")
	if tab.Path != path {
		t.Fatalf("save as wrote to %q, want %q", tab.Path, path)
	}
	if _, err := pptx.Open(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	run("print")
	if !v.print.open {
		t.Fatal("print did not open the PPT handout dialog")
	}
	v.print.open = false
	original := v.current().Notes
	v.setNotes("PPT command integration")
	run("undo")
	if v.current().Notes != original {
		t.Fatal("undo did not restore the original slide notes")
	}
	run("redo")
	if v.current().Notes != "PPT command integration" {
		t.Fatal("redo did not restore the revised slide notes")
	}
	run("ai")
	if s.ws.Active().Kind != kind.AI || !strings.Contains(s.pdf.ai.output, "PPT command integration") {
		t.Fatal("AI did not open with a snapshot of the edited presentation")
	}
}

func TestThumbReorder(t *testing.T) {
	v := testPresentation(t)
	first := v.p.Slides[0]
	third := v.p.Slides[2]
	if !v.reorder([]int{0}, 3) || v.p.Slides[2] != first || v.p.Slides[1] != third || v.index != 2 {
		t.Fatal("first thumbnail did not move to the last slot")
	}
}

func TestNewSlideUsesLayout(t *testing.T) {
	v := testPresentation(t)
	l := v.p.Layouts[1]
	if !v.addSlide(l) || v.current().Layout != l || len(v.current().Shapes) == 0 {
		t.Fatal("new slide did not inherit its layout")
	}
}

func TestTextEditCaret(t *testing.T) {
	v := testPresentation(t)
	s := v.current().Shapes[0].(*pptx.SpShape)
	v.startText(s.ID, slideview.Point{}, false)
	if !v.writeText("春季") || v.edit.pos.Offset != 18 || s.Text.PlainText() != "Quarterly update春季" {
		t.Fatalf("text edit left caret %+v and text %q", v.edit, s.Text.PlainText())
	}
	v.editTextKey("Left", false)
	v.writeText("新")
	if got := s.Text.PlainText(); got != "Quarterly update春新季" {
		t.Fatal(got)
	}
}

func TestAutofitModes(t *testing.T) {
	v := testPresentation(t)
	for _, mode := range []string{"normAutofit", "spAutoFit"} {
		s := &pptx.SpShape{ID: 20, Xfrm: dml.Xfrm{ExtCX: 880000, ExtCY: 260000},
			Text: &dml.TextBody{Fit: mode, Paras: []dml.Para{{Runs: []dml.Run{{SizeHundredthPt: 1800, Text: "a number of lines wrap in this narrow frame"}}}}}}
		v.current().AddShape(s)
		v.autofit(s)
		if mode == "normAutofit" && (s.Xfrm.ExtCY != 260000 || s.Text.FontScale >= 100000 || s.Text.FontScale <= 0) {
			t.Fatalf("shrink %+v %+v", s.Xfrm, s.Text)
		}
		if mode == "spAutoFit" && s.Xfrm.ExtCY <= 260000 {
			t.Fatalf("grow %+v", s.Xfrm)
		}
	}
}
func TestNotesEdit(t *testing.T) {
	v := testPresentation(t)
	if !v.setNotes("讲解重点") || v.current().Notes != "讲解重点" || !v.view().Undo() || v.current().Notes == "讲解重点" {
		t.Fatal("speaker notes edit or undo was lost")
	}
}

func TestEveryPptCommandWired(t *testing.T) {
	reg := command.New()
	s := &Shell{reg: reg}
	RegisterCommands(reg, s)
	for _, id := range ribbon.Actions(kind.PPT) {
		cmd, ok := reg.Lookup(id)
		if !ok || cmd.Stage == "" && cmd.Run == nil {
			t.Errorf("unwired PPT command %q", id)
		}
	}
}
func TestInsertShapeAndStyle(t *testing.T) {
	v := testPresentation(t)
	if !v.insertShape("rightArrow") || !v.format("fill", "E8590C") {
		t.Fatal("shape or fill failed")
	}
	shape := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if shape.Geom != "rightArrow" || shape.Fill.Color.Value != "E8590C" {
		t.Fatalf("shape %+v", shape)
	}
}
func TestThemeSwitchRepaints(t *testing.T) {
	v := testPresentation(t)
	a := slidepaint.Thumbnail(v.current(), v.p, 80, 45, slidepaint.Opt{})
	if !v.switchTheme("深夜") {
		t.Fatal("theme unchanged")
	}
	b := slidepaint.Thumbnail(v.current(), v.p, 80, 45, slidepaint.Opt{})
	if bytes.Equal(a.Pix, b.Pix) || v.p.Theme.Name != "深夜" {
		t.Fatal("theme did not change paint")
	}
}
func TestContextTabsSwitch(t *testing.T) {
	v := testPresentation(t)
	v.view().Selected = []int{2}
	if !slices.Contains(v.contextTabs(), "ribbon.tab.drawingTools") {
		t.Fatal(v.contextTabs())
	}
	v.startText(2, slideview.Point{}, false)
	if !slices.Contains(v.contextTabs(), "ribbon.tab.textTools") {
		t.Fatal(v.contextTabs())
	}
	v.edit = nil
	v.view().Selected = []int{3}
	if !slices.Equal(v.contextTabs(), []string{"ribbon.tab.pictureTools"}) {
		t.Fatal(v.contextTabs())
	}
	v.goTo(2, false)
	v.view().Selected = []int{2}
	if !slices.Equal(v.contextTabs(), []string{"ribbon.tab.tableTools"}) {
		t.Fatal(v.contextTabs())
	}
}
func TestSlideSizeDialog(t *testing.T) {
	v := testPresentation(t)
	if !v.resizeSlides(9144000, 6858000) || v.p.SlideWEMU != 9144000 || v.p.SlideHEMU != 6858000 {
		t.Fatal("size was not applied")
	}
	if v.resizeSlides(-10, 10) {
		t.Fatal("invalid slide size accepted")
	}
}

func TestSorterReorder(t *testing.T) {
	v := testPresentation(t)
	one, two, three := v.p.Slides[0], v.p.Slides[1], v.p.Slides[2]
	if !v.reorder([]int{0, 1}, 3) || !slices.Equal(v.p.Slides, []*pptx.Slide{three, one, two}) {
		t.Fatal("sorter did not move selected slides together")
	}
}

func TestSlideOpsSaveReopen(t *testing.T) {
	v := testPresentation(t)
	v.current().Notes = "第 1 张"
	v.current().Touch()
	for i := range 3 {
		v.p.DuplicateSlide(i * 2)
	}
	v.p.DeleteSlide(5)
	v.reorder([]int{0, 1}, 5)
	want := []string{}
	for _, s := range v.p.Slides {
		want = append(want, s.Notes)
	}
	path := filepath.Join(t.TempDir(), "slides.pptx")
	if err := v.p.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	out, err := pptx.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Slides) != 5 {
		t.Fatalf("%d slides", len(out.Slides))
	}
	for i, s := range out.Slides {
		if s.Layout == nil || s.Notes != want[i] {
			t.Fatalf("slide %d: %v %q (expected %q)", i, s.Layout, s.Notes, want[i])
		}
	}
}

func TestPrintHandouts(t *testing.T) {
	v := testPresentation(t)
	v.p.DuplicateSlide(1)
	for _, n := range []int{1, 2, 3, 6} {
		frames := pptHandouts(v, n, false)
		if len(frames) != (4+n-1)/n {
			t.Fatalf("%d-up printed %d pages", n, len(frames))
		}
		out, err := buildWordPrintPDF(context.Background(), frames, false)
		if err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) {
			t.Fatalf("%d-up PDF %v", n, err)
		}
	}
	if got := len(pptHandouts(v, 1, true)); got != 4 {
		t.Fatalf("%d notes pages", got)
	}
}

func TestEditSaveKeepsCharts(t *testing.T) {
	ctx := context.Background()
	source := "../../core/ooxml/testdata/ext.pptx"
	p, err := pptx.Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	p.Slides[0].Shapes[0].(*pptx.SpShape).Text.Paras[0].Runs[0].Text = "Edited"
	p.Slides[0].Touch()
	out := filepath.Join(t.TempDir(), "changed.pptx")
	if err := p.Save(ctx, out); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		z, err := zip.OpenReader(name)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		data, err := fs.ReadFile(z, "ppt/charts/chart1.xml")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(read(out), read(source)) {
		t.Fatal("chart changed during text edit")
	}
}

func TestNewPresentationSaveAndClearNotes(t *testing.T) {
	ctx := context.Background()
	p := pptx.New()
	if len(p.Slides) != 1 || len(p.Layouts) != 6 {
		t.Fatal("missing blank deck or layouts")
	}
	s := p.Slides[0]
	s.Notes = "第一次保存"
	s.Touch()
	path := filepath.Join(t.TempDir(), "空白.pptx")
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	s.Notes = ""
	s.Touch()
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	got, err := pptx.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if notes := got.Slides[0].Notes; notes != "" {
		t.Fatalf("cleared notes reappeared: %q", notes)
	}
}

func TestPPTStageTypingAndTab(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900})
	d.Settle()
	d.Click(geom.Pt(460, 285))
	if len(v.view().Selected) != 1 {
		t.Fatalf("shape selection %v", v.view().Selected)
	}
	d.Key(input.KeyEnter, 0)
	if active, _ := d.TextInputActive(); !active {
		t.Fatal("the stage did not request native text input")
	}
	d.Type("春季")
	if !strings.HasSuffix(v.editShape().Text.PlainText(), "春季") {
		t.Fatal(v.editShape().Text.PlainText())
	}
	d.Key(input.KeyTab, 0)
	if v.editShape().Text.Paras[0].Level != 1 {
		t.Fatal("Tab did not indent")
	}
}

func TestPPTUndoAcrossSlideOperations(t *testing.T) {
	v := testPresentation(t)
	first := v.current()
	v.view().Selected = []int{2}
	initial := v.view().Frame(2)
	v.view().Move(slideview.Point{X: 18000})
	v.goTo(1, false)
	v.removeSlides()
	if len(v.p.Slides) != 2 {
		t.Fatal("delete failed")
	}
	if !v.travel(false) || len(v.p.Slides) != 3 || v.index != 1 {
		t.Fatal("slide deletion was not undone")
	}
	if !v.travel(false) || v.current() != first || v.view().Frame(2) != initial {
		t.Fatal("object edit was not undone across slides")
	}
	if !v.travel(true) || v.view().Frame(2).X != initial.X+18000 || !v.travel(true) || len(v.p.Slides) != 2 {
		t.Fatal("could not replay both edits")
	}
}

func TestAnimationOrderSurvivesSave(t *testing.T) {
	v := testPresentation(t)
	slide := v.current()
	slide.Timing.Effects = append(slide.Timing.Effects, pptx.Effect{Shape: 3, Kind: "entr", Preset: "10", DurMs: 300, Trigger: "withPrev"})
	slide.Touch()
	path := filepath.Join(t.TempDir(), "动画.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	p, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	view := newPPTDocument(p)
	if !view.moveAnimation(1, 0) {
		t.Fatal("could not reorder")
	}
	if err := p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	got, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if effects := got.Slides[0].Timing.Effects; len(effects) != 2 || effects[0].Shape != 3 || effects[0].Trigger != "withPrev" {
		t.Fatalf("reopened order %+v", effects)
	}
}

func TestPasteEmbeddedPictureAcrossSlides(t *testing.T) {
	v := testPresentation(t)
	first := v.current()
	v.view().Selected = []int{3}
	objects := v.view().Copy()
	v.goTo(1, false)
	next := v.current()
	if !v.pasteObjects(first, objects) {
		t.Fatal("paste failed")
	}
	image, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	if !ok {
		t.Fatal("paste produced no picture")
	}
	want, _ := v.p.ImageData(first, "rIdImage")
	got, _ := v.p.ImageData(next, image.RelID)
	if !bytes.Equal(want, got) || len(got) == 0 {
		t.Fatal("pasted image lost its embedded bytes")
	}
}
