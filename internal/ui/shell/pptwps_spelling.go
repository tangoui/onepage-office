package shell

import (
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawPPTWPSSpelling(c *ui.Context, v *pptDocument) {
	d := &v.wps
	issues := d.spellingIssues
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.spelling"), Width: 430,
		NoCancel: true, OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if len(issues) == 0 {
					label(c, i18n.T("word.spelling.noMoreSpellingIssuesFound"), 13, s.palette().Ink2)
					return
				}
				ui.Scroll(c, func() {
					for i, issue := range issues {
						ui.Key(c, i, func() {
							if ui.Button(c, fmt.Sprintf(i18n.T("slides.review.slide"), issue.Slide+1, issue.Word)).Clicked() {
								v.goTo(issue.Slide, false)
								v.viewMode, v.edit = 0, nil
								v.view().Selected = []int{issue.ShapeID}
								d.open = false
								widget.Changed(c)
							}
						})
					}
				}, layout.H(float32(min(len(issues)*30, 220))))
			}, layout.Pad(16))
		}}, &d.open)
}
