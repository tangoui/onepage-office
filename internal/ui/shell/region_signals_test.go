package shell

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func countRegionRuns(s *Shell) map[string]int {
	runs := map[string]int{}
	s.frameObserve = func(name string, _ time.Duration) { runs[name]++ }
	return runs
}

func TestThumbRegion(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	for range 5 {
		s.insertPDFBlank(v)
	}
	runs := countRegionRuns(s)
	d := driverFor(s)
	defer d.Runner().Close()
	first, ok := d.A11yFind(a11y.RoleButton, "第 1 页")
	if !ok {
		t.Fatal("missing first thumbnail")
	}
	second, ok := d.A11yFind(a11y.RoleButton, "第 2 页")
	if !ok {
		t.Fatal("missing second thumbnail")
	}
	start, end := center(first.Bounds), center(second.Bounds)
	end.Y += 12
	local := func() {
		t.Helper()
		assertUnaffectedViewportRegions(t, runs)
		if runs["document"]+runs["tabs"]+runs["menubar"] != 0 {
			t.Fatalf("rebuilt document: %v", runs)
		}
		clear(runs)
	}
	clear(runs)
	d.Move(start)
	d.Settle()
	local()
	d.Scroll(start, 105)
	d.Settle()
	if v.thumbOffset == 0 {
		t.Fatal("thumbnail scroll ignored")
	}
	local()
	assertViewportMatchesFullBuild(t, d)
	d.Scroll(start, -105)
	d.Settle()
	clear(runs)
	d.Inject(input.Pointer{Kind: input.Press, Pos: start})
	d.Frame()
	d.Inject(input.Pointer{Kind: input.Move, Pos: end})
	d.Frame()
	if !v.thumbDragging || v.thumbDrop != 2 {
		t.Fatalf("drag=%v drop=%d", v.thumbDragging, v.thumbDrop)
	}
	local()
	rev := v.Revision
	d.Inject(input.Pointer{Kind: input.Release, Pos: end})
	d.Settle()
	if v.thumbDragging || v.Revision == rev {
		t.Fatal("drop did not commit")
	}
	assertViewportMatchesFullBuild(t, d)
}

func TestRibbonRegion(t *testing.T) {
	for _, k := range []kind.Kind{kind.DOC, kind.XLS, kind.PDF} {
		t.Run(k.Label(), func(t *testing.T) {
			var s *Shell
			if k == kind.PDF {
				s = openPDFParityFixture(t)
			} else {
				s = viewportTestShell(t, k)
			}
			runs := countRegionRuns(s)
			d := driverFor(s)
			defer d.Runner().Close()
			tab := s.ws.Active()
			next := s.wordTabs(tab)[1].Name
			clear(runs)
			click(t, d, a11y.RoleTab, i18n.T(next))
			if tab.RibbonTab != next || runs["ribbon"] == 0 || runs["document"]+runs["status"] != 0 {
				t.Fatalf("tab %s runs %v", tab.RibbonTab, runs)
			}
			assertViewportMatchesFullBuild(t, d)
		})
	}
}
