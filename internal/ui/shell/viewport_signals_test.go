package shell

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func viewportTestShell(t *testing.T, k kind.Kind) *Shell {
	t.Helper()
	// A notification from an earlier test can expire between viewport snapshots.
	widget.Toast("")
	s := newTestShell(t, k)
	if k == kind.DOC {
		model := docx.New()
		for i := range 40 {
			model.InsertParagraph(i, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{
				Text: strings.Repeat("A word document for viewport regression. ", 12),
			}}})
		}
		s.ws.Active().Payload = newWordDocumentFor(model)
	}
	return s
}

func TestViewportSignals(t *testing.T) {
	for _, k := range []kind.Kind{kind.DOC, kind.XLS} {
		t.Run(k.Label(), func(t *testing.T) {
			s := viewportTestShell(t, k)
			runs := map[string]int{}
			s.frameObserve = func(phase string, _ time.Duration) { runs[phase]++ }
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
			t.Cleanup(d.Runner().Close)
			d.Settle()
			at := geom.Pt(680, 500)
			d.Click(at)
			d.Settle()
			focused := d.A11yFocused()
			if focused == nil {
				t.Fatal("document focus missing")
			}
			zoom := s.ws.Active().Zoom
			var scroll func() float32
			if k == kind.DOC {
				scroll = func() float32 { return s.activeDocument().scrollY }
			} else {
				scroll = func() float32 {
					_, v := s.activeXLS().current()
					return float32(v.ScrollRow)*100 + v.OffsetY
				}
			}
			beforeScroll := scroll()
			clear(runs)
			d.Scroll(at, 115)
			d.Settle()
			if scroll() <= beforeScroll {
				t.Fatalf("scroll did not move: %v -> %v", beforeScroll, scroll())
			}
			assertUnaffectedViewportRegions(t, runs)
			assertViewportMatchesFullBuild(t, d)

			clear(runs)
			d.Inject(input.Scroll{Pos: at, DY: -60, Mods: input.ModCtrl})
			d.Settle()
			if s.ws.Active().Zoom != zoom+10 {
				t.Fatalf("zoom in = %d", s.ws.Active().Zoom)
			}
			assertUnaffectedViewportRegions(t, runs)
			assertViewportMatchesFullBuild(t, d)

			clear(runs)
			d.Inject(input.Scroll{Pos: at, DY: 60, Mods: input.ModCtrl})
			d.Settle()
			if s.ws.Active().Zoom != zoom {
				t.Fatalf("zoom round trip = %d, want %d", s.ws.Active().Zoom, zoom)
			}
			assertUnaffectedViewportRegions(t, runs)
			assertViewportMatchesFullBuild(t, d)
			if current := d.A11yFocused(); current == nil || current.ID != focused.ID {
				t.Fatalf("focus changed: %v -> %v", focused, current)
			}
		})
	}
}

func assertUnaffectedViewportRegions(t *testing.T, runs map[string]int) {
	t.Helper()
	t.Logf("region runs: %v", runs)
	for _, name := range []string{"ribbon", "ribbon_items", "ribbon_button", "status"} {
		if runs[name] != 0 {
			t.Errorf("%s ran %d times", name, runs[name])
		}
	}
}

func assertViewportMatchesFullBuild(t *testing.T, d *ui.Driver) {
	t.Helper()
	pixels := bytes.Clone(d.Image().Pix)
	nodes := d.AccessibilityTree().Nodes()
	focus := d.AccessibilityTree().Focus
	d.Runner().Invalidate()
	d.Settle()
	if !bytes.Equal(pixels, d.Image().Pix) {
		t.Error("retained viewport pixels differ from a full rebuild")
	}
	if !reflect.DeepEqual(nodes, d.AccessibilityTree().Nodes()) || focus != d.AccessibilityTree().Focus {
		t.Errorf("retained viewport accessibility differs from a full rebuild (%d -> %d nodes)", len(nodes), d.AccessibilityTree().Len())
	}
}

func TestViewportPageStatus(t *testing.T) {
	s := viewportTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	t.Cleanup(d.Runner().Close)
	d.Settle()
	at := geom.Pt(680, 500)
	for s.activeDocument().page == 0 {
		before := s.activeDocument().scrollY
		d.Scroll(at, 700)
		d.Settle()
		if s.activeDocument().scrollY == before {
			t.Fatal("could not scroll to second page")
		}
	}
	assertViewportMatchesFullBuild(t, d)
	want := wordPageStatus(s)
	for _, n := range d.AccessibilityTree().Nodes() {
		if strings.Contains(n.Name, want) {
			return
		}
	}
	t.Fatalf("status page text %q missing", want)
}

func wordPageStatus(s *Shell) string {
	left, _ := wordStatus(s.ws.Active(), s.activeDocument())
	return left[0]
}
