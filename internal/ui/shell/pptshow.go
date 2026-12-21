package shell

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

var showDark = color.NRGBA{R: 27, G: 29, B: 34, A: 255}
var showWhite = color.NRGBA{R: 230, G: 232, B: 236, A: 255}
var showBlack = color.NRGBA{A: 255}
var showButton = color.NRGBA{R: 42, G: 46, B: 54, A: 255}

type pptShowState struct {
	revision *ui.Signal[struct{}]

	state      *slideview.Show
	presenter  bool
	useTimings bool
	kiosk      time.Duration
	countdown  time.Time
	close      func()
	media      pptShowMedia
	ink        pptShowInk
}

func (s *Shell) bindPPTShow(app *tango.App) {
	s.pptDisplays = func() []screen.Display { displays, _ := screen.All(app); return displays }
	s.pptLaunch = func(v *pptDocument, show *pptShowState) {
		app.Post(func() {
			surfaceOpts := tango.SurfaceOptions{
				Title: i18n.T("slides.show.onepageSlideShow"), Width: 1400, Height: 900, Centered: true, Resizable: true, Auxiliary: true,
				Appearance: tango.Appearance{TitleBar: tango.TitleBarNone},
			}
			for _, display := range s.pptDisplays() {
				if display.ID == v.anim.display {
					surfaceOpts.Centered = false
					surfaceOpts.X, surfaceOpts.Y = display.Bounds.X+12, display.Bounds.Y+12
					surfaceOpts.Width, surfaceOpts.Height = min(1400, display.WorkArea.Width-24), min(900, display.WorkArea.Height-24)
					break
				}
			}
			width, height, background := pptBackgroundShow()
			if background && width > 0 && height > 0 {
				surfaceOpts.Width, surfaceOpts.Height = width, height
			}
			show.media.app = app
			runner, surface, err := uihost.Open(app, uihost.Options{Surface: surfaceOpts, Flavor: NewTangoTheme}, func(c *ui.Context) { s.drawPPTShow(c, v, show) }, ui.RunnerOptions{})
			if err != nil {
				v.show = nil
				widget.Toast(i18n.T("slides.show.couldnTStartTheSlideShow") + err.Error())
				return
			}
			show.media.post = func(fn func()) {
				runner.Post(func() {
					fn()
					show.revision.Notify()
				})
			}
			show.close = surface.Close
			surface.OnClosed(func() {
				s.finishPPTShowMedia(v, show)
				if v.show == show {
					s.reviewPPTInk(v, show)
					v.goTo(slices.Index(v.p.Slides, show.state.Slides[show.state.Index]), false)
					v.show = nil
				}
			})
			if background {
				return
			}
			if err := surface.Fullscreen(); err != nil {
				surface.Close()
				widget.Toast(i18n.T("slides.show.couldnTEnterFullScreen") + err.Error())
				return
			}
			surface.Focus()
		})
	}
}

func (s *Shell) startPPTShow(v *pptDocument, index int, presenter bool) {
	s.startPPTShowMode(v, index, presenter, pptShowStandard)
}

func (s *Shell) startPPTShowMode(v *pptDocument, index int, presenter bool, mode pptShowMode) {
	s.startPPTShowSequence(v, v.p.Slides, index, presenter, mode)
}

func (s *Shell) startPPTShowSequence(v *pptDocument, slides []*pptx.Slide, index int, presenter bool, mode pptShowMode) {
	if v.show != nil {
		return
	}
	v.edit = nil
	state := slideview.NewShow(slices.Clone(slides), index, time.Now)
	if state.Ended {
		widget.Toast(i18n.T("slides.show.thereAreNoSlidesToShow"))
		return
	}
	state.Loop = mode == pptShowStandard && (v.flags["ploop"] || v.anim.showMode == "kiosk")
	v.show = &pptShowState{state: state, presenter: presenter || v.anim.showPresenter, useTimings: v.p.UseShowTimings(), media: pptShowMedia{mode: mode, tab: s.ws.Active()}}
	if mode == pptShowStandard && v.wps.countdownSeconds > 0 {
		v.show.countdown = time.Now().Add(time.Duration(v.wps.countdownSeconds) * time.Second)
	}
	if mode == pptShowStandard && v.anim.showMode == "kiosk" {
		v.show.kiosk = 5 * time.Second
	}
	if mode == pptShowRehearsal {
		state.StartRehearsal()
	}
	if s.pptLaunch != nil {
		s.pptLaunch(v, v.show)
	}
}

func (s *Shell) drawPPTShow(c *ui.Context, v *pptDocument, show *pptShowState) {
	if show.revision == nil {
		show.revision = ui.NewSignal(struct{}{})
	}
	widget.BeginFrame(c, show.revision)
	state := show.state
	if deadline, ok := state.AdvanceDeadline(show.kiosk); ok && show.useTimings && show.media.mode == pptShowStandard {
		now := time.Now()
		if !now.Before(deadline) {
			state.Next()
			c.WakeAt(c.Now().Add(time.Millisecond))
		} else {
			c.WakeAt(c.Now().Add(deadline.Sub(now)))
		}
	}
	show.media.sync(s, v, show)
	if state.Moving() {
		c.WakeAt(c.Now().Add(time.Second / 60))
	}
	area := ui.StackBox(c, func() {
		defer drawPPTCountdown(c, show.countdown)
		if show.presenter {
			s.drawPPTPresenter(c, v, show)
			s.drawPPTShowMedia(c, v, show)
			return
		}
		page := ui.StackBox(c, func() {
			if c.A11yEnabled() && !state.Ended && state.Index < len(state.Slides) && state.Blank == "" {
				drawAccessibleSlideText(c, state.Slides[state.Index].Shapes)
			}
		}, layout.Fill()).Semantics(a11y.RoleGroup, i18n.T("slides.show.slideShow"))
		page.Paint(func(l *paint.List, r geom.Rect) {
			width := min(r.W*.96, 1100)
			show.media.pageRect = geom.R(r.X+(r.W-width)/2, r.Y, width, r.H)
			paintShowFrame(l, v, state, show.media.pageRect)
		})
		s.handlePPTInk(c, v, show, page.Rect(), false)
		if page.Interact(input.CursorPointer).Clicked && show.ink.tool == "" {
			point, _ := c.Pointer()
			bounds, _ := fitShow(show.media.pageRect, v.p)
			if !s.followPPTShowLink(v, show, bounds, point) {
				state.Next()
			}
			widget.Changed(c)
		}
		ui.Row(c, func() {
			label(c, i18n.T("slides.show.toNavigateClickToAdvanceEscToExit"), 12, color.NRGBA{R: 255, G: 255, B: 255, A: 145})
		}, layout.Abs(0, layout.Unset, 0, 14), layout.Center()).A11yHidden()
		ui.Row(c, func() {
			for _, control := range []struct {
				icon, title string
				run         func()
			}{
				{"prev", i18n.T("slides.show.previousPage"), state.Prev}, {"next", i18n.T("slides.show.nextPage"), state.Next}, {"speaker", i18n.T("ribbon.toolbar.presenterView"), func() { show.presenter = true }}, {"x", i18n.T("slides.show.endShow"), state.End},
			} {
				box := ui.Row(c, func() { s.symbol(c, control.icon, 16, showWhite) }, layout.Size(30, 30), layout.Center(), layout.Middle()).Radius(15).Bg(showButton)
				if buttonHit(c, box, control.title, false, showDark).Clicked {
					control.run()
					widget.Changed(c)
				}
			}
		}, layout.Abs(16, layout.Unset, layout.Unset, 14), layout.Gap(4))
		ui.Row(c, func() { s.drawPPTInkTools(c, show) }, layout.Abs(layout.Unset, layout.Unset, 16, 14), layout.Gap(4))
		s.drawPPTShowMedia(c, v, show)
	}, layout.Fill()).Bg(showBlack).Semantics(a11y.RoleGroup, i18n.T("slides.show.slideShowWindow")).A11yKeyboard()
	area.Focusable(input.CursorDefault)
	if c.Focused() == 0 {
		c.SetFocus(area.ID())
	}
	if c.Escape() {
		state.End()
		widget.Changed(c)
	}
	for _, ev := range c.EventsFor(area.ID()) {
		switch ev := ev.(type) {
		case input.KeyEvent:
			if ev.Down {
				key := showKeyName(ev.Key)
				if key != "" {
					state.Key(key)
					widget.Changed(c)
				}
			}
		case input.TextInput:
			for _, r := range ev.Text {
				if r >= '0' && r <= '9' {
					state.Key(string(r))
				}
			}
		}
	}
	if state.Ended && show.close != nil {
		fc := show.close
		show.close = nil
		fc()
	}
}

func showKeyName(k input.Key) string {
	return map[input.Key]string{
		input.KeyRight: "Right", input.KeyLeft: "Left", input.KeyUp: "Up", input.KeyDown: "Down", input.KeySpace: "Space", input.KeyEnter: "Enter",
		input.KeyPageUp: "PageUp", input.KeyPageDown: "PageDown", input.KeyBackspace: "Backspace", input.KeyEscape: "Escape", input.KeyHome: "Home",
		input.KeyEnd: "End", input.KeyB: "B", input.KeyW: "W", input.KeyN: "N", input.KeyP: "P",
	}[k]
}

func fitShow(r geom.Rect, p *pptx.Presentation) (geom.Rect, float32) {
	w, h := slidepaint.SlideSize(p)
	if w <= 0 || h <= 0 {
		return geom.Rect{}, 1
	}
	scale := min(r.W/w, r.H/h)
	return geom.R(r.X+(r.W-w*scale)/2, r.Y+(r.H-h*scale)/2, w*scale, h*scale), scale
}

func paintShowFrame(l *paint.List, v *pptDocument, state *slideview.Show, r geom.Rect) {
	l.Fill(r, geom.Rad(0), showBlack)
	if state.Ended || state.Index >= len(state.Slides) || state.Blank == "black" {
		return
	}
	if state.Blank == "white" {
		l.Fill(r, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		return
	}
	bounds, scale := fitShow(r, v.p)
	slide := state.Slides[state.Index]
	kind, phase := state.Transition()
	opt := slidepaint.Opt{Origin: geom.Pt(bounds.X, bounds.Y), Assets: v.images, Object: func(id int) slidepaint.ObjectFrame {
		return visualAnimation(state.Object(id), objectBounds(slide.Shapes, id, scale, v.p, slide), bounds.H)
	}}
	if show := v.show; show != nil && show.state == state {
		if strokes, edited := show.ink.pages[slide]; edited {
			opt.InkOverride = &strokes
		}
	}
	paintPPTTransition(l, v.p, slide, bounds, scale, opt, kind, phase)
}

func paintPPTTransition(l *paint.List, p *pptx.Presentation, slide *pptx.Slide, r geom.Rect, scale float32, opt slidepaint.Opt, kind string, phase float64) {
	if phase >= 1 || kind == "" {
		slidepaint.Paint(l, slide, p, scale, opt)
		return
	}
	l.Clip(r, geom.Rad(0))
	defer l.Pop()
	progress := float32(phase)
	switch kind {
	case "fade":
		l.Opacity(progress)
		defer l.Pop()
	case "push", "cover", "pull":
		dx, dy := r.W*(1-progress), float32(0)
		if slide.Transition != nil {
			switch slide.Transition.Direction {
			case "r":
				dx = -dx
			case "u":
				dx, dy = 0, r.H*(1-progress)
			case "d":
				dx, dy = 0, -r.H*(1-progress)
			}
		}
		l.Transform(geom.Translate(dx, dy))
		defer l.Pop()
	case "wipe":
		wipe := geom.R(r.X, r.Y, r.W*progress, r.H)
		if slide.Transition != nil {
			switch slide.Transition.Direction {
			case "r":
				wipe.X = r.X + r.W - wipe.W
			case "u":
				wipe = geom.R(r.X, r.Y+r.H*(1-progress), r.W, r.H*progress)
			case "d":
				wipe = geom.R(r.X, r.Y, r.W, r.H*progress)
			}
		}
		l.Clip(wipe, geom.Rad(0))
		defer l.Pop()
	case "zoom":
		s := .6 + .4*progress
		l.Transform(geom.ScaleAround(s, s, geom.Pt(r.X+r.W/2, r.Y+r.H/2)))
		defer l.Pop()
		l.Opacity(progress)
		defer l.Pop()
	default:
		l.Opacity(progress)
		defer l.Pop()
	}
	slidepaint.Paint(l, slide, p, scale, opt)
}

func objectBounds(shapes []pptx.Shape, id int, scale float32, p *pptx.Presentation, slide *pptx.Slide) geom.Rect {
	k := scale / slidepaint.EMUPerPoint
	for _, shape := range shapes {
		if slideview.ShapeID(shape) == id {
			var x *dml.Xfrm
			if s, ok := shape.(*pptx.SpShape); ok {
				f := slidepaint.ShapeTransform(slide, p, s)
				x = &f
			} else {
				x = slideview.Xfrm(shape)
			}
			if x != nil {
				return geom.R(float32(x.OffX)*k, float32(x.OffY)*k, float32(x.ExtCX)*k, float32(x.ExtCY)*k)
			}
		}
		if g, ok := shape.(*pptx.Group); ok {
			if r := objectBounds(g.Shapes, id, scale, p, slide); r != (geom.Rect{}) {
				return r
			}
		}
	}
	return geom.Rect{}
}

func visualAnimation(f slideview.AnimationFrame, r geom.Rect, slideHeight float32) slidepaint.ObjectFrame {
	out := slidepaint.ObjectFrame{Hidden: f.Hidden}
	if f.Text != nil {
		out.Text = f.Text
		return out
	}
	if !f.Active || f.Hidden {
		return out
	}
	p := float32(f.Progress)
	eased := p * (2 - p)
	if f.Effect.Kind == "exit" {
		eased = 1 - eased
	}
	center := geom.Pt(r.X+r.W/2, r.Y+r.H/2)
	if f.Effect.Kind == "emph" {
		switch f.Effect.Preset {
		case "8":
			out.Transform = geom.RotateAround(float64(p)*2*math.Pi, center)
		default:
			s := 1 + float32(math.Sin(float64(p)*math.Pi))*.2
			out.Transform = geom.ScaleAround(s, s, center)
		}
		return out
	}
	switch f.Effect.Preset {
	case "1":
		out.Hidden = f.Effect.Kind == "exit"
	case "2":
		out.Transform = geom.Translate(0, (1-eased)*slideHeight)
		out.Opacity = max(.001, eased)
	case "22":
		out.ClipFraction = max(.001, eased)
	case "23":
		s := .3 + .7*eased
		out.Transform = geom.ScaleAround(s, s, center)
		out.Opacity = max(.001, eased)
	case "42":
		out.Transform = geom.Translate(0, (1-eased)*slideHeight*.15)
		out.Opacity = max(.001, eased)
	default:
		out.Opacity = max(.001, eased)
	}
	return out
}

func (s *Shell) drawPPTPresenter(c *ui.Context, v *pptDocument, show *pptShowState) {
	state := show.state
	p := state.Presenter()
	c.WakeAt(c.Now().Add(500 * time.Millisecond))
	button := func(title string, run func()) {
		buttonColor := showButton
		if title == i18n.T("slides.show.endShow") {
			buttonColor = color.NRGBA{R: 229, G: 72, B: 77, A: 255}
		}
		box := ui.Row(c, func() { label(c, title, 13, showWhite) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Bg(buttonColor).Radius(6)
		if buttonHit(c, box, title, false, showDark).Clicked {
			run()
			widget.Changed(c)
		}
	}
	ui.Column(c, func() {
		ui.Row(c, func() {
			s.symbol(c, "timer", 16, showWhite)
			n := int(p.Elapsed.Seconds())
			label(c, fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60), 22, showWhite)
			pause := i18n.T("slides.media_show.pause")
			if p.Paused {
				pause = i18n.T("slides.show.resume")
			}
			button(pause, state.ToggleTimer)
			button(i18n.T("slides.show.restartTimer"), state.ResetTimer)
			if show.media.mode == pptShowRehearsal {
				label(c, i18n.T("ribbon.toolbar.rehearseTimings"), 14, showWhite)
			}
			if show.media.mode == pptShowNarration {
				m := &show.media
				switch {
				case m.recordingBusy:
					label(c, i18n.T("slides.show.processingNarration"), 14, showWhite)
				case m.record != nil:
					label(c, fmt.Sprintf(i18n.T("slides.show.recording"), int(time.Since(m.recordAt).Minutes()), int(time.Since(m.recordAt).Seconds())%60), 14, showWhite)
					button(i18n.T("slides.show.stopRecording"), func() { s.finishPPTNarration(v, m) })
				default:
					button(i18n.T("slides.show.startRecording"), func() { s.togglePPTNarration(v, m, state.Slides[state.Index]) })
				}
				if m.clipError != "" {
					label(c, m.clipError, 13, showWhite)
				}
			}
			ui.Div(c, layout.Grow(1))
			label(c, c.Now().Format("15:04"), 13, showWhite)
			button(i18n.T("slides.show.endShow"), state.End)
			s.drawPPTInkTools(c, show)
		}, layout.H(46), layout.Gap(18), layout.PadVH(0, 18), layout.Middle())
		width := c.Size().W
		ui.Row(c, func() {
			current := ui.Div(c, layout.W((width-54)*.63), layout.Grow(1))
			current.Paint(func(l *paint.List, r geom.Rect) {
				show.media.pageRect = r
				bounds, _ := fitShow(r, v.p)
				l.Shadows(bounds, geom.Rad(0), []paint.Shadow{{Y: 8, Blur: 30, Color: color.NRGBA{A: 128}}})
				paintShowFrame(l, v, state, bounds)
			})
			s.handlePPTInk(c, v, show, current.Rect(), true)
			if buttonHit(c, current, i18n.T("slides.show.nextPage"), false, showDark).Clicked && show.ink.tool == "" {
				state.Next()
				widget.Changed(c)
			}
			ui.Column(c, func() {
				label(c, i18n.T("slides.show.nextSlide"), 12, showWhite)
				next := ui.Div(c, layout.H((width-54)*.37*.5625)).Bg(showBlack)
				next.Paint(func(l *paint.List, r geom.Rect) {
					if p.Next >= 0 {
						bounds, scale := fitShow(r, v.p)
						slidepaint.Paint(l, state.Slides[p.Next], v.p, scale, slidepaint.Opt{Origin: geom.Pt(bounds.X, bounds.Y), Assets: v.images})
					} else {
						slidepaint.DrawText(l, slidepaint.TextSpan{Text: i18n.T("slides.show.endOfSlideShow"), Origin: geom.Pt(r.X+r.W/2-26, r.Y+r.H/2), Size: 13, Color: showWhite})
					}
				})
				label(c, i18n.T("slides.notes"), 12, showWhite)
				ui.Scroll(c, func() {
					value := p.Notes
					if value == "" {
						value = i18n.T("slides.show.noNotesOnThisSlide")
					}
					label(c, value, 15, showWhite)
				}, layout.Grow(1), layout.Pad(14)).Label(i18n.T("slides.show.slideShowNotes"))
			}, layout.Grow(1), layout.MinW(0), layout.Gap(10))
		}, layout.Grow(1), layout.MinH(0), layout.Gap(18), layout.Pad(18))
		ui.Row(c, func() {
			button(i18n.T("slides.show.previousSlide"), state.Prev)
			label(c, fmt.Sprintf(i18n.T("slides.show.slide"), p.Page, p.Total), 13, showWhite)
			button(i18n.T("slides.show.nextSlide"), state.Next)
			box := ui.Row(c, func() { label(c, i18n.T("slides.show.allSlides"), 13, showWhite) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Bg(showButton).Radius(6)
			if buttonHit(c, box, i18n.T("slides.show.allSlides"), false, showDark).Clicked {
				var items []widget.MenuItem
				for i, slide := range state.Slides {
					if !slide.Hidden {
						items = append(items, widget.MenuItem{Label: fmt.Sprintf(i18n.T("slides.show.slide2"), i+1), Run: func() { state.Jump(i); widget.Changed(c) }})
					}
				}
				r := box.Rect()
				widget.OpenMenu(c, i18n.T("slides.show.allSlides"), items, geom.Pt(r.X, r.Y))
			}
		}, layout.H(52), layout.Center(), layout.Middle(), layout.Gap(10))
	}, layout.Fill()).Bg(showDark)
}
