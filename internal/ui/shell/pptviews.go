package shell

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawPPTSorter(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	formSignal(&v.thumbRevision).Get(c)
	p := s.palette()
	width := c.Size().W
	cols := max(1, int((width-30)/228))
	cell := (width - 48 - float32(cols-1)*18) / float32(cols)
	wh, ht := slidepaint.SlideSize(v.p)
	var rects []geom.Rect
	pressed := -1
	list := ui.Scroll(c, func() {
		for start := 0; start < len(v.p.Slides); start += cols {
			ui.Row(c, func() {
				for index := start; index < min(start+cols, len(v.p.Slides)); index++ {
					slide := v.p.Slides[index]
					ui.Key(c, fmt.Sprintf("%p", slide), func() {
						name := fmt.Sprintf(i18n.T("slides.show.slide2"), index+1)
						box := ui.Column(c, func() {
							img := ui.Div(c, layout.Size(cell, cell*ht/wh)).Bg(p.Paper).Radius(3).Shadow(paperShadow())
							img.Paint(func(l *paint.List, r geom.Rect) {
								if slide.Hidden {
									l.Opacity(.45)
									defer l.Pop()
								}
								if bitmap := v.thumbs[slide]; bitmap != nil {
									l.DrawImage(bitmap, r, geom.Rad(3))
								}
								if slices.Contains(v.selected, index) {
									l.Stroke(r, geom.Rad(3), 3, p.PPT)
								}
							})
							label(c, fmt.Sprint(index+1), 12, p.Ink3)
						}, layout.W(cell), layout.Gap(6), layout.Shrink(0)).Semantics(a11y.RoleButton, name)
						hit := box.Focusable(input.CursorPointer)
						if hit.PressedNow {
							pressed = index
						}
						if hit.FocusVisible() {
							box.Border(2, popupFocusColor(c))
						}
						if hit.Clicked && !hit.PressedNow && !v.thumbDrag.active {
							v.goTo(index, false)
							widget.Changed(c)
						}
						rects = append(rects, box.Rect())
						if v.thumbDrag.moving && v.thumbDrag.boundary == index {
							box.PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X-8, r.Y, 3, r.H-20), geom.Rad(1), p.PPT) })
						}
					})
				}
			}, layout.Gap(18), layout.Shrink(0))
		}
	}, layout.Grow(1), layout.Pad(24), layout.Gap(22)).Label(i18n.T("ribbon.toolbar.slideSorter"))
	v.thumbFocus = list.ID()
	if list.Focusable(input.CursorDefault).FocusVisible() {
		list.Border(2, popupFocusColor(c))
	}
	if pos, ok := c.ContextMenuFor(v.thumbFocus); ok {
		if i := slices.IndexFunc(rects, func(r geom.Rect) bool { return r.Contains(pos) }); i >= 0 {
			s.pptThumbMenu(c, tab, v, i, pos)
		}
	}
	for _, event := range c.PointerEvents() {
		switch event.Kind {
		case input.Press:
			if event.Button != input.ButtonLeft || pressed < 0 || !rects[pressed].Contains(event.Pos) {
				continue
			}
			v.selectThumbnail(pressed, event.Mods.Has(input.ModShift) || event.Mods.Shortcut())
			v.thumbDrag = pptThumbDrag{active: true, at: pressed, boundary: -1, start: event.Pos.Y, startX: event.Pos.X}
			c.SetFocus(v.thumbFocus)
			if event.Clicks == 2 {
				v.viewMode = 0
			}
			widget.Changed(c)
		case input.Move:
			d := &v.thumbDrag
			if d.active && math.Hypot(float64(event.Pos.X-d.startX), float64(event.Pos.Y-d.start)) >= 6 {
				at := slices.IndexFunc(rects, func(r geom.Rect) bool { return r.Contains(event.Pos) })
				d.moving = true
				d.boundary = at
				if at >= 0 && event.Pos.X > rects[at].X+rects[at].W/2 {
					d.boundary++
				}
				widget.Changed(c)
			}
		case input.Release:
			if event.Button != input.ButtonLeft {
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
	for _, event := range c.EventsFor(v.thumbFocus) {
		key, ok := event.(input.KeyEvent)
		if !ok || !key.Down {
			continue
		}
		switch key.Key {
		case input.KeyDelete, input.KeyBackspace:
			if v.removeSlides() {
				v.changed(tab)
			}
		case input.KeyLeft:
			v.goTo(v.index-1, false)
		case input.KeyRight:
			v.goTo(v.index+1, false)
		case input.KeyUp:
			v.goTo(v.index-cols, false)
		case input.KeyDown:
			v.goTo(v.index+cols, false)
		case input.KeyEnter:
			v.viewMode = 0
		}
		widget.Changed(c)
	}
	s.queuePPTThumbnails(v)
}
func (s *Shell) drawPPTReading(c *ui.Context, v *pptDocument) {
	p := s.palette()
	notes := v.viewMode == 3
	slide := v.current()
	if slide == nil {
		return
	}
	ui.Column(c, func() {
		ui.Row(c, func() {
			for _, item := range []struct {
				name string
				run  func()
			}{
				{i18n.T("slides.anim.exit"), func() { v.viewMode = 0 }}, {i18n.T("slides.show.previousSlide"), func() { v.goTo(v.index-1, false) }}, {i18n.T("slides.show.nextSlide"), func() { v.goTo(v.index+1, false) }},
			} {
				box := ui.Row(c, func() { label(c, item.name, 13, p.Ink) }, layout.H(28), layout.Middle(), layout.PadVH(0, 12)).Radius(6)
				if buttonHit(c, box, item.name, false, p.Hover).Clicked {
					item.run()
					widget.Changed(c)
				}
			}
		}, layout.H(34), layout.Center(), layout.Middle())
		screen := ui.Div(c, layout.Grow(1), layout.MinH(0))
		screen.Paint(func(l *paint.List, r geom.Rect) {
			bounds, scale := fitShow(r.Inset(geom.VH(14, 24)), v.p)
			l.Shadows(bounds, geom.Rad(2), paperShadow())
			slidepaint.Paint(l, slide, v.p, scale, slidepaint.Opt{Origin: geom.Pt(bounds.X, bounds.Y), Assets: v.images})
		})
		if notes {
			ui.Scroll(c, func() { label(c, slide.Notes, 15, p.Ink) }, layout.H(185), layout.Pad(24))
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Desk)
}

type pptPrintState struct {
	open       bool
	handout    int
	notesState *ui.Signal[bool]
}

func (d *pptPrintState) notesSignal() *ui.Signal[bool] {
	return formSignal(&d.notesState)
}

func pptHandouts(v *pptDocument, n int, notes bool) []wordPrintFrame {
	if n != 1 && n != 2 && n != 3 && n != 6 {
		n = 1
	}
	if notes {
		n = 1
	}
	kind := pptx.HandoutMaster
	if notes {
		kind = pptx.NotesMaster
	}
	master := v.p.PaperMaster(kind)
	paper := pptPaperSize(v.p, kind)
	var pages []wordPrintFrame
	visible := slices.DeleteFunc(slices.Clone(v.p.Slides), func(s *pptx.Slide) bool { return s.Hidden })
	for start := 0; start < len(visible); start += n {
		f := wordPrintFrame{size: paper}
		f.list.Background = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		drawPaperMaster(&f.list, v.p, master, geom.R(0, 0, paper.W, paper.H))
		cols, rows := 1, n
		if n == 6 {
			cols, rows = 2, 3
		}
		slotW, slotH := (f.size.W-56)/float32(cols), (f.size.H-56)/float32(rows)
		if notes {
			slotH = paper.H * .43
		}
		for offset, slide := range visible[start:min(start+n, len(visible))] {
			bounds := geom.R(28+float32(offset%cols)*slotW, 28+float32(offset/cols)*slotH, slotW-8, slotH-8)
			if notes {
				bounds = pptMasterSlot(master, "sldImg", v.p, paper, bounds)
			}
			r, scale := fitShow(bounds, v.p)
			slidepaint.Paint(&f.list, slide, v.p, scale, slidepaint.Opt{Origin: geom.Pt(r.X, r.Y), Assets: v.images})
			f.list.Stroke(r, geom.Rad(0), .5, color.NRGBA{A: 65})
			if notes {
				body := &dml.TextBody{}
				for _, line := range strings.Split(slide.Notes, "\n") {
					body.Paras = append(body.Paras, dml.Para{Runs: []dml.Run{{Text: line, SizeHundredthPt: 1200}}})
				}
				note := pptMasterSlot(master, "body", v.p, paper, geom.R(28, paper.H*.5, slotW, paper.H*.475))
				text := slidepaint.LayoutText(body, float64(note.W), float64(note.H), v.p.Theme, nil)
				f.list.Transform(geom.Translate(note.X, note.Y))
				slidepaint.PaintTextBox(&f.list, text, 1)
				f.list.Pop()
			}
		}
		pages = append(pages, f)
	}
	return pages
}

func (s *Shell) drawPPTPrint(c *ui.Context, v *pptDocument) {
	state := &v.print
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("shell.commands.print"), OK: i18n.T("shell.commands.print"), Width: 440, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		label(c, i18n.T("slides.views.slidesPerHandoutPage"), 13, p.Ink)
		ui.Row(c, func() {
			for _, n := range []int{1, 2, 3, 6} {
				value := fmt.Sprint(n)
				btn := ui.Row(c, func() { label(c, value, 13, p.Ink) }, layout.Size(50, 30), layout.Center(), layout.Middle()).Border(1, p.Line).Radius(5)
				if state.handout == n {
					btn.Bg(p.KindSoft(s.ws.Active().Kind))
				}
				if buttonHit(c, btn, value, false, p.Hover).Clicked {
					state.handout = n
					widget.Changed(c)
				}
			}
		}, layout.Gap(8))
		ui.Checkbox(c, i18n.T("slides.commands.notesPage"), state.notesSignal()).Changed()
	}, OnOK: func() bool {
		if s.pdf.print == nil {
			return false
		}
		pages := pptHandouts(v, state.handout, state.notesSignal().Peek())
		printPDF := s.pdf.print
		go func() {
			data, err := buildWordPrintPDF(context.Background(), pages, false)
			finish := func() {
				if err == nil {
					err = printPDF(data, 1)
				}
				if err != nil {
					s.pdfDialogError(err)
				}
			}
			if post := s.pdf.post; post != nil {
				post(finish)
			} else {
				finish()
			}
		}()
		return true
	}}, &state.open)
}
