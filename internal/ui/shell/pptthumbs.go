package shell

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

type pptThumbDrag struct {
	startX         float32
	at, boundary   int
	start          float32
	active, moving bool
}

const pptThumbBatchSize = 12

type pptThumbResult struct {
	slide      *pptx.Slide
	generation int
	image      *image.RGBA
}

func (s *Shell) drawPPTThumbnails(c *ui.Context, tab *workspace.Doc, v *pptDocument, width float32) {
	formSignal(&v.thumbRevision).Get(c)
	p := s.palette()
	rects := make([]geom.Rect, 0, len(v.p.Slides))
	pressed := -1
	w, h := slidepaint.SlideSize(v.p)
	if w <= 0 || h <= 0 {
		return
	}
	const thumbW = 150
	thumbH := float32(thumbW) * h / w
	stride := float64(thumbH + 10)
	first, end := v.thumbFirst, v.thumbEnd
	if end == 0 {
		// Before layout the window height bounds the thumbnail viewport.
		first, end = pptThumbWindow(0, float64(c.Size().H), stride, len(v.p.Slides))
	}
	slideLabel := i18n.T("slides.thumbs.slide")
	sections := v.p.Sections()
	if len(sections) == 0 {
		v.home.sectionsCollapsed = false
	}
	scroll := ui.Scroll(c, func() {
		section := 0
		for i, slide := range v.p.Slides {
			if section < len(sections) && sections[section].First == i {
				label(c, sections[section].Name, 12, p.Ink2)
				section++
			}
			if v.home.sectionsCollapsed {
				rects = append(rects, geom.Rect{})
				continue
			}
			ui.Key(c, fmt.Sprintf("%p", slide), func() {
				ink := p.Ink3
				selected := slices.Contains(v.selected, i)
				if selected {
					ink = p.PPT
				}
				name := fmt.Sprintf(slideLabel, i+1)
				row := ui.Row(c, func() {
					if i < first || i >= end {
						ui.Div(c, layout.Size(16+6+thumbW, thumbH), layout.Shrink(0))
						return
					}
					ui.Column(c, func() {
						label(c, fmt.Sprint(i+1), 11.5, ink)
						if slide.Timing != nil || slide.Transition != nil {
							label(c, "★", 9, p.Ink4)
						}
					}, layout.W(16), layout.Shrink(0), layout.AlignItems(layout.AlignEnd))
					box := ui.Div(c, layout.Size(thumbW, thumbH), layout.Shrink(0)).
						Bg(p.Paper).Radius(3).Shadow(paperShadow())
					box.Paint(func(l *paint.List, r geom.Rect) {
						formSignal(&v.thumbRevision).Get(c)
						if img := v.thumbs[slide]; img != nil {
							if slide.Hidden {
								l.Opacity(.45)
								defer l.Pop()
							}
							if s.pptCPU && !slide.Hidden {
								v.thumbRasters.draw(l, img, r, c.PixelScale(), p.Paper)
							} else {
								l.DrawImage(img, r, geom.Rad(2))
							}
						}
					})
					if selected {
						box.PaintOver(func(l *paint.List, r geom.Rect) { l.Stroke(r, geom.Rad(3), 2, p.PPT) })
					}
				}, layout.Gap(6), layout.H(thumbH), layout.Shrink(0)).
					Semantics(a11y.RoleButton, name)
				hit := row.Focusable(input.CursorPointer)
				if hit.PressedNow {
					pressed = i
				}
				if hit.FocusVisible() {
					row.Border(2, popupFocusColor(c))
				}
				if selected {
					row.A11yState(a11y.Selected)
				}
				if v.thumbDrag.moving && (v.thumbDrag.boundary == i || i == len(v.p.Slides)-1 && v.thumbDrag.boundary == i+1) {
					row.PaintOver(func(l *paint.List, r geom.Rect) {
						y := r.Y - 5
						if v.thumbDrag.boundary > i {
							y = r.Y + r.H + 4
						}
						l.Fill(geom.R(r.X+22, y, thumbW, 2), geom.Rad(1), p.PPT)
					})
				}
				rects = append(rects, row.Rect())
				if hit.Clicked && !hit.PressedNow && !v.thumbDrag.active {
					v.goTo(i, false)
					widget.Changed(c)
				}
			})
		}
	}, layout.W(width), layout.Shrink(0), layout.Pad(12), layout.Gap(10))
	v.thumbFocus = scroll.ID()
	if scroll.Focusable(input.CursorDefault).FocusVisible() {
		scroll.Border(2, popupFocusColor(c))
	}
	if pos, ok := c.ContextMenuFor(v.thumbFocus); ok {
		if i := slices.IndexFunc(rects, func(r geom.Rect) bool { return r.Contains(pos) }); i >= 0 {
			s.pptThumbMenu(c, tab, v, i, pos)
		}
	}
	for _, ev := range c.PointerEvents() {
		switch ev.Kind {
		case input.Press:
			if ev.Button != input.ButtonLeft || pressed < 0 || !rects[pressed].Contains(ev.Pos) {
				continue
			}
			v.selectThumbnail(pressed, ev.Mods.Has(input.ModShift) || ev.Mods.Shortcut())
			v.thumbDrag = pptThumbDrag{at: pressed, boundary: -1, start: ev.Pos.Y, active: true}
			c.SetFocus(v.thumbFocus)
			widget.Changed(c)
		case input.Move:
			d := &v.thumbDrag
			if !d.active || !d.moving && math.Abs(float64(ev.Pos.Y-d.start)) < 6 {
				continue
			}
			d.moving = true
			i := slices.IndexFunc(rects, func(r geom.Rect) bool { return ev.Pos.Y < r.Y+r.H/2 })
			if i < 0 {
				i = len(rects)
			}
			d.boundary = i
			formSignal(&v.thumbRevision).Notify()
		case input.Release:
			if ev.Button != input.ButtonLeft {
				continue
			}
			d := v.thumbDrag
			if d.moving && v.reorder(v.selected, d.boundary) {
				v.changed(tab)
			}
			if d.active {
				v.thumbDrag = pptThumbDrag{}
				widget.Changed(c)
			}
		case input.Cancel:
			v.thumbDrag = pptThumbDrag{}
			widget.Changed(c)
		}
	}
	for _, e := range c.EventsFor(v.thumbFocus) {
		key, ok := e.(input.KeyEvent)
		if !ok || !key.Down {
			continue
		}
		switch key.Key {
		case input.KeyEnter:
			if v.addSlide(nil) {
				v.changed(tab)
			}
		case input.KeyDelete, input.KeyBackspace:
			if v.removeSlides() {
				v.changed(tab)
			}
		case input.KeyUp:
			v.goTo(v.index-1, false)
		case input.KeyDown:
			v.goTo(v.index+1, false)
		case input.KeyD:
			if key.Mods.Shortcut() && v.duplicateSlide() {
				v.changed(tab)
			}
		}
		widget.Changed(c)
	}
	_, offset := scroll.Offset()
	first, end = pptThumbWindow(offset, float64(max(scroll.Rect().H, c.Size().H/2)), stride, len(v.p.Slides))
	if first != v.thumbFirst || end != v.thumbEnd {
		v.thumbFirst, v.thumbEnd = first, end
		formSignal(&v.thumbRevision).Notify()
	}
	s.queuePPTThumbnailsIn(v, first, end)
}

func (v *pptDocument) duplicateSlide() bool {
	if v.poster {
		return false
	}
	n := len(v.p.Slides)
	v.recordDeck()
	v.p.DuplicateSlide(v.index)
	if len(v.p.Slides) == n {
		return false
	}
	v.goTo(v.index+1, false)
	return true
}

func (v *pptDocument) selectThumbnail(index int, extend bool) {
	if extend || !slices.Contains(v.selected, index) {
		v.goTo(index, extend)
		return
	}
	v.index, v.edit = index, nil
}

func (s *Shell) pptThumbMenu(c *ui.Context, tab *workspace.Doc, v *pptDocument, index int, pos geom.Point) {
	v.selectThumbnail(index, false)
	v.thumbDrag = pptThumbDrag{}
	c.SetFocus(v.thumbFocus)
	item := func(name, icon string, run func() bool) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() {
			if run() {
				v.changed(tab)
				widget.Changed(c)
			}
		}}
	}
	hide := i18n.T("ribbon.toolbar.hideSlide")
	if v.current().Hidden {
		hide = i18n.T("slides.thumbs.unhideSlide")
	}
	items := []widget.MenuItem{
		item(i18n.T("ribbon.toolbar.newSlide"), "newslide", func() bool { return v.addSlide(nil) }),
		item(i18n.T("slides.thumbs.duplicateSlide"), "dup", v.duplicateSlide),
		item(i18n.T("slides.thumbs.deleteSlide"), "trash", v.removeSlides),
		item(hide, "eye", func() bool { slide := v.current(); slide.Hidden = !slide.Hidden; slide.Touch(); return true }),
	}
	if v.poster {
		items = nil
	}
	var layouts []widget.MenuItem
	for _, l := range v.p.Layouts {
		layouts = append(layouts, item(l.Name, "layout", func() bool { v.current().Layout = l; v.current().Touch(); return true }))
	}
	items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.layout"), Icon: "layout", Sub: func() []widget.MenuItem { return layouts }})
	widget.OpenMenu(c, "ppt-thumbnails", items, pos)
}

func (s *Shell) queuePPTThumbnails(v *pptDocument) {
	s.queuePPTThumbnailsIn(v, 0, len(v.p.Slides))
}

func pptThumbWindow(offset, height, stride float64, count int) (first, end int) {
	return max(0, min(count, int((offset-12)/stride)-1)),
		min(count, int(math.Ceil((offset+height)/stride))+2)
}

func (s *Shell) queuePPTThumbnailsIn(v *pptDocument, first, end int) {
	for range len(v.thumbResults) {
		result := <-v.thumbResults
		delete(v.pending, result.slide)
		if v.versions[result.slide] == result.generation && slices.Contains(v.p.Slides, result.slide) {
			v.thumbs[result.slide] = result.image
		}
	}
	if len(v.pending) > 0 {
		return
	}
	post := s.pdf.post
	var indices []int
	for i := first; i < end; i++ {
		slide := v.p.Slides[i]
		if v.thumbs[slide] == nil {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return
	}
	if post == nil {
		for _, i := range indices {
			v.thumbs[v.p.Slides[i]] = slidepaint.Thumbnail(v.p.Slides[i], v.p, 176, 99, slidepaint.Opt{})
		}
		return
	}
	// Snapshot the editable shape trees on the UI thread. The worker owns the
	// copies and gets its own decoded assets for the batch.
	presentation := *v.p
	presentation.Slides = nil
	type job struct {
		target     *pptx.Slide
		slide      pptx.Slide
		generation int
		assets     *slidepaint.Media
	}
	var jobs []job
	for _, i := range indices[:min(pptThumbBatchSize, len(indices))] {
		slide := v.p.Slides[i]
		copySlide := *slide
		copySlide.Shapes = slideview.CloneShapes(slide.Shapes)
		v.pending[slide] = true
		jobs = append(jobs, job{slide, copySlide, v.versions[slide], slidepaint.ReadMedia(v.p, slide)})
	}
	if v.thumbResults == nil {
		v.thumbResults = make(chan pptThumbResult, pptThumbBatchSize)
	}
	results := v.thumbResults
	revision := formSignal(&v.thumbRevision)
	go func() {
		var thumbnails slidepaint.ThumbnailRenderer
		for _, job := range jobs {
			img := thumbnails.Draw(&job.slide, &presentation, 176, 99, slidepaint.Opt{Media: job.assets})
			results <- pptThumbResult{job.target, job.generation, img}
			revision.Notify()
		}
	}()
}
