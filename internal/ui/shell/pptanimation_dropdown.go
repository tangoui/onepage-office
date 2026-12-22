package shell

import (
	"slices"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pptAnimationOptions struct {
	deleteOpen, textOpen bool
	duration, delay      string
	effect               int
	slide                *pptx.Slide
	form                 *ui.Signal[pptAnimationOptionsFormValues]
}

type pptAnimationOptionsFormValues struct {
	build string
	scope string
}

func (d *pptAnimationOptions) buildSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pptAnimationOptionsFormValues) *string { return &v.build })
}

func (d *pptAnimationOptions) scopeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pptAnimationOptionsFormValues) *string { return &v.scope })
}

func (v *pptDocument) autoPreviewAnimation() {
	if !v.anim.noAnimationPreview {
		v.previewAnimation()
	}
}

func (s *Shell) pptDeleteAnimationMenu(c *ui.Context, v *pptDocument) []widget.MenuItem {
	var items []widget.MenuItem
	for _, scope := range []string{"object", "slide", "deck"} {
		items = append(items, widget.MenuItem{Label: i18n.T("slides.dropdown.animation." + scope),
			Disabled: !v.canDeletePPTAnimations(scope),
			Run:      func() { v.deletePPTAnimations(s.ws.Active(), scope); widget.Changed(c) }})
	}
	return append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T("slides.dropdown.animation.moreDelete"),
		Run: func() {
			v.anim.options = pptAnimationOptions{deleteOpen: true, form: ui.NewSignal(pptAnimationOptionsFormValues{scope: "slide"})}
		}})
}

func (v *pptDocument) canDeletePPTAnimations(scope string) bool {
	switch scope {
	case "object":
		return slices.ContainsFunc(v.animation(), func(e pptx.Effect) bool { return slices.Contains(v.view().Selected, e.Shape) })
	case "deck":
		return slices.ContainsFunc(v.p.Slides, func(slide *pptx.Slide) bool { return slide.Timing != nil })
	default:
		return v.current().Timing != nil
	}
}

func (v *pptDocument) deletePPTAnimations(tab *workspace.Doc, scope string) {
	if !v.canDeletePPTAnimations(scope) {
		return
	}
	if scope == "object" {
		if v.removeAnimation() {
			v.changed(tab)
		}
		return
	}
	restore := v.deckState()
	slides := []*pptx.Slide{v.current()}
	if scope == "deck" {
		slides = v.p.Slides
	}
	for _, slide := range slides {
		if slide.Timing != nil {
			slide.Timing = nil
			slide.Touch()
		}
	}
	v.anim.at = 0
	v.finishPPTDeckEdit(tab, restore)
}

func (v *pptDocument) openPPTTextEffectOptions(index int, effect pptx.Effect) {
	v.anim.options = pptAnimationOptions{textOpen: true, slide: v.current(), effect: index, duration: strconv.Itoa(effect.DurMs), delay: strconv.Itoa(effect.DelayMs), form: ui.NewSignal(pptAnimationOptionsFormValues{build: string(effect.TextBuild)})}
}

func (s *Shell) drawPPTAnimationOptions(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.anim.options
	if d.deleteOpen {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.removeAnimation"), Width: 430,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					ui.RadioGroup(c, d.scopeSignal(), []ui.Option{
						{Label: i18n.T("slides.dropdown.animation.object"), Value: "object"},
						{Label: i18n.T("slides.dropdown.animation.slide"), Value: "slide"},
						{Label: i18n.T("slides.dropdown.animation.deck"), Value: "deck"},
					}).Changed()
				}, layout.Pad(16))
			},
			OnOK: func() bool { v.deletePPTAnimations(tab, d.scopeSignal().Peek()); return true }}, &d.deleteOpen)
	}
	if d.textOpen {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.dropdown.animation.moreText"), Width: 420,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					ui.RadioGroup(c, d.buildSignal(), []ui.Option{
						{Label: i18n.T("slides.parity.allText"), Value: ""},
						{Label: i18n.T("slides.parity.byParagraph"), Value: string(pptx.TextByParagraph)},
						{Label: i18n.T("slides.parity.byWord"), Value: string(pptx.TextByWord)},
						{Label: i18n.T("slides.parity.byLetter"), Value: string(pptx.TextByLetter)},
					}).Changed()
					wordTextValue(c, i18n.T("slides.dropdown.animation.durationMs"), func() string { return d.duration }, func(next string) { d.duration = next })
					wordTextValue(c, i18n.T("slides.dropdown.animation.delayMs"), func() string { return d.delay }, func(next string) { d.delay = next })
				}, layout.Pad(16), layout.Gap(7))
			}, OnOK: func() bool {
				duration, durationErr := strconv.Atoi(d.duration)
				delay, delayErr := strconv.Atoi(d.delay)
				if durationErr != nil || delayErr != nil || duration < 0 || delay < 0 {
					return false
				}
				if v.current() == d.slide && v.changeEffect(d.effect, func(e *pptx.Effect) {
					e.TextBuild, e.DurMs, e.DelayMs = pptx.TextBuild(d.buildSignal().Peek()), duration, delay
				}) {
					v.changed(tab)
				}
				return true
			}}, &d.textOpen)
	}
}
