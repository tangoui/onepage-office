package shell

import (
	"fmt"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) registerPPTRibbonCommands(add func(command.Command)) {
	s.registerPPTWPS(add)
	register := func(id, label string, enabled func(*pptDocument) bool, run func(*pptDocument)) {
		add(command.Command{ID: id, Label: label, Enabled: func() bool {
			v := s.activePPT()
			return v != nil && v.current() != nil && enabled(v)
		}, Run: func(string) { run(s.activePPT()) }})
	}
	anySlide := func(*pptDocument) bool { return true }
	register("p:slide:duplicate", i18n.T("slides.thumbs.duplicateSlide"), func(v *pptDocument) bool { return !v.poster }, func(v *pptDocument) {
		if v.duplicateSlide() {
			v.changed(s.ws.Active())
		}
	})
	register("p:select:all", i18n.T("slides.ribbon.selectAll"), func(v *pptDocument) bool { return len(v.view().Shapes()) > 0 }, func(v *pptDocument) {
		v.viewMode = 0
		v.edit = nil
		v.view().SelectAll()
	})
	register("p:find", i18n.T("ribbon.toolbar.find"), anySlide, func(v *pptDocument) {
		v.viewMode = 0
		v.search.open, v.search.missing = true, false
	})
	register("p:view:fit", i18n.T("slides.ribbon.fitWindow"), anySlide, func(v *pptDocument) {
		v.fitWidth, v.stageScroll = false, 0
		s.ws.SetZoom(s.ws.Active().ID, 100)
	})
}

type pptSearchState struct {
	open, missing bool
	lastQuery     string
	lastSlide     *pptx.Slide
	lastShape     int
	queryState    *ui.Signal[string]
}

func (d *pptSearchState) querySignal() *ui.Signal[string] {
	return formSignal(&d.queryState)
}

func (v *pptDocument) findSlideText() bool {
	query := strings.ToLower(strings.TrimSpace(v.search.querySignal().Peek()))
	if query == "" {
		return false
	}
	type match struct{ slide, shape int }
	var matches []match
	last := -1
	for offset := range v.p.Slides {
		index := (v.index + offset) % len(v.p.Slides)
		slide := v.p.Slides[index]
		for _, item := range slide.Shapes {
			shape, ok := item.(*pptx.SpShape)
			if !ok || shape.Text == nil {
				continue
			}
			for _, para := range shape.Text.Paras {
				var text strings.Builder
				for _, run := range para.Runs {
					if run.Kind == "br" {
						text.WriteByte('\n')
					}
					text.WriteString(run.Text)
				}
				if strings.Contains(strings.ToLower(text.String()), query) {
					if query == v.search.lastQuery && slide == v.search.lastSlide && shape.ID == v.search.lastShape {
						last = len(matches)
					}
					matches = append(matches, match{index, shape.ID})
					break
				}
			}
		}
	}
	if len(matches) == 0 {
		return false
	}
	m := matches[(last+1)%len(matches)]
	v.goTo(m.slide, false)
	v.edit = nil
	for v.view().ExitGroup() {
	}
	v.view().Selected = []int{m.shape}
	v.search.lastQuery, v.search.lastSlide, v.search.lastShape = query, v.current(), m.shape
	return true
}

func (s *Shell) drawPPTSearch(c *ui.Context, v *pptDocument) {
	d := &v.search
	if !d.open {
		return
	}
	query := i18n.T("ribbon.toolbar.find")
	widget.Dialog(c, &widget.DialogSpec{Title: query, Width: 380, OK: i18n.T("ribbon.toolbar.next"),
		Body: func(c *ui.Context, _ int) {
			if ui.Input(c, d.querySignal()).A11yLabel(query).Changed() {
				d.missing = false
			}
			if d.missing {
				label(c, i18n.T("slides.ribbon.noTextMatch"), 12, s.palette().Ink2)
			}
		}, OnOK: func() bool {
			d.missing = !v.findSlideText()
			return !d.missing
		}}, &d.open)
}

func (s *Shell) openPPTRibbonMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePPT()
	tab := s.ws.Active()
	timeLabel := func(ms int) string { return fmt.Sprintf(i18n.T("slides.anim.s"), float64(ms)/1000) }
	var items []widget.MenuItem
	switch {
	case tab.RibbonTab == "ribbon.tab.transitions" && title == i18n.T("ribbon.toolbar.preview"):
		items = []widget.MenuItem{
			s.pptMenuCommand(c, "slides.dropdown.previewTransition", "play", "p:tprev"),
			{Label: i18n.T("slides.dropdown.autoPreview"), Checked: !v.anim.noTransitionPreview,
				Run: func() { v.anim.noTransitionPreview = !v.anim.noTransitionPreview }},
		}
	case tab.RibbonTab == "ribbon.tab.animations" && title == i18n.T("ribbon.toolbar.previewEffect"):
		items = []widget.MenuItem{
			s.pptMenuCommand(c, "ribbon.toolbar.previewEffect", "play", "p:aprev"),
			{Label: i18n.T("slides.dropdown.autoPreview"), Checked: !v.anim.noAnimationPreview,
				Run: func() { v.anim.noAnimationPreview = !v.anim.noAnimationPreview }},
		}
	case tab.RibbonTab == "ribbon.tab.animations" && title == i18n.T("ribbon.toolbar.removeAnimation"):
		items = s.pptDeleteAnimationMenu(c, v)
	case title == i18n.T("slides.parity.transitionSpeed"):
		items = s.pptTransitionSpeedItems(v)
	case tab.RibbonTab == "ribbon.tab.slideShow" && title == i18n.T("ribbon.toolbar.setUpSlideShow"):
		timings := v.p.UseShowTimings()
		setTimings := func(use bool) func() {
			return func() {
				if timings == use {
					return
				}
				if err := v.p.SetUseShowTimings(use); err != nil {
					widget.Toast(err.Error())
					return
				}
				tab.Dirty = true
			}
		}
		items = []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.show.manual"), Checked: !timings, Run: setTimings(false)},
			{Label: i18n.T("slides.dropdown.show.auto"), Checked: timings, Run: setTimings(true)},
			{Separator: true},
			s.pptMenuCommand(c, "ribbon.toolbar.setUpSlideShow", "gear", "p:showset"),
		}
	case tab.RibbonTab == "ribbon.tab.slideShow" && title == i18n.T("ribbon.toolbar.rehearseTimings"):
		items = []widget.MenuItem{
			s.pptMenuCommand(c, "slides.dropdown.show.rehearseAll", "timer", "p:rehearse:start"),
			{Label: i18n.T("slides.dropdown.show.rehearseCurrent"), Icon: "timer", Run: func() {
				s.startPPTShowSequence(v, []*pptx.Slide{v.current()}, 0, true, pptShowRehearsal)
			}},
		}
	case tab.RibbonTab == "ribbon.tab.slideShow" && title == i18n.T("slides.dropdown.show.capture"):
		asset, found := v.pptLastRecording()
		items = []widget.MenuItem{
			{Label: i18n.T("slides.dropdown.show.viewRecording"), Icon: "play", Disabled: !found || s.pptSave.attachments.open == nil,
				Run: func() {
					if err := s.pptSave.attachments.openCopy("recording.mp4", asset.Data()); err != nil {
						s.pdfDialogError(err)
					}
				}},
			s.pptMenuCommand(c, "slides.dropdown.show.startRecording", "ppt-record-screen", "p:record:screen"),
		}
	case tab.RibbonTab == "ribbon.tab.slideShow" && title == i18n.T("slides.dropdown.show.speakerNotes"):
		items = []widget.MenuItem{{Label: title, Checked: !v.hideNotes && v.viewMode == 0, Run: func() {
			if v.viewMode != 0 {
				v.viewMode, v.hideNotes = 0, false
			} else {
				v.hideNotes = !v.hideNotes
			}
		}}}
	case tab.RibbonTab == "ribbon.tab.review":
		items = s.pptReviewDropdown(c, v, title)
	case title == i18n.T("slides.parity.showOn"):
		items = s.pptDisplayItems(v)
	case title == i18n.T("slides.parity.arrangeWindows"):
		for _, mode := range []string{"horizontal", "vertical", "cascade"} {
			items = append(items, widget.MenuItem{Label: i18n.T("slides.dropdown.window." + mode),
				Disabled: s.pptWindows.arrangePPT == nil, Run: func() { s.pptWindows.arrangePPT(tab, mode) }})
		}
		items = append(items, widget.MenuItem{Separator: true},
			widget.MenuItem{Label: i18n.T("slides.dropdown.window.automatic"),
				Disabled: s.pptWindows.arrange == nil, Run: func() { s.pptWindows.arrange(tab) }})
	case title == i18n.T("ribbon.toolbar.zoom"):
		for _, value := range []int{25, 50, 75, 100} {
			items = append(items, widget.MenuItem{Label: fmt.Sprintf("%d%%", value), Run: func() {
				s.ws.SetZoom(tab.ID, value)
			}})
		}
	case tab.RibbonTab == "ribbon.tab.transitions" && title == i18n.T("slides.ribbon.autoAdvance"):
		slide := v.current()
		current, automatic := slide.AdvanceTime()
		items = append(items, widget.MenuItem{Label: i18n.T("slides.ribbon.manualAdvance"), Checked: !automatic, Run: func() {
			if automatic {
				v.view().Checkpoint()
				slide.Transition.AdvanceMs = nil
				slide.Touch()
				v.changed(tab)
			}
		}})
		for _, ms := range []int{1000, 3000, 5000, 10000, 30000, 60000} {
			duration := time.Duration(ms) * time.Millisecond
			items = append(items, widget.MenuItem{Label: timeLabel(ms), Checked: automatic && current == duration, Run: func() {
				v.view().Checkpoint()
				slide.SetAdvanceTime(duration)
				v.changed(tab)
			}})
		}
	case tab.RibbonTab == "ribbon.tab.animations" && (title == i18n.T("slides.anim.addEffect2") ||
		title == i18n.T("slides.anim.home") || title == i18n.T("slides.ribbon.duration") ||
		title == i18n.T("slides.ribbon.animationDelay") || title == i18n.T("slides.parity.textAnimation")):
		if title == i18n.T("slides.anim.addEffect2") {
			return s.openPPTAnimationMenu(c, r, title)
		}
		effects := v.animation()
		i := v.selectedAnimation(title == i18n.T("slides.parity.textAnimation"))
		if i < 0 {
			return false
		}
		edit := func(change func(*pptx.Effect)) func() {
			return func() {
				if v.changeEffect(i, change) {
					v.anim.at = i
					v.changed(tab)
				}
			}
		}
		effect := effects[i]
		switch title {
		case i18n.T("slides.parity.textAnimation"):
			for _, mode := range []struct {
				build pptx.TextBuild
				label string
			}{{"", "allText"}, {pptx.TextByParagraph, "byParagraph"}, {pptx.TextByWord, "byWord"}} {
				items = append(items, widget.MenuItem{Label: i18n.T("slides.parity." + mode.label),
					Checked: effect.TextBuild == mode.build, Run: edit(func(e *pptx.Effect) { e.TextBuild = mode.build })})
			}

			items = append(items, widget.MenuItem{Separator: true},
				widget.MenuItem{Label: i18n.T("slides.dropdown.animation.moreText"), Run: func() {
					v.openPPTTextEffectOptions(i, effect)
				}},
				widget.MenuItem{Label: i18n.T("slides.parity.byLetter"), Checked: effect.TextBuild == pptx.TextByLetter,
					Run: edit(func(e *pptx.Effect) { e.TextBuild = pptx.TextByLetter })})
		case i18n.T("slides.anim.home"):
			for _, trigger := range []string{"onClick", "withPrev", "afterPrev"} {
				items = append(items, widget.MenuItem{Label: pptTriggerName(trigger), Checked: pptTriggerName(effect.Trigger) == pptTriggerName(trigger), Run: edit(func(e *pptx.Effect) { e.Trigger = trigger })})
			}
		case i18n.T("slides.ribbon.duration"):
			for _, ms := range []int{300, 500, 800, 1200, 2000} {
				items = append(items, widget.MenuItem{Label: timeLabel(ms), Checked: ms == effect.DurMs, Run: edit(func(e *pptx.Effect) { e.DurMs = ms })})
			}
		case i18n.T("slides.ribbon.animationDelay"):
			for _, ms := range []int{0, 500, 1000, 2000, 5000} {
				items = append(items, widget.MenuItem{Label: timeLabel(ms), Checked: ms == effect.DelayMs, Run: edit(func(e *pptx.Effect) { e.DelayMs = ms })})
			}
		}
	}
	if len(items) == 0 {
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) pptMenuCommand(c *ui.Context, key, icon, command string) widget.MenuItem {
	enabled, checked, _ := s.reg.State(command)
	return widget.MenuItem{Label: i18n.T(key), Icon: icon, Disabled: !enabled, Checked: checked,
		Run: func() { s.run(c, command) }}
}
