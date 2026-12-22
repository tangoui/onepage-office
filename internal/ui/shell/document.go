package shell

import (
	"image/color"
	"math"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawDocument(c *ui.Context, d *workspace.Doc) {
	if v, ok := d.Payload.(*diagramDocument); ok {
		s.drawDiagram(c, d, v)
		return
	}
	if d.Kind == kind.DOC {
		if d.Payload == nil && d.Path == "" {
			d.Payload = newWordDocument()
			widget.Changed(c)
		}
		if view := s.activeDocument(); view != nil {
			s.drawWordDocument(c, d, view)
			return
		}
	}
	if view := s.activePDF(); view != nil {
		s.drawPDF(c, d, view)
		return
	}
	p := s.palette()
	if d.Kind == kind.XLS {
		s.drawSheet(c, d)
		return
	}
	if d.Kind == kind.PPT {
		s.drawSlide(c, d)
		return
	}
	left, right, paper := s.paperGeometry(c.Size().W, d.Kind)
	w := min(c.Size().W-left-right-40, paper*float32(d.Zoom)/100)
	ui.Row(c, func() {
		if left > 0 {
			ui.Row(c, func() {
				if d.Kind == kind.PDF {
					for _, title := range []string{i18n.T("word.document.thumbnails"), i18n.T("ribbon.toolbar.tableOfContents"), i18n.T("ribbon.toolbar.comment")} {
						label(c, title, 12.5, p.Ink3)
					}
				} else {
					label(c, i18n.T("word.navigation"), 11.5, p.Ink3)
				}
			}, layout.W(left), layout.H(36), layout.Gap(18), layout.Pad(12), layout.Shrink(0)).
				Bg(p.Panel)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
		}
		ui.Column(c, func() {
			if d.Kind == kind.DOC && s.flags["ruler"] {
				s.drawRuler(c, w)
			}
			ui.Scroll(c, func() {
				ui.Column(c, func() { s.documentPlaceholder(c, d.Kind) },
					layout.Size(w, w*1.4142), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Shrink(0)).
					Bg(p.Paper).Shadow(paperShadow())
			}, layout.Grow(1), layout.AlignItems(layout.AlignCenter), layout.Padding(geom.Insets{Top: 24, Left: 20, Right: 20, Bottom: 40}))
		}, layout.Grow(1), layout.MinW(0)).Bg(p.Desk)
		if right > 0 {
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Column(c, func() {
				title := i18n.T("word.document.properties")
				if d.Kind == kind.DOC {
					title = i18n.T("ribbon.toolbar.comment")
				}
				label(c, title, 11.5, p.Ink3).Layout(layout.Margin(geom.Insets{Top: 10, Left: 12}))
			}, layout.W(right), layout.Shrink(0)).Bg(p.Panel)
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
}

func (s *Shell) paperGeometry(width float32, k kind.Kind) (left, right, paper float32) {
	left, right, paper = 220, 260, 600
	if width <= 1100 {
		left, right = 200, 0
	}
	if k == kind.DOC {
		paper = 640
		left = 200
		if width > 1100 {
			right = 250
		}
		if !s.flags["docSide"] {
			left = 0
		}
		if !s.flags["docCmt"] {
			right = 0
		}
	} else {
		if !s.flags["pdfSide"] {
			left = 0
		}
		if !s.flags["pdfRight"] {
			right = 0
		}
	}
	return
}

func (s *Shell) fitWidth(d *workspace.Doc) int {
	width := s.lastWidth
	if width == 0 {
		width = 1400
	}
	left, right, paper := s.paperGeometry(width, d.Kind)
	return int(math.Floor(float64((width-left-right-48)/paper*10))) * 10
}

func (s *Shell) drawRuler(c *ui.Context, w float32) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Div(c, layout.Size(w, 18)).Paint(func(l *paint.List, r geom.Rect) {
			for i := range 43 {
				x := r.X + float32(i)*r.W/42
				h := float32(5)
				if i%2 == 0 {
					h = 10
				}
				l.Line(geom.Pt(x, r.Y+r.H-h), geom.Pt(x, r.Y+r.H), 1, p.Ink4)
			}
		})
	}, layout.H(18), layout.Center(), layout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) documentPlaceholder(c *ui.Context, k kind.Kind) {
	label(c, i18n.T("shell.document.unavailable", "type", k.DisplayLabel()), 14, s.palette().Ink3)
}

func paperShadow() []paint.Shadow {
	return []paint.Shadow{{Y: 1, Blur: 3, Color: color.NRGBA{A: 31}}, {Y: 6, Blur: 18, Spread: -6, Color: color.NRGBA{A: 46}}}
}
