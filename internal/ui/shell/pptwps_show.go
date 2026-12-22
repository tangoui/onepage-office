package shell

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawPPTCustomShows(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.wps
	shows := v.p.CustomShows()
	title := i18n.T("slides.parity.customShows")
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 510, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			if len(shows) > 0 {
				ui.Scroll(c, func() {
					for _, show := range shows {
						ui.Key(c, show.Name, func() {
							button := ui.Button(c, show.Name)
							if show.Name == d.query {
								button.Primary()
							}
							if button.Clicked() {
								d.query = show.Name
								var indices []string
								for _, slide := range show.Slides {
									indices = append(indices, strconv.Itoa(slices.Index(v.p.Slides, slide)+1))
								}
								d.value = strings.Join(indices, ", ")
							}
						})
					}
				}, layout.H(float32(min(120, len(shows)*35))))
			}
			wordTextValue(c, i18n.T("slides.parity.showName"), func() string { return d.query }, func(next string) { d.query = next })
			wordTextValue(c, i18n.T("slides.parity.showSlideOrder"), func() string { return d.value }, func(next string) { d.value = next })
			at := slices.IndexFunc(shows, func(show pptx.CustomShow) bool { return show.Name == d.query })
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("slides.parity.playCustomShow")).Disabled(at < 0).Clicked() && at >= 0 {
					s.startPPTShowSequence(v, shows[at].Slides, 0, false, pptShowStandard)
					d.open = false
				}
				if ui.Button(c, i18n.T("ribbon.toolbar.delete")).Disabled(at < 0).Clicked() && v.p.RemoveCustomShow(d.query) {
					tab.Dirty = true
					d.query, d.value = "", ""
					widget.Changed(c)
				}
			}, layout.Gap(6))
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		var slides []*pptx.Slide
		for _, token := range strings.Split(strings.ReplaceAll(d.value, "，", ","), ",") {
			number, err := strconv.Atoi(strings.TrimSpace(token))
			if err != nil || number < 1 || number > len(v.p.Slides) {
				widget.Toast(i18n.T("slides.parity.invalidTarget"))
				return false
			}
			slides = append(slides, v.p.Slides[number-1])
		}
		if err := v.p.SetCustomShow(d.query, slides); err != nil {
			widget.Toast(i18n.T("slides.parity.invalidTarget"))
			return false
		}
		tab.Dirty = true
		return true
	}}, &d.open)
}
