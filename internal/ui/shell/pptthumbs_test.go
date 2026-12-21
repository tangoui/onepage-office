package shell

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTThumbnailWorkerPublishesOnNextDraw(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := newPPTDocument(pptx.New())
	s.pdf.post = func(fn func()) { fn() }
	v.thumbResults = make(chan pptThumbResult, pptThumbBatchSize)
	s.queuePPTThumbnails(v)
	select {
	case result := <-v.thumbResults:
		v.thumbResults <- result
	case <-time.After(5 * time.Second):
		t.Fatal("thumbnail worker did not finish")
	}
	if v.thumbs[v.current()] != nil {
		t.Fatal("thumbnail worker wrote the display cache")
	}
	s.queuePPTThumbnails(v)
	if v.thumbs[v.current()] == nil {
		t.Fatal("next draw did not receive the completed thumbnail")
	}
}

func TestPPTThumbnailContextMenu(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		wantNotes     []string
		wantHidden    []int
		wantLayout    []int
	}{
		{name: "delete", command: "slides.thumbs.deleteSlide", wantNotes: []string{"1", "2", "3", "5", "6"}},
		{name: "new", command: "ribbon.toolbar.newSlide", wantNotes: []string{"1", "2", "3", "4", "", "5", "6"}},
		{name: "duplicate", command: "slides.thumbs.duplicateSlide", wantNotes: []string{"1", "2", "3", "4", "4", "5", "6"}},
		{name: "hide", command: "ribbon.toolbar.hideSlide", wantHidden: []int{4}},
		{name: "layout", command: "ribbon.toolbar.layout", wantLayout: []int{4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, v := pptThumbnailDriver(t)
			pos := pptThumbnailPoint(t, d, 4)
			d.Click(pos)
			if tc.name == "new" || tc.name == "duplicate" {
				// These menu rows are near the top, so anchor near the bottom of slide 4.
				pos.Y += 35
			}
			d.RightClick(pos)
			if v.current().Notes != "4" {
				t.Fatalf("right-click selected slide %s, want 4", v.current().Notes)
			}
			if tc.name == "layout" {
				d.Move(pptMenuPoint(t, d, i18n.T(tc.command)))
				d.Settle()
				d.Click(pptMenuPoint(t, d, v.p.Layouts[1].Name))
			} else {
				d.Click(pptMenuPoint(t, d, i18n.T(tc.command)))
			}
			if tc.wantNotes != nil {
				assertPPTNotes(t, v, tc.wantNotes)
			}
			var hidden, changedLayout []int
			for i, slide := range v.p.Slides {
				if slide.Hidden {
					hidden = append(hidden, i+1)
				}
				if slide.Layout == v.p.Layouts[1] && tc.name == "layout" {
					changedLayout = append(changedLayout, i+1)
				}
			}
			if !slices.Equal(hidden, tc.wantHidden) || !slices.Equal(changedLayout, tc.wantLayout) {
				t.Fatalf("hidden slides %v, layout changes %v, want %v and %v", hidden, changedLayout, tc.wantHidden, tc.wantLayout)
			}
			if tc.name == "hide" {
				d.RightClick(pos)
				d.Click(pptMenuPoint(t, d, i18n.T("slides.thumbs.unhideSlide")))
				if v.p.Slides[3].Hidden {
					t.Fatal("slide 4 is still hidden")
				}
			}
		})
	}
}

func TestPPTSorterContextMenuDelete(t *testing.T) {
	d, v := pptThumbnailDriver(t, func(v *pptDocument) { v.viewMode = 1 })
	n, ok := d.A11yFind(a11y.RoleButton, fmt.Sprintf(i18n.T("slides.show.slide2"), 2))
	if !ok {
		t.Fatal("slide 2 missing from sorter")
	}
	d.RightClick(geom.Pt(n.Bounds.X+10, n.Bounds.Y+n.Bounds.H-20))
	d.Click(pptMenuPoint(t, d, i18n.T("slides.thumbs.deleteSlide")))
	assertPPTNotes(t, v, []string{"1", "3", "4", "5", "6"})
}

func TestPPTThumbnailContextMenuDeleteSelection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target int
		want   []string
	}{
		{"inside selection", 2, []string{"1", "3", "5", "6"}},
		{"outside selection", 3, []string{"1", "2", "4", "5", "6"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, v := pptThumbnailDriver(t)
			selectPPTThumbnails(t, d)
			d.RightClick(pptThumbnailPoint(t, d, tc.target))
			d.Click(pptMenuPoint(t, d, i18n.T("slides.thumbs.deleteSlide")))
			assertPPTNotes(t, v, tc.want)
		})
	}
}

func TestPPTThumbnailKeyboardDelete(t *testing.T) {
	t.Run("Delete", func(t *testing.T) {
		d, v := pptThumbnailDriver(t)
		d.Click(pptThumbnailPoint(t, d, 4))
		d.Key(input.KeyDelete, 0)
		assertPPTNotes(t, v, []string{"1", "2", "3", "5", "6"})
	})
	t.Run("Backspace after dragging a selection", func(t *testing.T) {
		d, v := pptThumbnailDriver(t)
		selectPPTThumbnails(t, d)
		end := pptThumbnailPoint(t, d, 6)
		end.Y -= 12
		d.Drag(pptThumbnailPoint(t, d, 2), end)
		assertPPTNotes(t, v, []string{"1", "3", "5", "2", "4", "6"})
		d.Key(input.KeyBackspace, 0)
		assertPPTNotes(t, v, []string{"1", "3", "5", "6"})
	})
}

func pptThumbnailDriver(t *testing.T, setup ...func(*pptDocument)) (*ui.Driver, *pptDocument) {
	t.Helper()
	s := newTestShell(t, kind.PPT)
	p := pptx.New()
	for i := 1; i < 6; i++ {
		p.AddSlide(p.Layouts[0], i)
	}
	for i, slide := range p.Slides {
		slide.Notes = fmt.Sprint(i + 1)
	}
	v := newPPTDocument(p)
	for _, init := range setup {
		init(v)
	}
	s.ws.Active().Payload = v
	return driverFor(s), v
}

func pptThumbnailPoint(t *testing.T, d *ui.Driver, page int) geom.Point {
	t.Helper()
	name := fmt.Sprintf(i18n.T("slides.thumbs.slide"), page)
	n, ok := d.A11yFind(a11y.RoleButton, name)
	if !ok {
		t.Fatalf("thumbnail %q not found", name)
	}
	// Open the menu over the thumbnail strip to catch clicks that reach the rows underneath.
	return geom.Pt(n.Bounds.X+28, n.Bounds.Y+n.Bounds.H/2)
}

func pptMenuPoint(t *testing.T, d *ui.Driver, name string) geom.Point {
	t.Helper()
	n, ok := d.A11yFind(a11y.RoleMenuItem, name)
	if !ok {
		t.Fatalf("menu item %q not found", name)
	}
	return center(n.Bounds)
}

func selectPPTThumbnails(t *testing.T, d *ui.Driver) {
	t.Helper()
	d.Click(pptThumbnailPoint(t, d, 2))
	pos := pptThumbnailPoint(t, d, 4)
	d.Inject(input.Pointer{Kind: input.Press, Pos: pos, Mods: input.ModShift})
	d.Inject(input.Pointer{Kind: input.Release, Pos: pos, Mods: input.ModShift})
	d.Settle()
}

func assertPPTNotes(t *testing.T, v *pptDocument, want []string) {
	t.Helper()
	var notes []string
	for _, slide := range v.p.Slides {
		notes = append(notes, slide.Notes)
	}
	if !slices.Equal(notes, want) {
		t.Fatalf("slide order %q, want %q", notes, want)
	}
}
