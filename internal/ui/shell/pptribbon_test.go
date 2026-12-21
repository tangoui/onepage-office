package shell

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slideview"
)

func TestPPTRibbonToolsAndViews(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	tab := s.ws.Active()
	tab.Payload = v
	d := driverFor(s)

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.tools"))
	click(t, d, a11y.RoleButton, i18n.T("macro.manager"))
	if !s.macros.open || s.macros.owner != tab {
		t.Fatal("Tools did not open the presentation's macro manager")
	}
	s.macros.open = false
	s.changed()
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.zoom"))
	click(t, d, a11y.RoleMenuItem, "50%")
	if tab.Zoom != 50 {
		t.Fatalf("zoom menu set %d%%", tab.Zoom)
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.fitWindow"))
	if tab.Zoom != 100 {
		t.Fatalf("fit to window left zoom at %d", tab.Zoom)
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.commands.notesPage"))
	if v.viewMode != 3 {
		t.Fatal("Notes Page did not open")
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.design"))
	click(t, d, a11y.RoleButton, i18n.T("m6d.slideMaster"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.design.currentTemplate"))
	if v.viewMode != pptMasterMode {
		t.Fatal("Design did not open Slide Master")
	}
}

func TestPPTRibbonHomeActions(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	before := len(v.p.Slides)
	click(t, d, a11y.RoleButton, i18n.T("slides.thumbs.duplicateSlide"))
	if len(v.p.Slides) != before+1 || v.index != 1 {
		t.Fatal("Duplicate Slide did not select the inserted copy")
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.selectAll"))
	if len(v.view().Selected) == 0 || len(v.view().Selected) != len(v.view().Shapes()) {
		t.Fatalf("selected %v of %d objects", v.view().Selected, len(v.view().Shapes()))
	}
}

func TestPPTRibbonTextFormatting(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.insertText("Format me", false)
	v.format("b", "")
	shape := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	d := driverFor(s)

	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.clearFormatting"))
	if shape.Text.Paras[0].Runs[0].Bold {
		t.Fatal("Clear Formatting kept bold")
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.textDirection"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.menus.vertical"))
	if shape.Text.Vertical != "vert" {
		t.Fatalf("text direction = %q", shape.Text.Vertical)
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.textAlignment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.menus.alignBottom"))
	if shape.Text.Anchor != "b" {
		t.Fatalf("text alignment = %q", shape.Text.Anchor)
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.shapeFill"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.blue"))
	if shape.Fill.Color.Value != "1E4FD8" {
		t.Fatalf("shape fill = %q", shape.Fill.Color.Value)
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.shapeOutline"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.commands.red"))
	if shape.Line.Color.Value != "E5484D" {
		t.Fatalf("shape outline = %q", shape.Line.Color.Value)
	}
}

func TestPPTRibbonFindAcrossSlides(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.goTo(1, false)
	v.insertText("Cross-slide match", false)
	id := v.view().Selected[0]
	v.goTo(0, false)

	if err := s.reg.Run("p:find"); err != nil {
		t.Fatal(err)
	}
	v.search.querySignal().Set("CROSS-slide")
	if !v.findSlideText() || v.index != 1 || !slices.Equal(v.view().Selected, []int{id}) {
		t.Fatalf("search selected slide %d, objects %v", v.index, v.view().Selected)
	}
}

func TestPPTRibbonInsertAndBrowseComments(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.date"))
	text := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape).Text.Paras[0].Runs[0].Text
	if _, err := time.Parse(i18n.T("slides.commands.january22006"), text); err != nil {
		t.Fatalf("Insert Date wrote %q: %v", text, err)
	}
	v.goTo(1, false)
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.newComment2"))
	if !v.review.comments || v.review.listComments {
		t.Fatal("Insert did not start a new comment")
	}
	v.review.commentTextSignal().Set("A ribbon comment")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))

	v.goTo(0, false)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.commentsList"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.next"))
	comments, err := v.current().Comments()
	if err != nil || v.index != 1 || len(comments) == 0 || comments[len(comments)-1].Text != "A ribbon comment" {
		t.Fatalf("comments navigation: slide = %d, comments = %v, err = %v", v.index, comments, err)
	}
}

func TestPPTRibbonAdvanceAndAnimationTiming(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.insertText("Animate", false)
	v.current().Timing = &pptx.Timing{Effects: []pptx.Effect{{Shape: v.view().Selected[0], Kind: "entr", Preset: "1", DurMs: 500}}}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.transitions"))
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.autoAdvance"))
	click(t, d, a11y.RoleMenuItem, "5.0 秒")
	if got, ok := v.current().AdvanceTime(); !ok || got != 5*time.Second {
		t.Fatalf("auto advance = %v, enabled = %v", got, ok)
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.autoAdvance"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.ribbon.manualAdvance"))
	if _, ok := v.current().AdvanceTime(); ok {
		t.Fatal("disabling automatic advance kept its deadline")
	}
	if !v.travel(false) {
		t.Fatal("undo did not restore automatic advance")
	}
	v.current().Transition.Kind = "fade"
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.duration"))
	click(t, d, a11y.RoleMenuItem, fmt.Sprintf(i18n.T("slides.anim.s"), 1.2))
	if got := v.current().Transition.DurMs; got != 1200 {
		t.Fatalf("transition duration = %d ms", got)
	}

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	click(t, d, a11y.RoleButton, i18n.T("slides.anim.home"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.anim.withPrevious"))
	if trigger := v.animation()[0].Trigger; trigger != "withPrev" {
		t.Fatalf("animation trigger = %q", trigger)
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.duration"))
	click(t, d, a11y.RoleMenuItem, fmt.Sprintf(i18n.T("slides.anim.s"), .8))
	click(t, d, a11y.RoleButton, i18n.T("slides.ribbon.animationDelay"))
	click(t, d, a11y.RoleMenuItem, "1.0 秒")
	if effect := v.animation()[0]; effect.DurMs != 800 || effect.DelayMs != 1000 {
		t.Fatalf("animation timing = %+v", effect)
	}
	path := filepath.Join(t.TempDir(), "timings.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	slide := reopened.Slides[v.index]
	if advance, ok := slide.AdvanceTime(); !ok || advance != 5*time.Second || slide.Transition.DurMs != 1200 ||
		slide.Timing == nil || len(slide.Timing.Effects) == 0 || slide.Timing.Effects[0].DelayMs != 1000 {
		t.Fatalf("timing did not persist: transition=%+v timing=%+v", slide.Transition, slide.Timing)
	}
	if !v.travel(false) || v.animation()[0].DelayMs != 0 {
		t.Fatal("undo did not restore animation timing")
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.anim.addEffect2"))
	last := slideview.Effects()[len(slideview.Effects())-1]
	click(t, d, a11y.RoleMenuItem, last.Label)
	if !slices.ContainsFunc(v.animation(), func(e pptx.Effect) bool { return e.Kind == last.Kind && e.Preset == last.Preset }) {
		t.Fatal("Add Effect did not apply the chosen effect")
	}
}

func TestPPTRibbonCommandsAreImplemented(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	s.ws.Active().Payload = testPresentation(t)
	var check func([]ribbon.Item)
	check = func(items []ribbon.Item) {
		for _, item := range items {
			if item.Action != "" && item.Action != "brush" {
				cmd, ok := s.reg.Lookup(item.Action)
				if !ok || cmd.Run == nil || cmd.Stage != "" {
					t.Errorf("%s (%s) has no runnable command", item.Label, item.Action)
				}
			}
			check(item.Children)
		}
	}
	for _, tab := range ribbon.For(kind.PPT) {
		check(tab.Items)
	}
}
