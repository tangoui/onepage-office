package shell

import (
	"fmt"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pptWPSState struct {
	open             bool
	mode             string
	query, value     string
	commentSlide     *pptx.Slide
	commentIndex     int
	animationBrush   []pptx.Effect
	countdownSeconds int
	linkShape        *pptx.SpShape
	linkSlide        *pptx.Slide
	equationID       int
	attachment       *pptx.GraphicFrame
	spellingIssues   []pptx.SpellingIssue
}

func (s *Shell) registerPPTWPS(add func(command.Command)) {
	register := func(id, title string, run func(*pptDocument)) {
		add(command.Command{ID: "p:wps:" + id, Label: i18n.T(title), Enabled: func() bool {
			v := s.activePPT()
			return v != nil && v.current() != nil && !v.poster
		}, Run: func(string) {
			if v := s.activePPT(); v != nil && v.current() != nil {
				run(v)
			}
		}})
	}
	open := func(mode string) func(*pptDocument) {
		return func(v *pptDocument) {
			v.wps.open, v.wps.mode, v.wps.query, v.wps.value = true, mode, "", ""
		}
	}
	register("replace", "word.review.replace", open("replace"))
	register("font", "slides.parity.unifyFont", open("font"))
	register("custom-show", "slides.parity.customShows", open("custom-show"))
	register("macro-security", "slides.parity.macroSecurity", open("macro-security"))
	register("add-ins", "slides.parity.addIns", open("add-ins"))
	register("spelling", "ribbon.toolbar.spelling", func(v *pptDocument) {
		open("spelling")(v)
		v.wps.spellingIssues = v.p.SpellingIssues(500)
	})
	register("countdown", "slides.parity.countdown", func(v *pptDocument) {
		open("countdown")(v)
		if v.wps.countdownSeconds > 0 {
			v.wps.value = fmt.Sprint(v.wps.countdownSeconds)
		}
	})
	s.registerPPTWPSComments(add)
	s.registerPPTWPSAnimation(add)
	s.registerPPTWPSInsert(add)
	s.registerPPTWPSView(add)
	for _, item := range []struct{ id, title, mode string }{
		{"simplified", "slides.parity.toSimplified", "t2s"},
		{"traditional", "slides.parity.toTraditional", "s2t"},
	} {
		register(item.id, item.title, func(v *pptDocument) {
			restore := v.deckState()
			count, err := v.p.ConvertSlideChinese(item.mode)
			if err != nil {
				widget.Toast(err.Error())
			} else if count > 0 {
				v.finishPPTDeckEdit(s.ws.Active(), restore)
			}
		})
	}
}

func (s *Shell) registerPPTWPSComments(add func(command.Command)) {
	hasComments := func(v *pptDocument) bool {
		for _, slide := range v.p.Slides {
			if comments, _ := slide.Comments(); len(comments) > 0 {
				return true
			}
		}
		return false
	}
	register := func(id, key string, enabled func(*pptDocument) bool, run func(*pptDocument), checked func(*pptDocument) bool) {
		add(command.Command{ID: "p:wps:comment-" + id, Label: i18n.T(key), Enabled: func() bool {
			v := s.activePPT()
			return v != nil && v.current() != nil && enabled(v)
		}, Run: func(string) { run(s.activePPT()) }, Checked: func() bool {
			v := s.activePPT()
			return v != nil && checked != nil && checked(v)
		}})
	}
	register("prev", "slides.parity.previousComment", hasComments, func(v *pptDocument) { v.stepPPTComment(-1) }, nil)
	register("next", "slides.parity.nextComment", hasComments, func(v *pptDocument) { v.stepPPTComment(1) }, nil)
	register("marks", "slides.parity.showMarks", func(*pptDocument) bool { return true }, func(v *pptDocument) {
		v.flags["hideCommentMarks"] = !v.flags["hideCommentMarks"]
	}, func(v *pptDocument) bool { return !v.flags["hideCommentMarks"] })
	register("delete", "slides.parity.deleteComment", func(v *pptDocument) bool {
		comments, _ := v.current().Comments()
		return len(comments) > 0
	}, func(v *pptDocument) {
		slide := v.current()
		comments, _ := slide.Comments()
		if v.wps.commentSlide != slide || v.wps.commentIndex >= len(comments) {
			v.wps.commentSlide, v.wps.commentIndex = slide, 0
		}
		v.wps.open, v.wps.mode = true, "comment-delete"
	}, nil)
}

func (v *pptDocument) stepPPTComment(direction int) {
	first := v.index
	for offset := 0; offset <= len(v.p.Slides); offset++ {
		index := (first + len(v.p.Slides) + direction*offset) % len(v.p.Slides)
		slide := v.p.Slides[index]
		comments, _ := slide.Comments()
		at := 0
		if direction < 0 {
			at = len(comments) - 1
		}
		if offset == 0 && v.wps.commentSlide == slide {
			at = v.wps.commentIndex + direction
		} else if offset == 0 && len(comments) == 1 {
			continue
		}
		if at >= 0 && at < len(comments) {
			v.goTo(index, false)
			v.viewMode, v.edit = 0, nil
			v.wps.commentSlide, v.wps.commentIndex = slide, at
			return
		}
	}
}

func (s *Shell) drawPPTCommentMarks(l *paint.List, area geom.Rect, v *pptDocument) {
	if v.flags["hideCommentMarks"] {
		return
	}
	comments, _ := v.current().Comments()
	for i, comment := range comments {
		x := area.X + area.W*float32(float64(comment.X)*12700/float64(v.p.SlideWEMU))
		y := area.Y + area.H*float32(float64(comment.Y)*12700/float64(v.p.SlideHEMU))
		mark := s.palette().Kind(kind.PPT)
		if v.wps.commentSlide == v.current() && v.wps.commentIndex == i {
			mark = s.palette().Err
		}
		l.Fill(geom.R(min(area.Right()-10, x), min(area.Bottom()-10, y), 10, 10), geom.Rad(3), mark)
	}
}

func (v *pptDocument) finishPPTDeckEdit(tab *workspace.Doc, restore func()) {
	v.edit = nil
	v.record(pptHistoryEntry{restore: restore})
	clear(v.thumbs)
	for _, slide := range v.p.Slides {
		v.versions[slide]++
	}
	tab.Dirty = true
}

func (s *Shell) drawPPTWPSDialog(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.wps
	if !d.open {
		return
	}
	if d.mode == "equation" || d.mode == "latex" {
		s.drawPPTEquation(c, tab, v)
		return
	}
	if d.mode == "attachment" {
		s.drawPPTAttachment(c, v)
		return
	}
	if s.drawPPTWPSInsert(c, tab, v) {
		return
	}
	if s.drawPPTWPSTools(c, v) {
		return
	}
	if d.mode == "comment-delete" {
		s.drawPPTDeleteComment(c, tab, v)
		return
	}
	if d.mode == "countdown" {
		s.drawPPTCountdownSettings(c, v)
		return
	}
	if d.mode == "custom-show" {
		s.drawPPTCustomShows(c, tab, v)
		return
	}
	if d.mode == "spelling" {
		s.drawPPTWPSSpelling(c, v)
		return
	}
	title, value, ok := "slides.parity.unifyFont", "ribbon.toolbar.font", "sheet.advanced.ok"
	if d.mode == "replace" {
		title, value, ok = "word.review.replace", "word.spelling.replaceWith", "word.review.replaceAll"
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T(title), Width: 420, OK: i18n.T(ok),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.mode == "replace" {
					wordTextValue(c, i18n.T("ribbon.toolbar.find"), func() string { return d.query }, func(next string) { d.query = next })
				}
				wordTextValue(c, i18n.T(value), func() string { return d.value }, func(next string) { d.value = next })
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			restore := v.deckState()
			if d.mode == "replace" {
				if d.query == "" {
					return false
				}
				count := v.p.ReplaceSlideText(d.query, d.value)
				if count > 0 {
					v.finishPPTDeckEdit(tab, restore)
				}
				widget.Toast(fmt.Sprintf(i18n.T("word.review.replacedMatches"), count))
			} else {
				if strings.TrimSpace(d.value) == "" {
					return false
				}
				if v.p.SetSlideFonts(d.value) > 0 {
					v.finishPPTDeckEdit(tab, restore)
				}
			}
			return true
		}}, &d.open)
}

func (s *Shell) drawPPTDeleteComment(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	d := &v.wps
	slide := d.commentSlide
	comments, _ := slide.Comments()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("slides.parity.deleteComment"), Width: 420,
		Body: func(c *ui.Context, _ int) {
			ui.Scroll(c, func() {
				for i, comment := range comments {
					button := ui.Button(c, comment.Author+" · "+comment.Text)
					if i == d.commentIndex {
						button.Primary()
					}
					if button.Clicked() {
						d.commentIndex = i
					}
				}
			}, layout.H(120), layout.Pad(12))
		}, OnOK: func() bool {
			if err := slide.DeleteComment(d.commentIndex); err != nil {
				widget.Toast(err.Error())
				return false
			}
			tab.Dirty = true
			d.commentSlide, d.commentIndex = nil, 0
			return true
		}}, &d.open)
}
