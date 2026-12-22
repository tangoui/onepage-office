package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"onepage-office/internal/core/kind"
)

func TestTypingRegion(t *testing.T) {
	s := viewportTestShell(t, kind.DOC)
	runs := countRegionRuns(s)
	d := driverFor(s)
	defer d.Runner().Close()
	d.Click(geom.Pt(480, 300))
	d.Type("首")
	d.Settle()
	v := s.activeDocument()
	before := v.editor.StatusWords()
	if !s.ws.Active().Dirty {
		t.Fatal("first input did not mark document dirty")
	}
	assertViewportMatchesFullBuild(t, d)
	clear(runs)
	d.Type("字")
	d.Settle()
	if v.editor.StatusWords() != before+1 {
		t.Fatal("word count did not advance")
	}
	assertUnaffectedViewportRegions(t, runs)
	assertViewportMatchesFullBuild(t, d)
}
