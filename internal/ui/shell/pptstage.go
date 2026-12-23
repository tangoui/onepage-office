package shell

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	uitheme "github.com/tangoui/tango/ui/theme"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

type pptDrag struct {
	mode     string
	start    slideview.Point
	frames   map[int]slideview.Frame
	handle   slideview.Handle
	guides   slideview.Guides
	marquee  geom.Rect
	selected []int
	pushed   bool
}

func pptStageRect(r geom.Rect, v *pptDocument, zoom int) (geom.Rect, float32) {
	w, h := slidepaint.SlideSize(v.p)
	if w <= 0 || h <= 0 {
		return geom.Rect{}, 1
	}
	// 100% fits the slide to the stage like WPS; lower zooms shrink from there.
	fit := min(r.W-44, (r.H-44)*w/h)
	width := max(1, fit*float32(min(zoom, 100))/100)
	height := width * h / w
	return geom.R(r.X+(r.W-width)/2, r.Y+(r.H-height)/2, width, height), width / w
}

// stageRect places the slide in the normal view. 100% fits the slide to
// the stage (or to its width with fitWidth); other zooms scale from there.
// A slide larger than the stage scrolls; stageScroll and stageScrollX are
// clamped here.
func (v *pptDocument) stageRect(r geom.Rect, zoom int) (geom.Rect, float32) {
	w, h := slidepaint.SlideSize(v.p)
	if w <= 0 || h <= 0 {
		return geom.Rect{}, 1
	}
	base := min(r.W-44, (r.H-44)*w/h)
	if v.fitWidth {
		base = r.W - 44
	}
	width := max(1, base*float32(zoom)/100)
	height := width * h / w
	place := func(start, span, size float32, scroll *float32) float32 {
		overflow := size + 44 - span
		if overflow <= 0 {
			*scroll = 0
			return start + (span-size)/2
		}
		*scroll = max(0, min(*scroll, overflow))
		return start + 22 - *scroll
	}
	x := place(r.X, r.W, width, &v.stageScrollX)
	y := place(r.Y, r.H, height, &v.stageScroll)
	return geom.R(x, y, width, height), width / w
}

func (s *Shell) drawPPTStage(c *ui.Context, tab *workspace.Doc, v *pptDocument, left float32) {
	formSignal(&v.stageRevision).Get(c)
	p := s.palette()
	h := c.Size().H - theme.TabBarHeight - theme.MenuBarHeight - theme.StatusBarHeight
	if !s.collapsed {
		h -= theme.RibbonHeight
	}
	if !v.hideNotes {
		h -= v.notesHeight
	}
	width := c.Size().W - left
	if v.anim.pane || v.flags["taskPane"] && c.Size().W >= 720 {
		width -= 261
	}
	box := ui.StackBox(c, func() {
		formSignal(&v.stageRevision).Get(c)
		if c.A11yEnabled() && v.current() != nil {
			drawAccessibleSlideText(c, v.current().Shapes)
		}
	}, layout.Size(width, max(1, h)), layout.MinW(0)).
		Semantics(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea")).A11yKeyboard().Clip()
	v.focus = box.ID()
	c.CaptureTab(v.focus)
	if box.Focusable(input.CursorDefault).FocusVisible() {
		box.Border(2, popupFocusColor(c))
	}
	if v.current() == nil {
		return
	}
	oldX, oldY := v.stageScrollX, v.stageScroll
	if dx, dy, ok := c.WheelFor(box.ID()); ok {
		if c.PointerMods().Has(input.ModShift) && dx == 0 {
			dx, dy = dy, 0
		}
		v.stageScroll += dy
		v.stageScrollX += dx
	}
	area, scale := v.stageRect(box.Rect(), tab.Zoom)
	if oldX != v.stageScrollX || oldY != v.stageScroll {
		formSignal(&v.stageRevision).Notify()
	}
	modal := widget.ModalOpen(c)
	if modal && v.finishPPTDrag(tab) {
		formSignal(&v.stageRevision).Notify()
	}
	for _, ev := range c.PointerEvents() {
		if widget.MenuOpen(c) || modal {
			break
		}
		pt := func(p geom.Point) slideview.Point {
			k := slidepaint.EMUPerPoint / float64(scale)
			return slideview.Point{X: float64(p.X-area.X) * k, Y: float64(p.Y-area.Y) * k}
		}
		shift := ev.Mods.Has(input.ModShift)
		switch ev.Kind {
		case input.Press:
			if area.Contains(ev.Pos) && ev.Button == input.ButtonRight {
				s.pptStageMenu(c, v, pt(ev.Pos), ev.Pos)
				widget.Changed(c)
				continue
			}
			if !area.Contains(ev.Pos) || ev.Button != input.ButtonLeft {
				continue
			}
			c.SetFocus(v.focus)
			if v.applyPPTAnimationBrush(v.view().Hit(pt(ev.Pos))) {
				v.changed(tab)
				widget.Changed(c)
				continue
			}
			if v.applyBrush(pt(ev.Pos)) {
				v.changed(tab)
				widget.Changed(c)
				continue
			}
			if v.pptPress(pt(ev.Pos), ev.Clicks, shift, float64(scale)) {
				formSignal(&v.stageRevision).Notify()
				if ev.Clicks >= 2 {
					widget.Changed(c)
				} else {
					formSignal(&v.selectionRevision).Notify()
				}
			}
		case input.Move:
			if v.drag.mode != "" {
				v.pptMove(pt(ev.Pos), shift, ev.Mods.Has(input.ModAlt), float64(scale))
				formSignal(&v.stageRevision).Notify()
				if v.drag.mode == "marquee" {
					formSignal(&v.selectionRevision).Notify()
				}
			}
		case input.Release:
			if v.finishPPTDrag(tab) {
				formSignal(&v.stageRevision).Notify()
			}
		}
	}

	if c.Focused() == v.focus && !modal {
		s.pptInput(c, tab, v, scale)
	}
	var boxText slidepaint.TextBox
	var activeCaret pptTextPos
	var anchorCaret pptTextPos
	skip := 0
	if shape := v.editShape(); shape != nil {
		boxText = v.textBox(shape, true)
		activeCaret, anchorCaret = v.edit.pos, v.edit.anchor
		if v.edit.composition != "" {
			a, _ := v.edit.rangeOf()
			activeCaret = pptTextPos{a.Para, a.Offset + v.edit.compOffset}
			anchorCaret = activeCaret
			skip = shape.ID
		}
	}
	now := time.Now()
	activePreview := v.anim.preview.Active(now)
	var kind string
	phase := 1.0
	if tr := v.current().Transition; tr != nil && !v.anim.transition.IsZero() {
		kind = tr.Kind
		phase = slideview.Phase(now.Sub(v.anim.transition), tr.DurMs)
	}
	if activePreview || phase < 1 {
		c.WakeAt(c.Now().Add(time.Second / 60))
	}
	box.Paint(func(l *paint.List, r geom.Rect) {
		widget.Observe(c)
		formSignal(&v.stageRevision).Get(c)
		area, scale := v.stageRect(r, tab.Zoom)
		shadows := []paint.Shadow{{Y: 2, Blur: 6, Color: color.NRGBA{A: 38}}, {Y: 16, Blur: 40, Spread: -16, Color: color.NRGBA{A: 89}}}
		if phase >= 1 && slidepaint.HasOpaqueBackground(v.current(), v.p) {
			paintExposedPaperShadow(l, area, c.Size(), c.PixelScale(), 2, shadows)
		} else {
			l.Shadows(area, geom.Rad(2), shadows)
		}
		opt := slidepaint.Opt{Origin: geom.Pt(area.X, area.Y), Assets: v.images, PlaceholderHints: true, SkipTextID: skip}
		if !v.fontsReplaced {
			opt.Shaper = slidepaint.TangoShaper{OnReplace: func() {
				v.fontsReplaced = true
				widget.Changed(c)
			}}
		}
		if activePreview {
			opt.Object = func(id int) slidepaint.ObjectFrame {
				return visualAnimation(v.anim.preview.Object(id, now), objectBounds(v.current().Shapes, id, scale, v.p, v.current()), area.H)
			}
		}
		start := len(l.Ops)
		paintPPTTransition(l, v.p, v.current(), area, scale, opt, kind, phase)
		if s.pptCPU && s.pdf.post != nil && phase >= 1 && !activePreview && v.drag.mode == "" {
			v.raster.replace(l, start, c.PixelScale())
		}
		if v.flags["ruler"] {
			s.drawPPTRulers(l, area, scale)
		}
		l.Clip(area, geom.Rad(2))
		if v.flags["referenceGuides"] {
			s.drawPPTReferenceGuides(l, area)
		}
		s.drawPPTCommentMarks(l, area, v)
		if v.flags["pgrid"] {
			grid := color.NRGBA{A: 16}
			for i := 1; i < 20; i++ {
				x := area.X + area.W*float32(i)/20
				l.Line(geom.Pt(x, area.Y), geom.Pt(x, area.Y+area.H), 1, grid)
			}
			for i := 1; i < 12; i++ {
				y := area.Y + area.H*float32(i)/12
				l.Line(geom.Pt(area.X, y), geom.Pt(area.X+area.W, y), 1, grid)
			}
		}
		if v.anim.pane || tab.RibbonTab == "ribbon.tab.animations" {
			drawAnimationBadges(l, area, scale, v)
		}
		drawPPTOverlays(l, area, scale, v)
		if v.edit != nil && len(boxText.Paras) > 0 {
			frame := v.view().Frame(v.edit.id)
			origin := pptScreen(v.view().World(frame.World(slideview.Point{})), area, scale)
			l.Transform(geom.Translate(origin.X, origin.Y).Mul(geom.Rotate(frame.Rotation * math.Pi / 180)))
			if skip != 0 {
				slidepaint.PaintTextBox(l, boxText, scale)
			}
			if activeCaret != anchorCaret {
				a, b := anchorCaret, activeCaret
				if a.Para > b.Para || a.Para == b.Para && a.Offset > b.Offset {
					a, b = b, a
				}
				for i := a.Para; i <= min(b.Para, len(boxText.Paras)-1); i++ {
					para := boxText.Paras[i]
					for _, line := range para.Lines {
						lo, hi := line.Start, line.End
						if i == a.Para {
							lo = max(lo, a.Offset)
						}
						if i == b.Para {
							hi = min(hi, b.Offset)
						}
						if lo >= hi {
							continue
						}
						left, right := para.CaretRect(lo), para.CaretRect(hi)
						ink := p.Accent
						ink.A = 66
						l.Fill(geom.R(float32(boxText.X+left.X)*scale, float32(boxText.Y+para.Y+line.Y)*scale,
							float32(right.X-left.X)*scale, float32(line.Height)*scale), geom.Rad(0), ink)
					}
				}
			}
			caret := pptCaret(boxText, activeCaret)
			l.Fill(geom.R(float32(caret.X)*scale, float32(caret.Y)*scale, 1.4, float32(caret.H)*scale), geom.Rad(0), p.Accent)
			if c.Focused() == v.focus {
				at := frame.World(slideview.Point{X: caret.X * slidepaint.EMUPerPoint, Y: caret.Y * slidepaint.EMUPerPoint})
				screen := pptScreen(v.view().World(at), area, scale)
				c.WantTextInput(geom.R(screen.X, screen.Y, 1.4, float32(caret.H)*scale))
			}
			l.Pop()
		} else if c.Focused() == v.focus && len(v.view().Selected) == 1 {
			if _, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape); ok {
				center := pptScreen(v.view().World(v.view().Frame(v.view().Selected[0]).Center()), area, scale)
				c.WantTextInput(geom.R(center.X, center.Y, 1, 16))
			}
		}
		l.Pop()
	})
}

func drawPPTOverlays(l *paint.List, area geom.Rect, scale float32, v *pptDocument) {
	blue := color.NRGBA{R: 43, G: 108, B: 240, A: 255}
	red := color.NRGBA{R: 229, G: 72, B: 77, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	view := v.view()
	one := len(view.Selected) == 1
	for _, id := range view.Selected {
		f := view.Frame(id)
		point := func(h slideview.Handle) geom.Point { return pptScreen(view.World(h.Point(f)), area, scale) }
		nw, nE, se, sw := point(slideview.Handle{Horizontal: -1, Vertical: -1}), point(slideview.Handle{Horizontal: 1, Vertical: -1}),
			point(slideview.Handle{Horizontal: 1, Vertical: 1}), point(slideview.Handle{Horizontal: -1, Vertical: 1})
		path := paint.NewPath().MoveTo(nw.X, nw.Y).LineTo(nE.X, nE.Y).LineTo(se.X, se.Y).LineTo(sw.X, sw.Y).Close()
		style := paint.StrokeStyle{Width: 1}
		if !one || v.edit != nil {
			style.Dash = []float32{4, 3}
		}
		l.StrokePath(path, style, blue)
		if one && v.edit == nil {
			for _, h := range slideview.Handles {
				p := point(h)
				l.Fill(geom.R(p.X-4.5, p.Y-4.5, 9, 9), geom.Rad(4.5), white)
				l.Stroke(geom.R(p.X-4.5, p.Y-4.5, 9, 9), geom.Rad(4.5), 1, blue)
			}
			top := point(slideview.Handle{Vertical: -1})
			rot := pptScreen(view.World(f.World(slideview.Point{X: f.W / 2, Y: -18 * slidepaint.EMUPerPoint / float64(scale)})), area, scale)
			l.Line(top, rot, 1, blue)
			l.Fill(geom.R(rot.X-6, rot.Y-6, 12, 12), geom.Rad(6), white)
			l.Stroke(geom.R(rot.X-6, rot.Y-6, 12, 12), geom.Rad(6), 1, blue)
		}
	}
	if g := v.drag.guides.X; g != nil {
		at := pptScreen(view.World(slideview.Point{X: g.At}), area, scale).X
		l.Line(geom.Pt(at, area.Y), geom.Pt(at, area.Y+area.H), 1, red)
	}
	if g := v.drag.guides.Y; g != nil {
		at := pptScreen(view.World(slideview.Point{Y: g.At}), area, scale).Y
		l.Line(geom.Pt(area.X, at), geom.Pt(area.X+area.W, at), 1, red)
	}
	if r := v.drag.marquee; r.W > 0 && r.H > 0 {
		k := scale / slidepaint.EMUPerPoint
		box := geom.R(area.X+r.X*k, area.Y+r.Y*k, r.W*k, r.H*k)
		ink := blue
		ink.A = 20
		l.Fill(box, geom.Rad(0), ink)
		l.Stroke(box, geom.Rad(0), 1, blue)
	}
}

func pptScreen(p slideview.Point, r geom.Rect, scale float32) geom.Point {
	k := scale / slidepaint.EMUPerPoint
	return geom.Pt(r.X+float32(p.X)*k, r.Y+float32(p.Y)*k)
}

func (v *pptDocument) pptPress(pt slideview.Point, clicks int, shift bool, scale float64) bool {
	view := v.view()
	if v.edit != nil && view.Hit(pt) == v.edit.id {
		v.setTextCaret(pt, shift)
		v.drag = pptDrag{mode: "text"}
		return true
	}
	v.edit = nil
	local := view.Local(pt)
	if len(view.Selected) == 1 {
		id := view.Selected[0]
		f := view.Frame(id)
		threshold := 7 * slidepaint.EMUPerPoint / scale
		handle := func(mode string, h slideview.Handle) {
			v.drag = pptDrag{mode: mode, handle: h, start: local, frames: map[int]slideview.Frame{id: f}}
		}
		p := f.World(slideview.Point{X: f.W / 2, Y: -18 * slidepaint.EMUPerPoint / scale})
		if math.Hypot(p.X-local.X, p.Y-local.Y) <= threshold {
			handle("rotate", slideview.Handle{})
			return true
		}
		for _, h := range slideview.Handles {
			p := h.Point(f)
			if math.Hypot(p.X-local.X, p.Y-local.Y) <= threshold {
				handle("resize", h)
				return true
			}
		}
	}
	id := view.Pick(pt, shift)
	if clicks >= 2 && id != 0 {
		if view.EnterGroup(id) {
			view.Pick(pt, false)
		} else if !v.openEquation(id) && !v.openAttachment(id) && !v.openChartEditor(id) && !v.openSmartArtEditor(id) {
			v.startText(id, pt, true)
		}
		return true
	}
	switch {
	case id == 0:
		v.drag = pptDrag{mode: "marquee", start: pt, selected: slices.Clone(view.Selected)}
	case !shift:
		v.drag = pptDrag{mode: "move", start: local, frames: map[int]slideview.Frame{}}
		for _, id := range view.Selected {
			v.drag.frames[id] = view.Frame(id)
		}
	}
	return true
}

func (v *pptDocument) finishPPTDrag(tab *workspace.Doc) bool {
	if v.drag.mode == "" {
		return false
	}
	if v.drag.pushed {
		v.changed(tab)
	}
	v.drag = pptDrag{}
	return true
}

func (v *pptDocument) pptMove(pt slideview.Point, shift, alt bool, scale float64) {
	d := &v.drag
	view := v.view()
	switch d.mode {
	case "text":
		v.setTextCaret(pt, true)
		return
	case "marquee":
		view.MarqueeMode(d.start, pt, d.selected, v.home.intersect)
		d.marquee = geom.R(float32(min(d.start.X, pt.X)), float32(min(d.start.Y, pt.Y)),
			float32(math.Abs(pt.X-d.start.X)), float32(math.Abs(pt.Y-d.start.Y)))
		return
	}
	local := view.Local(pt)
	delta := local.Sub(d.start)
	if !d.pushed {
		if d.mode == "move" && math.Hypot(delta.X, delta.Y)*scale/slidepaint.EMUPerPoint < 2 {
			return
		}
		view.Checkpoint()
		d.pushed = true
	}
	switch d.mode {
	case "move":
		d.guides = slideview.Guides{}
		for id, f := range d.frames {
			f.X, f.Y = f.X+delta.X, f.Y+delta.Y
			if !alt && v.flags["pguide"] && len(d.frames) == 1 {
				var others []slideview.Frame
				for _, s := range view.Shapes() {
					i := slideview.ShapeID(s)
					if i != id {
						others = append(others, view.Frame(i))
					}
				}
				d.guides = slideview.Snap(f, others, view.Width, view.Height)
				f.X, f.Y = f.X+d.guides.DX, f.Y+d.guides.DY
			}
			view.SetFrame(id, f)
		}
	case "resize", "rotate":
		for id, f := range d.frames {
			if d.mode == "resize" {
				f = slideview.Resize(f, d.handle, local, shift, slideview.Point{X: view.Width * .02, Y: view.Height * .02})
			} else {
				f.Rotation = slideview.Rotate(f, local, shift)
			}
			view.SetFrame(id, f)
		}
	}
}

func (s *Shell) pptInput(c *ui.Context, tab *workspace.Doc, v *pptDocument, scale float32) {
	view := v.view()
	editing := v.edit != nil
	comp, at := c.CompositionFor(v.focus)
	if v.edit == nil && comp != "" && len(view.Selected) == 1 {
		v.startText(view.Selected[0], slideview.Point{}, false)
	}
	if v.edit != nil {
		v.edit.composition, v.edit.compOffset = comp, min(max(0, at), utf8.RuneCountInString(comp))
	}
	for _, event := range c.EventsFor(v.focus) {
		changed := false
		local := false
		switch event := event.(type) {
		case input.TextInput:
			if v.edit == nil && len(view.Selected) == 1 && v.startText(view.Selected[0], slideview.Point{}, false) {
				v.edit.anchor = pptTextPos{}
			}
			changed = v.writeText(event.Text)
			local = true
		case input.KeyEvent:
			if !event.Down || comp != "" {
				continue
			}
			shift, command := event.Mods.Has(input.ModShift), event.Mods.Shortcut()
			if v.edit != nil && !command {
				name := map[input.Key]string{input.KeyLeft: "Left", input.KeyRight: "Right", input.KeyUp: "Up", input.KeyDown: "Down",
					input.KeyHome: "Home", input.KeyEnd: "End", input.KeyEnter: "Enter", input.KeyTab: "Tab",
					input.KeyBackspace: "Backspace", input.KeyDelete: "Delete", input.KeyEscape: "Escape"}[event.Key]
				if name != "" {
					changed = v.editTextKey(name, shift)
					local = true
				}
			} else if command {
				switch event.Key {
				case input.KeyA:
					if v.edit == nil {
						view.SelectAll()
						formSignal(&v.selectionRevision).Notify()
					} else {
						v.edit.anchor = pptTextPos{}
						if shape := v.editShape(); shape != nil && shape.Text != nil && len(shape.Text.Paras) > 0 {
							i := len(shape.Text.Paras) - 1
							v.edit.pos = pptTextPos{i, paraLength(shape.Text.Paras[i])}
						}
					}
					local = true
				case input.KeyZ:
					changed = v.travel(shift)
				case input.KeyD:
					changed = view.Paste(view.Copy(), true)
				case input.KeyC, input.KeyX:
					if v.edit == nil {
						action := i18n.T("ribbon.toolbar.copy")
						if event.Key == input.KeyX {
							action = i18n.T("ribbon.toolbar.cut")
						}
						s.usePPTClipboard(c, v, action)
					} else {
						local = true
						a, b := v.edit.rangeOf()
						if shape := v.editShape(); shape != nil && shape.Text != nil && a != b {
							var out []string
							for i := a.Para; i <= b.Para; i++ {
								p := shape.Text.Paras[i]
								chars := []rune((&dml.TextBody{Paras: []dml.Para{p}}).PlainText())
								lo, hi := 0, len(chars)
								if i == a.Para {
									lo = a.Offset
								}
								if i == b.Para {
									hi = b.Offset
								}
								out = append(out, string(chars[lo:hi]))
							}
							c.Window().WriteClipboard(strings.Join(out, "\n"))
							if event.Key == input.KeyX {
								changed = v.writeText("")
							}
						}
					}
				case input.KeyV:
					if v.edit == nil {
						s.usePPTClipboard(c, v, i18n.T("ribbon.toolbar.paste"))
					} else {
						local = true
						if value := c.Window().ReadClipboard(); value != "" {
							changed = v.writeText(value)
						}
					}
				}
			} else {
				step := slidepaint.EMUPerPoint / float64(scale)
				if shift {
					step *= 10
				}
				switch event.Key {
				case input.KeyLeft:
					changed = view.Move(slideview.Point{X: -step})
					local = true
				case input.KeyRight:
					changed = view.Move(slideview.Point{X: step})
					local = true
				case input.KeyUp:
					changed = view.Move(slideview.Point{Y: -step})
					local = true
				case input.KeyDown:
					changed = view.Move(slideview.Point{Y: step})
					local = true
				case input.KeyDelete, input.KeyBackspace:
					changed = view.Delete()
				case input.KeyTab:
					view.Cycle(shift)
					formSignal(&v.selectionRevision).Notify()
					local = true
				case input.KeyEscape:
					if !view.ExitGroup() {
						view.Selected = nil
					}
				case input.KeyEnter:
					if len(view.Selected) == 1 {
						v.startText(view.Selected[0], slideview.Point{}, false)
						local = true
					}
				}
			}
		}
		if changed {
			v.changed(tab)
		}
		if local {
			formSignal(&v.stageRevision).Notify()
		} else {
			widget.Changed(c)
		}
	}
	if editing != (v.edit != nil) {
		formSignal(&v.selectionRevision).Notify()
	}
}

func (s *Shell) drawPPTNotes(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	p := s.palette()
	line := ui.Div(c, layout.H(1), layout.Shrink(0)).Bg(p.Line)
	line.Interact(input.CursorResizeNS)
	for _, event := range c.PointerEvents() {
		switch event.Kind {
		case input.Press:
			if event.Button == input.ButtonLeft && math.Abs(float64(line.Rect().Y-event.Pos.Y)) <= 4 {
				v.resizeNotes, v.notesStart, v.notesY = true, event.Pos.Y, v.notesHeight
			}
		case input.Move:
			if v.resizeNotes {
				height := max(34, min(280, v.notesY+v.notesStart-event.Pos.Y))
				if height != v.notesHeight {
					v.notesHeight = height
					formSignal(&v.notesSizeRevision).Notify()
				}
			}
		case input.Release:
			v.resizeNotes = false
		}
	}
	if slide := v.current(); slide != nil {
		ui.Key(c, fmt.Sprintf("%p", slide), func() {
			ui.ConfigProvider(c).Components(uitheme.Components{Input: uitheme.InputToken{HoverBorderColor: p.Panel, ActiveBorderColor: p.Panel}}).Body(func() {
				valueDraft := controlDraft(c, "ppt-slide-notes", slide.Notes)
				if ui.TextArea(c, valueDraft).Variant("borderless").Placeholder(i18n.T("slides.stage.clickToAddNotes")).A11yLabel(i18n.T("slides.stage.slideNotes")).
					Layout(layout.Grow(1), layout.H(v.notesHeight-8), layout.Margin(geom.Insets{Left: 8, Right: 8, Top: 4, Bottom: 4})).Changed() &&
					v.setNotes(valueDraft.Peek()) {
					v.changed(tab)
				}
			})
		})
	}
}

func (v *pptDocument) applyBrush(point slideview.Point) bool {
	if v.brush == nil {
		return false
	}
	view := v.view()
	target, ok := view.Shape(view.Hit(point)).(*pptx.SpShape)
	if !ok {
		return false
	}
	view.Checkpoint()
	target.Fill, target.Line = v.brush.Fill, v.brush.Line
	if target.Text != nil && v.brush.Text != nil && len(v.brush.Text.Paras) > 0 {
		style := v.brush.Text.Paras[0]
		for i := range target.Text.Paras {
			p := &target.Text.Paras[i]
			p.Align = style.Align
			if len(style.Runs) > 0 {
				for j := range p.Runs {
					dst, src := &p.Runs[j], style.Runs[0]
					dst.Bold, dst.Italic, dst.SizeHundredthPt, dst.Font, dst.Color, dst.Underline = src.Bold, src.Italic, src.SizeHundredthPt, src.Font, src.Color, src.Underline
				}
			}
		}
	}
	v.brush = nil
	v.current().Touch()
	return true
}
