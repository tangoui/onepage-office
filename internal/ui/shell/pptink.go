package shell

import (
	"math"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pptShowInk struct {
	tool      string
	pages     map[*pptx.Slide][]pptx.InkStroke
	dragSlide *pptx.Slide
}

type pptInkReview struct {
	pages     map[*pptx.Slide][]pptx.InkStroke
	openState *ui.Signal[bool]
}

func (d *pptInkReview) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (s *Shell) drawPPTInkTools(c *ui.Context, show *pptShowState) {
	for _, tool := range []struct{ id, title, icon string }{
		{"", i18n.T("m6d.inkPointer"), "select"},
		{"pen", i18n.T("m6d.inkPen"), "pen"},
		{"highlighter", i18n.T("m6d.inkHighlighter"), "mark"},
		{"eraser", i18n.T("m6d.inkEraser"), "erase"},
	} {
		box := ui.Row(c, func() { s.symbol(c, tool.icon, 15, showWhite) },
			layout.Size(32, 32), layout.Center(), layout.Middle()).Radius(5).Bg(showButton)
		if show.ink.tool == tool.id {
			box.Border(1, showWhite)
		}
		hit := buttonHit(c, box, tool.title, false, showDark)
		if hit.Hovered() {
			widget.TipAt(c, box.Rect(), tool.title, "", "")
		}
		if hit.Clicked {
			show.ink.tool, show.ink.dragSlide = tool.id, nil
			widget.Changed(c)
		}
	}
}

func (s *Shell) handlePPTInk(c *ui.Context, v *pptDocument, show *pptShowState, box geom.Rect, presenter bool) {
	ink, state := &show.ink, show.state
	if ink.tool == "" || state.Ended || state.Blank != "" || state.Index >= len(state.Slides) ||
		box.W == 0 || box.H == 0 || show.media.tab == nil {
		return
	}
	if !presenter {
		width := min(box.W*.96, 1100)
		box = geom.R(box.X+(box.W-width)/2, box.Y, width, box.H)
	}
	area, _ := fitShow(box, v.p)
	if area.W <= 0 || area.H <= 0 {
		return
	}
	slide := state.Slides[state.Index]
	for _, e := range c.PointerEvents() {
		point := pptx.InkPoint{
			X: max(0, min(1, float64((e.Pos.X-area.X)/area.W))),
			Y: max(0, min(1, float64((e.Pos.Y-area.Y)/area.H))),
		}
		switch e.Kind {
		case input.Press:
			if e.Button != input.ButtonLeft || !area.Contains(e.Pos) {
				continue
			}
			ink.dragSlide = slide
			if ink.tool == "eraser" {
				ink.erase(slide, point)
			} else {
				stroke := pptx.InkStroke{Tool: ink.tool, Color: "E43838", Width: .004, Points: []pptx.InkPoint{point}}
				if ink.tool == "highlighter" {
					stroke.Color, stroke.Width = "FFDA2C", .018
				}
				ink.set(slide, append(slices.Clone(ink.get(slide)), stroke))
			}
			widget.Changed(c)
		case input.Move:
			if ink.dragSlide != slide {
				continue
			}
			if ink.tool == "eraser" {
				ink.erase(slide, point)
			} else if strokes := ink.get(slide); len(strokes) > 0 {
				current := &strokes[len(strokes)-1]
				last := current.Points[len(current.Points)-1]
				if len(current.Points) < 20000 && math.Hypot(point.X-last.X, point.Y-last.Y) >= .001 {
					current.Points = append(current.Points, point)
				}
			}
			widget.Changed(c)
		case input.Release:
			ink.dragSlide = nil
		}
	}
}

func (i *pptShowInk) get(slide *pptx.Slide) []pptx.InkStroke {
	if next, edited := i.pages[slide]; edited {
		return next
	}
	return slide.Ink()
}

func (i *pptShowInk) set(slide *pptx.Slide, strokes []pptx.InkStroke) {
	if i.pages == nil {
		i.pages = make(map[*pptx.Slide][]pptx.InkStroke)
	}
	i.pages[slide] = strokes
}

func (i *pptShowInk) erase(slide *pptx.Slide, point pptx.InkPoint) {
	before := i.get(slide)
	var remaining []pptx.InkStroke
	for _, stroke := range before {
		if !inkStrokeHit(stroke, point) {
			remaining = append(remaining, stroke)
		}
	}
	if len(remaining) != len(before) {
		i.set(slide, remaining)
	}
}

func inkStrokeHit(stroke pptx.InkStroke, point pptx.InkPoint) bool {
	for n, p := range stroke.Points {
		prev := stroke.Points[max(0, n-1)]
		dx, dy := p.X-prev.X, p.Y-prev.Y
		length := dx*dx + dy*dy
		t := 0.0
		if length > 0 {
			t = min(1, max(0, ((point.X-prev.X)*dx+(point.Y-prev.Y)*dy)/length))
		}
		if math.Hypot(point.X-prev.X-dx*t, point.Y-prev.Y-dy*t) <= .012+stroke.Width/2 {
			return true
		}
	}
	return false
}

func (s *Shell) reviewPPTInk(v *pptDocument, show *pptShowState) {
	if len(show.ink.pages) == 0 {
		return
	}
	v.ink = pptInkReview{pages: show.ink.pages, openState: ui.NewSignal[bool](true)}
	if s.pdf.post != nil {
		s.pdf.post(func() {})
	}
}

func (s *Shell) drawPPTInkReview(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.ink
	if !d.openSignal().Get(c) {
		return
	}
	modalControl := widget.Modal(c, d.openSignal(), i18n.T("m6d.keepInk"))
	modal := modalControl.Width(400).Centered().MaskClosable(false).
		OkText(i18n.T("m6d.keepInkButton")).CancelText(i18n.T("m6d.discardInk")).Body(func() {
		label(c, i18n.T("m6d.keepInkPrompt"), 13, s.palette().Ink2)
	})
	if modal.Ok() {
		for slide, ink := range d.pages {
			if !slices.Contains(v.p.Slides, slide) {
				continue
			}
			if err := slide.SetInk(ink); err != nil {
				widget.Toast(i18n.T("m6d.inkSaveError"))
			} else {
				tab.Dirty = true
				delete(v.thumbs, slide)
				v.versions[slide]++
			}
		}
		d.openSignal().Set(false)
		widget.Changed(c)
	}
	if !d.openSignal().Peek() {
		d.pages = nil
	}
}
