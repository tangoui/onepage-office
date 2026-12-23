package shell

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/slideview"
	"onepage-office/internal/ui/widget"
)

var pptTransitions = i18n.ByLocale(func() map[string]string {
	return map[string]string{i18n.T("ribbon.toolbar.none"): "", i18n.T("ribbon.toolbar.fade"): "fade", i18n.T("ribbon.toolbar.push"): "push", i18n.T("ribbon.toolbar.wipe"): "wipe", i18n.T("ribbon.toolbar.zoom2"): "zoom"}
})

type pptAnimationState struct {
	showPresenter       bool
	noTransitionPreview bool
	noAnimationPreview  bool
	options             pptAnimationOptions
	showMode, display   string
	pane                bool
	settings            pptShowSettingsDialog
	at                  int
	preview             slideview.Preview
	transition          time.Time
	dragFrom            int
	dragStart           float32
	dragging            bool
}

type pptShowSettingsDialog struct {
	open bool
	form *ui.Signal[pptShowSettingsDialogFormValues]
}

type pptShowSettingsDialogFormValues struct {
	mode      string
	loop      bool
	display   string
	presenter bool
}

func (d *pptShowSettingsDialog) modeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pptShowSettingsDialogFormValues) *string { return &v.mode })
}

func (d *pptShowSettingsDialog) loopSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pptShowSettingsDialogFormValues) *bool { return &v.loop })
}

func (d *pptShowSettingsDialog) displaySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pptShowSettingsDialogFormValues) *string { return &v.display })
}

func (d *pptShowSettingsDialog) presenterSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *pptShowSettingsDialogFormValues) *bool { return &v.presenter })
}

func (s *Shell) registerPPTAnimation(add func(command.Command)) {
	register := func(id, label string, run func(*pptDocument)) {
		add(command.Command{ID: "p:" + id, Label: label, Enabled: func() bool { return s.activePPT() != nil },
			Run: func(string) {
				v := s.activePPT()
				if v != nil && v.current() != nil {
					run(v)
				}
			},
			Checked: func() bool { v := s.activePPT(); return v != nil && id == "apane" && v.anim.pane }})
	}
	register("apane", i18n.T("ribbon.toolbar.animationPane"), func(v *pptDocument) { v.anim.pane = !v.anim.pane })
	register("aprev", i18n.T("ribbon.toolbar.previewEffect"), func(v *pptDocument) { v.previewAnimation() })
	register("tprev", i18n.T("slides.anim.previewTransition"), func(v *pptDocument) { v.anim.transition = time.Now() })
	register("anim", i18n.T("slides.anim.animationEffect"), func(v *pptDocument) { v.anim.pane = true })
	register("trans", i18n.T("slides.anim.transitionEffect"), func(v *pptDocument) { v.anim.transition = time.Now() })
	register("adel", i18n.T("ribbon.toolbar.removeAnimation"), func(v *pptDocument) {
		if v.removeAnimation() {
			v.changed(s.ws.Active())
		}
	})
	register("transall", i18n.T("ribbon.toolbar.applyToAll"), func(v *pptDocument) {
		v.recordDeck()
		for _, slide := range v.p.Slides {
			if err := slide.CopyTransitionEffect(v.current()); err != nil {
				widget.Toast(i18n.T("slides.anim.couldnTApplyTransitionSettings") + err.Error())
				break
			}
		}
		v.changed(s.ws.Active())
	})
	register("play", i18n.T("ribbon.toolbar.fromBeginning"), func(v *pptDocument) { s.startPPTShow(v, 0, false) })
	register("playcur", i18n.T("ribbon.toolbar.fromCurrentSlide"), func(v *pptDocument) { s.startPPTShow(v, v.index, false) })
	register("speaker", i18n.T("ribbon.toolbar.presenterView"), func(v *pptDocument) { s.startPPTShow(v, v.index, true) })
	register("showset", i18n.T("ribbon.toolbar.setUpSlideShow"), func(v *pptDocument) {
		mode := v.anim.showMode
		if mode == "" {
			mode = "speaker"
		}
		v.anim.settings = pptShowSettingsDialog{open: true, form: ui.NewSignal(pptShowSettingsDialogFormValues{mode: mode, display: v.anim.display, loop: v.flags["ploop"], presenter: v.anim.showPresenter})}
	})
	s.registerPPTMedia(register)
	for title, value := range pptTransitions() {
		register("trans:"+title, title, func(v *pptDocument) {
			v.view().Checkpoint()
			if value == "" {
				if t := v.current().Transition; t != nil && (t.AdvanceMs != nil || t.Sound != nil) {
					t.Kind, t.Direction = "", ""
				} else {
					v.current().Transition = nil
				}
			} else {
				if v.current().Transition == nil {
					v.current().Transition = &pptx.Transition{DurMs: 700}
				}
				v.current().Transition.Kind = value
			}
			v.current().Touch()
			v.changed(s.ws.Active())
			v.autoPreviewTransition()
		})
	}
	for _, item := range slideview.Effects() {
		register("anim:"+item.Label, item.Label, func(v *pptDocument) {
			if v.setAnimation(item) {
				v.changed(s.ws.Active())
				v.autoPreviewAnimation()
			}
		})
	}
}

func (v *pptDocument) animation() []pptx.Effect {
	if slide := v.current(); slide != nil && slide.Timing != nil {
		return slide.Timing.Effects
	}
	return nil
}

func (v *pptDocument) selectedAnimation(textOnly bool) int {
	effects := v.animation()
	selected := func(e pptx.Effect) bool {
		if !slices.Contains(v.view().Selected, e.Shape) {
			return false
		}
		if !textOnly {
			return true
		}
		shape, _ := v.view().Shape(e.Shape).(*pptx.SpShape)
		return shape != nil && shape.Text != nil && len(shape.Text.Paras) > 0 && (e.Kind == "entr" || e.Kind == "exit")
	}
	if i := v.anim.at; i >= 0 && i < len(effects) && selected(effects[i]) {
		return i
	}
	return slices.IndexFunc(effects, selected)
}

func (v *pptDocument) setAnimation(item slideview.Effect) bool {
	view := v.view()
	if len(view.Selected) == 0 {
		widget.Toast(i18n.T("slides.anim.selectAnObjectOnTheSlideThenChoose"))
		return false
	}
	view.Checkpoint()
	slide := v.current()
	if slide.Timing == nil {
		slide.Timing = &pptx.Timing{}
	}
	for _, id := range view.Selected {
		effects := slide.Timing.Effects
		index := slices.IndexFunc(effects, func(e pptx.Effect) bool { return e.Shape == id && e.Kind == item.Kind })
		if index >= 0 {
			effects[index].Preset = item.Preset
			v.anim.at = index
		} else {
			v.anim.at = len(effects)
			slide.Timing.Effects = append(effects, pptx.Effect{Shape: id, Kind: item.Kind, Preset: item.Preset, Trigger: "onClick", DurMs: 500})
		}
	}
	slide.Touch()
	return true
}
func (v *pptDocument) removeAnimation() bool {
	if len(v.animation()) == 0 {
		return false
	}
	view := v.view()
	if len(view.Selected) == 0 {
		return false
	}
	n := len(v.animation())
	view.Checkpoint()
	v.current().Timing.Effects = slices.DeleteFunc(v.animation(), func(e pptx.Effect) bool { return slices.Contains(view.Selected, e.Shape) })
	v.anim.at = max(0, min(v.anim.at, len(v.animation())-1))
	v.current().Touch()
	return n != len(v.animation())
}
func (v *pptDocument) previewAnimation() {
	if len(v.animation()) == 0 {
		widget.Toast(i18n.T("slides.anim.noAnimationsOnThisSlide"))
		return
	}
	v.anim.preview = slideview.NewPreview(v.current(), time.Now().Add(120*time.Millisecond))
}
func (v *pptDocument) moveAnimation(from, to int) bool {
	effects := v.animation()
	if from == to || min(from, to) < 0 || max(from, to) >= len(effects) {
		return false
	}
	v.view().Checkpoint()
	e := effects[from]
	effects = slices.Delete(effects, from, from+1)
	v.current().Timing.Effects = slices.Insert(effects, to, e)
	v.anim.at = to
	v.current().Touch()
	return true
}
func (v *pptDocument) changeEffect(i int, change func(*pptx.Effect)) bool {
	if i < 0 || i >= len(v.animation()) {
		return false
	}
	v.view().Checkpoint()
	change(&v.current().Timing.Effects[i])
	v.current().Touch()
	return true
}

func (s *Shell) drawPPTAnimation(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	formSignal(&v.selectionRevision).Get(c)
	p := s.palette()
	effects := v.animation()
	var rows []geom.Rect
	button := func(label, icon string, enabled bool, run func(geom.Rect)) {
		item := ui.Row(c, func() {
			if icon != "" {
				s.symbol(c, icon, 14, p.Ink2)
			}
			if label != "" {
				ui.Text(c, label).Color(p.Ink2).Size(12)
			}
		},
			layout.H(26), layout.PadVH(0, 7), layout.Gap(4), layout.Middle()).Bg(p.Panel).Radius(5).Border(1, p.Line)
		if buttonHit(c, item, label, !enabled, p.Hover).Clicked {
			run(item.Rect())
			widget.Changed(c)
		}
	}
	mark := func() { v.changed(tab); widget.Changed(c) }
	ui.Column(c, func() {
		ui.Row(c, func() {
			label(c, i18n.T("ribbon.toolbar.animationPane"), 13, p.Ink).Layout(layout.Grow(1))
			button(i18n.T("shell.commands.close"), "x", true, func(geom.Rect) { v.anim.pane = false })
		}, layout.H(43), layout.Middle(), layout.PadVH(0, 10))
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			button(i18n.T("slides.anim.play"), "play", true, func(geom.Rect) { v.previewAnimation() })
			button(i18n.T("slides.anim.addEffect"), "", len(v.view().Selected) > 0, func(r geom.Rect) { s.openPPTAnimationMenu(c, r, i18n.T("slides.anim.addEffect2")) })
		}, layout.H(42), layout.Gap(6), layout.PadVH(0, 10), layout.Middle())
		ui.Div(c, layout.H(1)).Bg(p.Hair)
		ui.Scroll(c, func() {
			if len(effects) == 0 {
				label(c, i18n.T("slides.anim.noAnimationsOnThisSlideYetSelectAn"), 12, p.Ink3)
			}
			for i, e := range effects {
				name := pptShapeName(v.view().Shape(e.Shape))
				sub := slideview.EffectLabel(e) + " · " + pptTriggerName(e.Trigger)
				row := ui.Row(c, func() {
					label(c, strconv.Itoa(i+1), 11, p.Ink3).Layout(layout.W(18))
					ink := p.OK
					if e.Kind == "exit" {
						ink = p.Err
					} else if e.Kind == "emph" {
						ink = p.Warn
					}
					label(c, "★", 11, ink)
					ui.Column(c, func() {
						label(c, name, 12.5, p.Ink2).Ellipsis()
						label(c, sub, 11, p.Ink3).Ellipsis()
					}, layout.Grow(1), layout.MinW(0), layout.Gap(2))
					ui.Div(c, layout.Size(min(46, float32(e.DurMs)*.06), 6)).Bg(p.PPT).Opacity(.55).Radius(3)
				}, layout.H(41), layout.PadVH(0, 7), layout.Gap(6), layout.Middle()).Radius(6)
				if i == v.anim.at && slices.Contains(v.view().Selected, e.Shape) {
					row.Bg(p.KindSoft(tab.Kind))
				}
				if buttonHit(c, row, fmt.Sprintf("%d %s", i+1, name), false, p.Hover).Clicked {
					v.view().Selected = []int{e.Shape}
					v.anim.at = i
					v.edit = nil
					widget.Changed(c)
				}
				rows = append(rows, row.Rect())
			}
		}, layout.Grow(1), layout.Pad(6))
		if i := v.anim.at; i >= 0 && i < len(effects) && slices.Contains(v.view().Selected, effects[i].Shape) {
			effect := effects[i]
			ui.Div(c, layout.H(1)).Bg(p.Line)
			opts := func(name, value string, items []widget.MenuItem) {
				ui.Row(c, func() {
					label(c, name, 12, p.Ink2).Layout(layout.W(52))
					button(value, "", true, func(r geom.Rect) { widget.OpenMenu(c, name, items, geom.Pt(r.X, r.Y+r.H+2)) })
				}, layout.H(28), layout.Middle())
			}
			ui.Column(c, func() {
				var effectsMenu []widget.MenuItem
				for _, option := range slideview.Effects() {
					effectsMenu = append(effectsMenu, widget.MenuItem{Label: option.Label, Run: func() {
						v.changeEffect(i, func(e *pptx.Effect) { e.Kind, e.Preset = option.Kind, option.Preset })
						mark()
					}})
				}
				opts(i18n.T("word.commands.effects"), slideview.EffectLabel(effect), effectsMenu)
				var trigger []widget.MenuItem
				for _, id := range []string{"onClick", "withPrev", "afterPrev"} {
					trigger = append(trigger, widget.MenuItem{Label: pptTriggerName(id),
						Run: func() { v.changeEffect(i, func(e *pptx.Effect) { e.Trigger = id }); mark() }})
				}
				opts(i18n.T("slides.anim.home"), pptTriggerName(effect.Trigger), trigger)
				var duration []widget.MenuItem
				for _, ms := range []int{300, 500, 800, 1200} {
					duration = append(duration, widget.MenuItem{Label: fmt.Sprintf(i18n.T("slides.anim.s"), float64(ms)/1000), Run: func() { v.changeEffect(i, func(e *pptx.Effect) { e.DurMs = ms }); mark() }})
				}
				opts(i18n.T("slides.anim.speed"), fmt.Sprintf(i18n.T("slides.anim.s"), float64(effect.DurMs)/1000), duration)
				ui.Row(c, func() {
					button(i18n.T("ribbon.toolbar.moveUp"), "up", i > 0, func(geom.Rect) {
						if v.moveAnimation(i, i-1) {
							mark()
						}
					})
					button(i18n.T("ribbon.toolbar.moveDown"), "down", i < len(effects)-1, func(geom.Rect) {
						if v.moveAnimation(i, i+1) {
							mark()
						}
					})
					button(i18n.T("ribbon.toolbar.delete"), "trash", true, func(geom.Rect) {
						v.view().Checkpoint()
						v.current().Timing.Effects = slices.Delete(v.animation(), i, i+1)
						v.current().Touch()
						mark()
					})
				}, layout.Gap(6))
			}, layout.Pad(10), layout.Gap(5))
		}
	}, layout.W(260), layout.Shrink(0), layout.MinH(0)).Bg(p.Panel)
	for _, ev := range c.PointerEvents() {
		switch ev.Kind {
		case input.Press:
			if ev.Button == input.ButtonLeft {
				i := slices.IndexFunc(rows, func(r geom.Rect) bool { return r.Contains(ev.Pos) })
				if i >= 0 {
					v.anim.dragFrom, v.anim.dragStart, v.anim.dragging = i, ev.Pos.Y, true
				}
			}
		case input.Release:
			if v.anim.dragging && math.Abs(float64(ev.Pos.Y-v.anim.dragStart)) >= 6 {
				to := slices.IndexFunc(rows, func(r geom.Rect) bool { return r.Contains(ev.Pos) })
				if v.moveAnimation(v.anim.dragFrom, to) {
					mark()
				}
			}
			v.anim.dragging = false
		}
	}
}

func pptTriggerName(id string) string {
	switch id {
	case "withPrev":
		return i18n.T("slides.anim.withPrevious")
	case "afterPrev":
		return i18n.T("slides.anim.afterPrevious")
	}
	return i18n.T("slides.anim.onClick")
}
func pptShapeName(s pptx.Shape) string {
	switch s := s.(type) {
	case *pptx.SpShape:
		chars := []rune(strings.ReplaceAll(s.Text.PlainText(), "\n", " "))
		if len(chars) > 0 {
			return i18n.T("slides.anim.textBox") + string(chars[:min(12, len(chars))])
		}
		return s.Name
	case *pptx.Pic:
		return i18n.T("ribbon.toolbar.pictures")
	case *pptx.GraphicFrame:
		if s.Table != nil {
			return i18n.T("ribbon.toolbar.table")
		}
		return i18n.T("ribbon.toolbar.chart")
	case *pptx.Group:
		return i18n.T("slides.anim.group")
	}
	return i18n.T("slides.anim.object")
}

func (s *Shell) openPPTAnimationMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePPT()
	var items []widget.MenuItem
	switch title {
	case i18n.T("slides.anim.addEffect2"), i18n.T("word.commands.moreStyles"):
		for _, category := range []struct{ id, label string }{{"entr", i18n.T("slides.anim.entrance")}, {"emph", i18n.T("slides.anim.emphasis")}, {"exit", i18n.T("slides.anim.exit")}} {
			items = append(items, widget.MenuItem{Label: category.label, Header: true})
			for _, e := range slideview.Effects() {
				if e.Kind == category.id {
					items = append(items, widget.MenuItem{Label: e.Label, Run: func() { s.run(c, "p:anim:"+e.Label) }})
				}
			}
		}
	case i18n.T("ribbon.toolbar.effectOptions"), i18n.T("slides.ribbon.duration"):
		transition := v.current().Transition
		if transition == nil || transition.Kind == "" {
			widget.Toast(i18n.T("slides.ribbon.selectTransition"))
			return true
		}
		update := func(change func(*pptx.Transition)) func() {
			return func() {
				v.view().Checkpoint()
				change(v.current().Transition)
				v.current().Touch()
				v.changed(s.ws.Active())
				v.autoPreviewTransition()
				widget.Changed(c)
			}
		}
		if title == i18n.T("ribbon.toolbar.effectOptions") {
			for _, item := range []struct{ label, id string }{{i18n.T("slides.anim.fromRight"), "l"}, {i18n.T("slides.anim.fromLeft"), "r"}, {i18n.T("slides.anim.fromBottom"), "u"}, {i18n.T("slides.anim.fromTop"), "d"}} {
				items = append(items, widget.MenuItem{Label: item.label, Checked: item.id == transition.Direction, Run: update(func(t *pptx.Transition) { t.Direction = item.id })})
			}
		} else {
			for _, ms := range []int{300, 500, 700, 1200, 2000} {
				items = append(items, widget.MenuItem{Label: fmt.Sprintf(i18n.T("slides.anim.s"), float64(ms)/1000), Checked: ms == transition.DurMs, Run: update(func(t *pptx.Transition) { t.DurMs = ms })})
			}
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func (s *Shell) drawPPTShowSettings(c *ui.Context, v *pptDocument) {
	d := &v.anim.settings
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.anim.setUpSlideShow"), Width: 440, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		label(c, i18n.T("slides.anim.showType"), 13, p.Ink)
		ui.RadioGroup(c, d.modeSignal(), []ui.Option{
			{Label: i18n.T("slides.anim.presentedByASpeakerFullScreen"), Value: "speaker"},
			{Label: i18n.T("slides.anim.browsedAtAKioskLoopContinuously"), Value: "kiosk"},
		}).Changed()
		label(c, i18n.T("slides.anim.showOptions"), 13, p.Ink)
		ui.Checkbox(c, i18n.T("slides.anim.loopContinuouslyUntilEsc"), d.loopSignal()).Changed()
		label(c, i18n.T("slides.anim.multipleMonitors"), 13, p.Ink)
		options := []ui.Option{{Label: i18n.T("slides.anim.primaryMonitor"), Value: ""}}
		if s.pptDisplays != nil {
			for i, display := range s.pptDisplays() {
				if i > 0 {
					name := display.Name
					if name == "" {
						name = fmt.Sprintf(i18n.T("slides.anim.monitor"), i+1)
					}
					options = append(options, ui.Option{Label: name, Value: display.ID})
				}
			}
		}
		ui.Select(c, d.displaySignal(), options).A11yLabel(i18n.T("slides.anim.monitorSelection")).Changed()
		ui.Checkbox(c, i18n.T("slides.anim.usePresenterView"), d.presenterSignal()).Changed()
	}, OnOK: func() bool {
		v.anim.showMode, v.anim.display, v.anim.showPresenter = d.modeSignal().Peek(), d.displaySignal().Peek(), d.presenterSignal().Peek()
		v.flags["ploop"] = d.loopSignal().Peek()
		return true
	}}, &d.open)
}

func drawAnimationBadges(l *paint.List, r geom.Rect, scale float32, v *pptDocument) {
	ink := color.NRGBA{R: 78, G: 89, B: 105, A: 255}
	for i, e := range v.animation() {
		b := objectBounds(v.current().Shapes, e.Shape, scale, v.p, v.current())
		tag := geom.R(r.X+b.X-17, r.Y+b.Y, 15, 15)
		l.Fill(tag, geom.Rad(2), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		l.Stroke(tag, geom.Rad(2), 1, ink)
		slidepaint.DrawText(l, slidepaint.TextSpan{Text: fmt.Sprint(i + 1), Origin: geom.Pt(tag.X+4, tag.Y+11), Size: 10, Color: ink})
	}
}

func (v *pptDocument) autoPreviewTransition() {
	if !v.anim.noTransitionPreview {
		v.anim.transition = time.Now()
	}
}
