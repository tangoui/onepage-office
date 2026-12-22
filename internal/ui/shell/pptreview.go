package shell

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

type pptReviewState struct {
	commentScope                              string
	showLanguage, advancedMarkup              bool
	speech                                    pptSpeechState
	comments, listComments, compare, sections bool
	before                                    *pptx.Presentation
	changes                                   []pptx.SlideChange
	index                                     int
	selected                                  int
	beforeImage, afterImage                   image.Image
	proofLanguageState                        *ui.Signal[string]
	sectionNameState                          *ui.Signal[string]
	commentTextState                          *ui.Signal[string]
}

func (d *pptReviewState) commentTextSignal() *ui.Signal[string] {
	return formSignal(&d.commentTextState)
}

func (d *pptReviewState) sectionNameSignal() *ui.Signal[string] {
	return formSignal(&d.sectionNameState)
}

func (d *pptReviewState) proofLanguageSignal() *ui.Signal[string] {
	return formSignal(&d.proofLanguageState)
}

func (s *Shell) registerPPTReview(add func(command.Command)) {
	register := func(id, name string, action func(*pptDocument)) {
		add(command.Command{ID: "p:" + id, Label: name,
			Enabled: func() bool { return s.activePPT() != nil },
			Run: func(string) {
				if v := s.activePPT(); v != nil && v.current() != nil {
					action(v)
				}
			},
		})
	}
	register("comment", i18n.T("ribbon.toolbar.newComment2"), func(v *pptDocument) {
		v.viewMode = 0
		v.review.comments = true
		v.review.listComments = false
		v.review.commentTextSignal().Set("")
	})
	register("comments", i18n.T("ribbon.toolbar.commentsList"), func(v *pptDocument) {
		v.viewMode = 0
		v.review.comments, v.review.listComments, v.review.advancedMarkup = true, true, false
	})
	register("section", i18n.T("ribbon.toolbar.section"), func(v *pptDocument) {
		{
			var nextSections bool
			var nextSectionName string
			var nextIndex int
			nextSections, nextSectionName, nextIndex = true, "", v.index
			v.review.sections = nextSections
			v.review.sectionNameSignal().Set(nextSectionName)
			v.review.index = nextIndex
		}
		for _, group := range v.p.Sections() {
			if group.First == v.index {
				v.review.sectionNameSignal().Set(group.Name)
			}
		}
	})
	register("compare", i18n.T("ribbon.toolbar.compare"), func(v *pptDocument) {
		if s.opener == nil {
			return
		}
		files, err := s.opener(kind.PPT)
		if err != nil {
			s.pdfDialogError(err)
			return
		}
		if len(files) > 0 {
			if err := v.compareWith(files[0]); err != nil {
				widget.Toast(i18n.T("word.compare.couldnTCompareDocuments") + err.Error())
			}
		}
	})
}

func (v *pptDocument) compareWith(path string) error {
	deck, err := pptx.Open(context.Background(), path)
	if err != nil {
		return err
	}
	d := &v.review
	d.before, d.compare, d.changes = deck, true, pptx.Compare(deck, v.p)
	d.selected = -1
	d.beforeImage, d.afterImage = nil, nil
	if len(d.changes) > 0 {
		v.selectComparison(0)
	}
	return nil
}

func (v *pptDocument) selectComparison(index int) {
	d := &v.review
	change := d.changes[index]
	d.selected = index
	d.beforeImage, d.afterImage = nil, nil
	if change.Before >= 0 {
		d.beforeImage = slidepaint.Thumbnail(d.before.Slides[change.Before], d.before, 340, 191, slidepaint.Opt{})
	}
	if change.After >= 0 {
		d.afterImage = slidepaint.Thumbnail(v.p.Slides[change.After], v.p, 340, 191, slidepaint.Opt{})
	}
}

func (s *Shell) drawPPTReview(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d, p := &v.review, s.palette()
	if d.comments {
		title := i18n.T("ribbon.toolbar.newComment2")
		if d.listComments {
			title = i18n.T("ribbon.toolbar.commentsList")
		}
		widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 430, NoCancel: d.listComments, Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.listComments {
					ui.Row(c, func() {
						if ui.Button(c, i18n.T("ribbon.toolbar.previous")).Small().Clicked() {
							v.goToPPTComments(-1)
							widget.Changed(c)
						}
						if ui.Button(c, i18n.T("ribbon.toolbar.next")).Small().Clicked() {
							v.goToPPTComments(1)
							widget.Changed(c)
						}
					}, layout.Gap(6))
				}
				comments, err := v.current().Comments()
				if err == nil && len(comments) > 0 {
					ui.Scroll(c, func() {
						for _, comment := range comments {
							ui.Column(c, func() {
								label(c, comment.Author, 12, p.Ink2)
								if d.advancedMarkup && !comment.Date.IsZero() {
									label(c, comment.Date.Local().Format("2006-01-02 15:04"), 12, p.Ink2)
								}
								label(c, comment.Text, 13, p.Ink)
							}, layout.Pad(6))
						}
					}, layout.H(float32(min(len(comments)*56, 160))))
				} else if d.listComments {
					key := "slides.ribbon.noComments"
					if err != nil {
						key = "slides.ribbon.commentReadError"
					}
					label(c, i18n.T(key), 13, p.Ink2)
				}
				if !d.listComments {
					ui.TextArea(c, d.commentTextSignal()).Placeholder(i18n.T("pdf.right.writeSomething")).A11yLabel(i18n.T("word.review.commentText")).Rows(3).Changed()
				}
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			if d.listComments {
				return true
			}
			if err := v.current().AddComment(i18n.T("slides.review.editor"), d.commentTextSignal().Peek(), 300, 300, time.Now()); err != nil {
				widget.Toast(err.Error())
				return false
			}
			v.changed(tab)
			return true
		}}, &d.comments)
	}
	if d.sections {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.section"), Width: 420, Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, section := range v.p.Sections() {
					button := fmt.Sprintf(i18n.T("slides.review.slide"), section.First+1, section.Name)
					if ui.Button(c, button).Small().Clicked() {
						{
							var nextIndex int
							var nextSectionName string
							nextIndex, nextSectionName = section.First, section.Name
							d.index = nextIndex
							d.sectionNameSignal().Set(nextSectionName)
						}
					}
				}
				label(c, fmt.Sprintf(i18n.T("slides.review.startFromSlide"), d.index+1), 13, p.Ink2)
				ui.Input(c, d.sectionNameSignal()).Placeholder(i18n.T("slides.review.sectionName")).A11yLabel(i18n.T("slides.review.sectionName")).Changed()
			}, layout.Pad(16), layout.Gap(8))
		}, Alternate: i18n.T("slides.review.deleteSection"), OnAlternate: func() bool {
			if v.p.RemoveSection(d.index) {
				v.changed(tab)
			}
			return true
		}, OnOK: func() bool {
			if err := v.p.SetSection(d.index, d.sectionNameSignal().Peek()); err != nil {
				widget.Toast(err.Error())
				return false
			}
			v.changed(tab)
			return true
		}}, &d.sections)
	}
	if d.compare {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.review.comparePresentations"), Width: 780, NoCancel: true, OK: i18n.T("shell.commands.close"), Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if len(d.changes) == 0 {
					label(c, i18n.T("slides.review.theSlidesInBothPresentationsMatch"), 13, p.Ink2)
					return
				}
				ui.Scroll(c, func() {
					for i, change := range d.changes {
						page, action := change.After+1, i18n.T("slides.review.modified")
						switch change.Kind {
						case pptx.AddedSlide:
							action = i18n.T("slides.review.added")
						case pptx.RemovedSlide:
							page, action = change.Before+1, i18n.T("slides.review.deleted")
						}
						button := ui.Button(c, fmt.Sprintf(i18n.T("slides.review.slide"), page, action)).Small()
						if i == d.selected {
							button.Primary()
						}
						if button.Clicked() {
							v.selectComparison(i)
						}
					}
				}, layout.H(float32(min(len(d.changes)*31, 124))))
				ui.Row(c, func() {
					for i, img := range []image.Image{d.beforeImage, d.afterImage} {
						ui.Column(c, func() {
							label(c, []string{i18n.T("slides.review.selectedFile"), i18n.T("slides.review.currentPresentation")}[i], 13, p.Ink2)
							box := ui.Div(c, layout.Size(340, 191)).Bg(p.Desk)
							if img != nil {
								box.Paint(func(l *paint.List, r geom.Rect) { l.DrawImage(img, r, geom.Rad(0)) })
							}
						}, layout.Gap(5))
					}
				}, layout.Gap(10))
			}, layout.Pad(16), layout.Gap(10))
		}}, &d.compare)
	}
}

func (v *pptDocument) goToPPTComments(direction int) {
	n := len(v.p.Slides)
	for offset := 1; offset < n; offset++ {
		index := (v.index + n + offset*direction) % n
		if comments, err := v.p.Slides[index].Comments(); err == nil && len(comments) > 0 {
			v.goTo(index, false)
			return
		}
	}
}
