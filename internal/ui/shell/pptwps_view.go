package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slideview"
)

func (s *Shell) registerPPTWPSView(add func(command.Command)) {
	for _, item := range []struct{ id, title, flag string }{
		{"task-pane", "slides.parity.taskPane", "taskPane"},
		{"ruler", "ribbon.toolbar.ruler", "ruler"},
		{"guides", "slides.parity.referenceGuides", "referenceGuides"},
	} {
		add(command.Command{ID: "p:wps:" + item.id, Label: i18n.T(item.title),
			Enabled: func() bool { return s.activePPT() != nil },
			Checked: func() bool { v := s.activePPT(); return v != nil && v.viewMode == 0 && v.flags[item.flag] },
			Run: func(string) {
				v := s.activePPT()
				v.viewMode = 0
				v.flags[item.flag] = !v.flags[item.flag]
				if item.flag == "taskPane" && v.flags[item.flag] {
					v.anim.pane = false
				}
			}})
	}
}

func (s *Shell) drawPPTRulers(l *paint.List, area geom.Rect, scale float32) {
	p := s.palette()
	l.Fill(geom.R(area.X, area.Y-17, area.W, 15), geom.Rad(0), p.Panel)
	l.Fill(geom.R(area.X-17, area.Y, 15, area.H), geom.Rad(0), p.Panel)
	// A major tick represents an inch at slide scale.
	step := 72 * scale
	if step < 6 {
		return
	}
	tick := step / 8
	increment := 1
	if tick < 3 {
		increment = 4
	}
	for i := 0; float32(i)*tick <= max(area.W, area.H); i += increment {
		pos := float32(i) * tick
		length := float32(4)
		if i%8 == 0 {
			length = 12
		} else if i%4 == 0 {
			length = 8
		}
		if pos <= area.W {
			x := area.X + pos
			l.Line(geom.Pt(x, area.Y-3-length), geom.Pt(x, area.Y-3), 1, p.Ink3)
		}
		if pos <= area.H {
			y := area.Y + pos
			l.Line(geom.Pt(area.X-3-length, y), geom.Pt(area.X-3, y), 1, p.Ink3)
		}
	}
}

func (s *Shell) drawPPTReferenceGuides(l *paint.List, area geom.Rect) {
	p := s.palette()
	x, y := area.X+area.W/2, area.Y+area.H/2
	for offset := float32(0); offset < max(area.W, area.H); offset += 9 {
		if offset < area.H {
			l.Line(geom.Pt(x, area.Y+offset), geom.Pt(x, min(area.Bottom(), area.Y+offset+5)), 1, p.Ink3)
		}
		if offset < area.W {
			l.Line(geom.Pt(area.X+offset, y), geom.Pt(min(area.Right(), area.X+offset+5), y), 1, p.Ink3)
		}
	}
}

func (s *Shell) drawPPTTaskPane(c *ui.Context, v *pptDocument) {
	formSignal(&v.selectionRevision).Get(c)
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			label(c, i18n.T("slides.parity.taskPane"), 14, p.Ink).Layout(layout.Grow(1))
			if ui.Button(c, i18n.T("shell.commands.close")).Small().Clicked() {
				v.flags["taskPane"] = false
			}
		}, layout.Middle(), layout.Gap(6))
		ui.Scroll(c, func() {
			for _, shape := range v.view().Shapes() {
				id := slideview.ShapeID(shape)
				ui.Key(c, id, func() {
					button := ui.Button(c, pptShapeName(shape))
					if len(v.view().Selected) == 1 && v.view().Selected[0] == id {
						button.Primary()
					}
					if button.Clicked() {
						v.edit = nil
						v.view().Selected = []int{id}
						formSignal(&v.stageRevision).Notify()
						formSignal(&v.selectionRevision).Notify()
					}
				})
			}
		}, layout.Grow(1), layout.MinH(0))
	}, layout.W(260), layout.Shrink(0), layout.Pad(10), layout.Gap(8)).Bg(p.Panel)
}
