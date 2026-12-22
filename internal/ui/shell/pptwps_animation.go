package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) pptWPSDropdownEnabled(title string) bool {
	v := s.activePPT()
	return v != nil && v.current() != nil &&
		(title == i18n.T("slides.parity.transitionSpeed") || title == i18n.T("slides.parity.showOn"))
}

func (s *Shell) drawPPTGalleryMore(c *ui.Context, box *ui.Box, it ribbon.Item) bool {
	var key string
	switch it.Action {
	case "p:theme":
		key = "slides.parity.themeGallery"
	case "p:trans":
		key = "slides.parity.transitionGallery"
	case "p:anim":
		key = "slides.parity.effectGallery"
	default:
		return false
	}
	title := i18n.T(key)
	hit := buttonHit(c, box, title, false, s.palette().Hover)
	s.controlTip(c, box, hit, title, "", "")
	if s.ribbonKeyControl(c, box, hit, true, false) {
		r := box.Rect()
		if it.Action == "p:anim" {
			s.openPPTAnimationMenu(c, r, i18n.T("slides.anim.addEffect2"))
		} else {
			items := make([]widget.MenuItem, 0, len(it.Gallery))
			for _, item := range it.Gallery {
				action := it.Action + ":" + item.Value
				items = append(items, widget.MenuItem{Label: item.Label, Run: func() { s.run(c, action) }})
			}
			widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
		}
	}
	return true
}

func (s *Shell) pptTransitionSpeedItems(v *pptDocument) []widget.MenuItem {
	tab := s.ws.Active()
	slide := v.current()
	var items []widget.MenuItem
	for _, speed := range []struct {
		key string
		ms  int
	}{{"fast", 250}, {"normalSpeed", 500}, {"slow", 1000}} {
		items = append(items, widget.MenuItem{
			Label: i18n.T("slides.parity." + speed.key), Checked: slide.Transition != nil && slide.Transition.DurMs == speed.ms,
			Disabled: slide.Transition == nil || slide.Transition.Kind == "",
			Run: func() {
				if slide.Transition == nil || slide.Transition.Kind == "" || slide.Transition.DurMs == speed.ms {
					return
				}
				v.viewFor(slide).Checkpoint()
				slide.Transition.DurMs = speed.ms
				slide.Touch()
				v.changed(tab)
				v.autoPreviewTransition()
			},
		})
	}
	return items
}

func (s *Shell) pptDisplayItems(v *pptDocument) []widget.MenuItem {
	items := []widget.MenuItem{{Label: i18n.T("slides.anim.primaryMonitor"), Checked: v.anim.display == "",
		Run: func() { v.anim.display = "" }}}
	if s.pptDisplays == nil {
		return items
	}
	for index, display := range s.pptDisplays() {
		name := display.Name
		if name == "" {
			name = fmt.Sprintf(i18n.T("slides.anim.monitor"), index+1)
		}
		items = append(items, widget.MenuItem{Label: name, Checked: display.ID == v.anim.display,
			Run: func() { v.anim.display = display.ID }})
	}
	return items
}

func (s *Shell) registerPPTWPSAnimation(add func(command.Command)) {
	add(command.Command{ID: "p:wps:smart-animation", Label: i18n.T("slides.parity.smartAnimation"),
		Enabled: func() bool {
			v := s.activePPT()
			return v != nil && v.current() != nil && len(v.view().Selected) > 0
		}, Run: func(string) {
			v := s.activePPT()
			restore := v.deckState()
			if count := v.current().AnimateObjects(v.view().Selected); count > 0 {
				v.finishPPTDeckEdit(s.ws.Active(), restore)
				v.autoPreviewAnimation()
			}
		}})
	source := func(v *pptDocument) int {
		if v == nil || v.current() == nil || len(v.view().Selected) != 1 {
			return 0
		}
		id := v.view().Selected[0]
		if slices.ContainsFunc(v.animation(), func(e pptx.Effect) bool { return e.Shape == id }) {
			return id
		}
		return 0
	}
	add(command.Command{ID: "p:wps:animation-painter", Label: i18n.T("slides.parity.animationPainter"), Enabled: func() bool {
		v := s.activePPT()
		return v != nil && (len(v.wps.animationBrush) > 0 || source(v) != 0)
	}, Checked: func() bool {
		v := s.activePPT()
		return v != nil && len(v.wps.animationBrush) > 0
	}, Run: func(string) {
		v := s.activePPT()
		if len(v.wps.animationBrush) > 0 {
			v.wps.animationBrush = nil
			return
		}
		id := source(v)
		for _, effect := range v.animation() {
			if effect.Shape == id {
				v.wps.animationBrush = append(v.wps.animationBrush, pptx.Effect{
					Kind: effect.Kind, Preset: effect.Preset, Trigger: effect.Trigger,
					DurMs: effect.DurMs, DelayMs: effect.DelayMs,
				})
			}
		}
	}})
}

func (v *pptDocument) applyPPTAnimationBrush(id int) bool {
	if id == 0 || len(v.wps.animationBrush) == 0 {
		return false
	}
	slide := v.current()
	v.view().Checkpoint()
	if slide.Timing == nil {
		slide.Timing = &pptx.Timing{}
	}
	slide.Timing.Effects = slices.DeleteFunc(slide.Timing.Effects, func(e pptx.Effect) bool { return e.Shape == id })
	for _, effect := range v.wps.animationBrush {
		effect.Shape = id
		slide.Timing.Effects = append(slide.Timing.Effects, effect)
	}
	v.wps.animationBrush = nil
	v.view().Selected = []int{id}
	v.anim.at = len(slide.Timing.Effects) - 1
	slide.Touch()
	return true
}

func (s *Shell) drawPPTCountdownSettings(c *ui.Context, v *pptDocument) {
	d := &v.wps
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.countdown"), Width: 420,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("slides.parity.countdownSeconds"), func() string { return d.value }, func(next string) { d.value = next })
			}, layout.Pad(16))
		}, OnOK: func() bool {
			value, err := strconv.Atoi(strings.TrimSpace(d.value))
			if err != nil || value < 0 || value > 99*60+59 {
				return false
			}
			d.countdownSeconds = value
			return true
		}}, &d.open)
}

func drawPPTCountdown(c *ui.Context, deadline time.Time) {
	if deadline.IsZero() {
		return
	}
	left := max(time.Duration(0), time.Until(deadline))
	seconds := int((left + time.Second - 1) / time.Second)
	if left > 0 {
		c.WakeAt(c.Now().Add(left - time.Duration(seconds-1)*time.Second))
	}
	ui.Row(c, func() {
		label(c, fmt.Sprintf("%02d:%02d", seconds/60, seconds%60), 17, showWhite)
	}, layout.Abs(layout.Unset, 14, 14, layout.Unset), layout.PadVH(4, 8)).Bg(showButton).Radius(4)
}
