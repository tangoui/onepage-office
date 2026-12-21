package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/input"
	"onepage-office/internal/ui/widget"

	"onepage-office/internal/core/workspace"
)

// Ctrl+wheel (⌘+wheel on a Mac) zooms the active document like Office and
// WPS. A mouse notch is one zoom step; the small deltas of a trackpad add
// up to one.
const (
	zoomWheelNotch = 20 // a delta at least this big is one notch
	zoomWheelStep  = 40 // trackpad pixels per zoom step
)

func zoomWheelEvent(event input.Event) (float32, bool) {
	sc, ok := event.(input.Scroll)
	if !ok || sc.Mods&(input.ModCtrl|input.ModMeta) == 0 || sc.DY == 0 {
		return 0, false
	}
	return sc.DY, true
}

// applyZoomWheel turns the queued Ctrl+wheel deltas into zoom steps.
func (s *Shell) applyZoomWheel(c *ui.Context) {
	steps := 0
	for _, dy := range s.queuedZoom {
		if dy >= zoomWheelNotch || dy <= -zoomWheelNotch {
			s.zoomWheel = 0
			if dy > 0 {
				steps--
			} else {
				steps++
			}
			continue
		}
		s.zoomWheel += dy
		for s.zoomWheel >= zoomWheelStep {
			s.zoomWheel -= zoomWheelStep
			steps--
		}
		for s.zoomWheel <= -zoomWheelStep {
			s.zoomWheel += zoomWheelStep
			steps++
		}
	}
	s.queuedZoom = s.queuedZoom[:0]
	d := s.ws.Active()
	if steps == 0 || d == nil || d.ID == "home" {
		return
	}
	s.ws.SetZoom(d.ID, d.Zoom+steps*workspace.ZoomStep)
	widget.Changed(c)
}
