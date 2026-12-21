package shell

import (
	"context"
	"errors"
	"slices"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type pptSpeechState struct {
	open   bool
	cancel context.CancelFunc
	done   *ui.Signal[*error]
}

func (s *Shell) pptReviewDropdown(c *ui.Context, v *pptDocument, title string) []widget.MenuItem {
	d := &v.review
	label := func(key string) string { return i18n.T("slides.dropdown.review." + key) }
	switch title {
	case i18n.T("ribbon.toolbar.spelling"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "slides.dropdown.review.spell", "check", "p:wps:spelling"),
			{Label: label("language"), Run: func() {
				d.showLanguage = true
				if d.proofLanguage == "" {
					d.proofLanguage = "en-US"
				}
			}},
		}
	case i18n.T("slides.parity.deleteComment"):
		hasSlide := pptHasComments([]*pptx.Slide{v.current()})
		return []widget.MenuItem{
			s.pptMenuCommand(c, "slides.parity.deleteComment", "trash", "p:wps:comment-delete"),
			{Label: label("deleteSlide"), Disabled: !hasSlide, Run: func() { d.commentScope = "slide" }},
			{Label: label("deleteDeck"), Disabled: !pptHasComments(v.p.Slides), Run: func() { d.commentScope = "deck" }},
		}
	case i18n.T("slides.parity.showMarks"):
		return []widget.MenuItem{
			s.pptMenuCommand(c, "ribbon.toolbar.commentsList", "comment", "p:comments"),
			s.pptMenuCommand(c, "slides.dropdown.review.showMarkup", "eye", "p:wps:comment-marks"),
			{Label: label("advanced"), Run: func() {
				v.flags["hideCommentMarks"] = false
				d.comments, d.listComments, d.advancedMarkup = true, true, true
			}},
		}
	case label("speech"):
		return []widget.MenuItem{
			{Label: label("speechAll"), Run: func() { d.speech.start(v, "all") }},
			{Label: label("speechSlide"), Run: func() { d.speech.start(v, "slide") }},
			{Label: label("speechSelection"), Disabled: len(v.view().Selected) == 0, Run: func() { d.speech.start(v, "selection") }},
			{Separator: true},
			{Label: label("speechToolbar"), Run: func() { d.speech.open = true }},
		}
	}
	return nil
}

func pptHasComments(slides []*pptx.Slide) bool {
	for _, slide := range slides {
		if comments, _ := slide.Comments(); len(comments) > 0 {
			return true
		}
	}
	return false
}

func (s *Shell) drawPPTReviewDropdownDialogs(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.review
	if d.showLanguage {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.dropdown.review.language"), Width: 360,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					options := slices.Clone(languageOptions)
					for i := range options {
						switch options[i].Value {
						case "en":
							options[i].Value = "en-US"
						case "ja":
							options[i].Value = "ja-JP"
						case "ko":
							options[i].Value = "ko-KR"
						}
					}
					bindField(c, &d.proofLanguage, func(signal *ui.Signal[string]) *ui.RadioGroupW {
						// TODO(signals-field)
						return ui.RadioGroup(c, signal, options)
					})
				}, layout.Pad(16))
			}, OnOK: func() bool {
				restore := v.deckState()
				if v.p.SetProofingLanguage(d.proofLanguage) > 0 {
					v.finishPPTDeckEdit(tab, restore)
				}
				return true
			}}, &d.showLanguage)
	}
	if d.commentScope != "" {
		d.commentOpen = true
		slides, key := []*pptx.Slide{v.current()}, "deleteSlide"
		if d.commentScope == "deck" {
			slides, key = v.p.Slides, "deleteDeck"
		}
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.deleteComment"), Width: 440,
			Body: func(c *ui.Context, _ int) {
				ui.Row(c, func() { label(c, i18n.T("slides.dropdown.review."+key), 13, s.palette().Ink) }, layout.Pad(16))
			}, OnOK: func() bool {
				count, err := v.p.ClearComments(slides)
				if err != nil {
					widget.Toast(err.Error())
					return false
				}
				if count > 0 {
					v.wps.commentSlide, v.wps.commentIndex = nil, 0
					v.changed(tab)
				}
				return true
			}}, &d.commentOpen)
		if !d.commentOpen {
			d.commentScope = ""
		}
	}
	s.drawPPTSpeech(c, v)
}

func (d *pptSpeechState) start(v *pptDocument, scope string) {
	d.stop()
	d.open = true
	var requests []speech.Sentence
	appendShapes := func(shapes []pptx.Shape) {
		for _, value := range pptx.ShapeText(shapes) {
			requests = append(requests, speech.Sentence{Text: value})
		}
	}
	switch scope {
	case "all":
		for _, slide := range v.p.Slides {
			appendShapes(slide.Shapes)
		}
	case "selection":
		appendShapes(v.view().Copy())
	default:
		appendShapes(v.current().Shapes)
	}
	if len(requests) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := ui.NewSignal[*error](nil)
	d.cancel, d.done = cancel, done
	go func() {
		err := speech.Read(ctx, requests, speech.SystemVoice, func() speech.Controls { return speech.Controls{Rate: 1} }, func(int) {})
		done.Set(&err)
	}()
}

func (d *pptSpeechState) stop() {
	if d.cancel != nil {
		d.cancel()
	}
	d.cancel, d.done = nil, nil
}

func (s *Shell) drawPPTSpeech(c *ui.Context, v *pptDocument) {
	d := &v.review.speech
	if d.done != nil {
		if result := d.done.Get(c); result != nil {
			d.stop()
			if err := *result; err != nil && !errors.Is(err, context.Canceled) {
				widget.Toast(i18n.T("slides.dropdown.review.speech") + " · " + err.Error())
			}
		}
	}
	if !d.open {
		d.stop()
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.dropdown.review.speech"), Width: 460,
		NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, item := range []struct{ scope, key string }{{"all", "speechAll"}, {"slide", "speechSlide"}, {"selection", "speechSelection"}} {
					if ui.Button(c, i18n.T("slides.dropdown.review."+item.key)).Disabled(item.scope == "selection" && len(v.view().Selected) == 0).Clicked() {
						d.start(v, item.scope)
					}
				}
				if ui.Button(c, i18n.T("m6d.speechStop")).Disabled(d.cancel == nil).Clicked() {
					d.stop()
				}
			}, layout.Pad(16), layout.Gap(5))
		}}, &d.open)
}
