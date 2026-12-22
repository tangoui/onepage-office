package shell

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

type wordReviewState struct {
	compare                    wordCompare
	spelling                   wordSpelling
	sources                    wordComparisonSources
	findFocus                  bool
	commentOpen, findOpen      bool
	commentEdit, commentReply  bool
	restrictOpen               bool
	commentID, revisionID      int
	hasComment, hasRevision    bool
	commentText                string
	replacement, page, message string
	findTab, matchIndex        int
	matches                    []docview.Selection
	mode                       layout.RevisionView
	proofingOpen               bool
	authorOpen                 bool
	authorName                 string
	findState                  *ui.Signal[docview.FindOptions]
	proofingLanguageState      *ui.Signal[string]
}

func (d *wordReviewState) proofingLanguageSignal() *ui.Signal[string] {
	return formSignal(&d.proofingLanguageState)
}

func (d *wordReviewState) findSignal() *ui.Signal[docview.FindOptions] {
	return formSignal(&d.findState)
}

var wordReviewCommands = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"d:compare":       i18n.T("ribbon.toolbar.compare"),
		"d:document-view": i18n.T("doc.dropdown.documentView"),
		"d:spell":         i18n.T("ribbon.toolbar.spelling"),
		"fr:find":         i18n.T("ribbon.toolbar.findAndReplace"), "fr:replace": i18n.T("word.review.replace"), "fr:goto": i18n.T("word.review.goTo"),
		"d:restrict": i18n.T("ribbon.toolbar.restrictEditing"),
		"d:comment":  i18n.T("ribbon.toolbar.newComment"), "d:cmt:prev": i18n.T("ribbon.toolbar.previous"), "d:cmt:next": i18n.T("ribbon.toolbar.next"), "d:cmt:del": i18n.T("ribbon.toolbar.deleteComment"),
		"flag:dtrack": i18n.T("ribbon.toolbar.trackChanges"), "d:trk:acc": i18n.T("ribbon.toolbar.accept"), "d:trk:rej": i18n.T("ribbon.toolbar.reject"),
		"d:trk:prev": i18n.T("ribbon.toolbar.previous2"), "d:trk:next": i18n.T("ribbon.toolbar.next2"),
	}
})

func (s *Shell) registerWordReview(add func(command.Command)) {
	for _, key := range sortedWordKeys(wordReviewCommands()) {
		add(command.Command{ID: key, Label: wordReviewCommands()[key], Enabled: func() bool {
			if !s.wordReady() {
				return false
			}
			v := s.activeDocument()
			switch key {
			case "d:cmt:prev", "d:cmt:next":
				return len(v.editor.Document.Comments) > 0
			case "d:cmt:del":
				return v.review.hasComment && !v.editor.Document.Settings.ReadOnly
			case "d:trk:prev", "d:trk:next":
				return len(v.editor.Document.Revisions()) > 0
			}
			return true
		},
			Checked: func() bool {
				return key == "flag:dtrack" && s.wordReady() && s.activeDocument().editor.Document.Settings.TrackChanges
			},
			Run: func(string) { s.wordReviewCommand(key) }})
	}
}

func (s *Shell) wordReviewCommand(key string) {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return
	}
	e, r := v.editor, &v.review
	switch key {
	case "fr:find", "fr:replace", "fr:goto":
		r.findOpen = true
		r.findFocus = true
		r.findTab = map[string]int{"fr:find": 0, "fr:replace": 1, "fr:goto": 2}[key]
		if text := e.SelectedText(); text != "" {
			ui.Field(r.findSignal(), func(v *docview.FindOptions) *string { return &v.Query }).Set(text)
		}
		r.matchIndex = -1
		r.message = ""
	case "d:compare":
		r.compare = wordCompare{open: true}
	case "d:spell":
		s.openWordSpelling(v)
	case "d:restrict":
		r.restrictOpen = true
	case "d:comment":
		r.commentOpen, r.commentEdit, r.commentReply, r.commentText = true, false, false, ""
		s.flags["docCmt"] = true
	case "d:cmt:prev", "d:cmt:next":
		if n := len(e.Document.Comments); n != 0 {
			i := -1
			for j, c := range e.Document.Comments {
				if r.hasComment && c.ID == r.commentID {
					i = j
					break
				}
			}
			if key == "d:cmt:prev" {
				if i < 0 {
					i = 0
				}
				i = (i + n - 1) % n
			} else {
				i = (i + 1) % n
			}
			s.selectWordComment(v, e.Document.Comments[i].ID)
		}
	case "d:cmt:del":
		if r.hasComment {
			e.DeleteComment(r.commentID)
			r.hasComment = false
		}
	case "flag:dtrack":
		e.SetTrackChanges(!e.Document.Settings.TrackChanges)
	case "d:trk:acc", "d:trk:rej":
		if !r.hasRevision {
			s.travelRevision(v, 1)
		}
		if r.hasRevision {
			e.ResolveRevision(r.revisionID, false, key == "d:trk:acc")
			r.hasRevision = false
		}
	case "d:trk:prev":
		s.travelRevision(v, -1)
	case "d:trk:next":
		s.travelRevision(v, 1)
	}
	s.wordChanged(v)
}

func (s *Shell) selectWordComment(v *wordDocument, id int) {
	r := &v.review
	r.commentID, r.hasComment = id, true
	if pos, ok := v.editor.CommentLocation(id); ok {
		s.revealWordSelection(v, pos)
	}
}

func (s *Shell) revealWordSelection(v *wordDocument, selection docview.Selection) {
	v.editor.SelectMatch(selection)
	if page, rect, _, ok := v.editor.VisualCaret(selection.Anchor); ok {
		rect = v.pages()[page].BodyDisplayRect(rect)
		v.jump, v.jumpPage = true, page
		v.jumpOffset = float32(max(0, rect.Y-160))
	}
}

func (s *Shell) travelRevision(v *wordDocument, delta int) {
	e, r := v.editor, &v.review
	all := e.Document.Revisions()
	if len(all) == 0 {
		r.hasRevision = false
		return
	}
	i := -1
	for j, item := range all {
		if r.hasRevision && item.ID == r.revisionID {
			i = j
			break
		}
	}
	if i < 0 && delta < 0 {
		i = 0
	}
	i = (i + len(all) + delta) % len(all)
	r.revisionID, r.hasRevision = all[i].ID, true
	if selection, ok := e.RevisionLocation(r.revisionID); ok {
		s.revealWordSelection(v, selection)
	}
}

func (s *Shell) wordReviewMenu(c *ui.Context, bounds geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e, r := v.editor, &v.review
	var items []widget.MenuItem
	add := func(label string, run func()) {
		items = append(items, widget.MenuItem{Label: label, Run: func() { run(); s.wordChanged(v); widget.Changed(c) }})
	}
	switch title {
	case i18n.T("ribbon.toolbar.findAndReplace"):
		for _, op := range []struct{ label, key string }{{i18n.T("word.review.find"), "fr:find"}, {i18n.T("word.review.replace2"), "fr:replace"}, {i18n.T("word.review.goTo2"), "fr:goto"}} {
			add(op.label, func() { s.wordReviewCommand(op.key) })
		}
	case i18n.T("ribbon.toolbar.trackChanges"):
		toggle := i18n.T("word.review.turnOnTrackChanges")
		if e.Document.Settings.TrackChanges {
			toggle = i18n.T("word.review.turnOffTrackChanges")
		}
		add(toggle, func() { s.wordReviewCommand("flag:dtrack") })
		add(i18n.T("doc.dropdown.changeAuthor"), func() {
			r.authorOpen, r.authorName = true, e.Document.RevisionAuthor()
		})
		items = append(items, widget.MenuItem{Separator: true})
		fallthrough
	case i18n.T("doc.parity.reviewDisplay"):
		for _, option := range []struct {
			label string
			mode  layout.RevisionView
		}{{i18n.T("word.review.noMarkup"), layout.Final}, {i18n.T("word.review.allMarkup"), layout.Markup}, {i18n.T("word.review.original"), layout.Original}} {
			items = append(items, widget.MenuItem{Label: option.label, Checked: r.mode == option.mode, Run: func() {
				r.mode = option.mode
				e.SetRevisionDisplay(option.mode)
				widget.Changed(c)
			}})
		}
		if title == i18n.T("doc.parity.reviewDisplay") {
			items = append(items, widget.MenuItem{Label: i18n.T("doc.parity.reviewPane"), Checked: s.flags["docCmt"],
				Run: func() { s.flags["docCmt"] = !s.flags["docCmt"]; widget.Changed(c) }})
		}
	case i18n.T("ribbon.toolbar.accept"), i18n.T("ribbon.toolbar.reject"):
		accept := title == i18n.T("ribbon.toolbar.accept")
		key := "d:trk:rej"
		if accept {
			key = "d:trk:acc"
		}
		add(title+i18n.T("word.review.thisChange"), func() { s.wordReviewCommand(key) })
		add(title+" "+i18n.T("doc.dropdown.formatChanges"), func() {
			e.ResolveMatchingRevisions(accept, func(change docx.Revision) bool { return change.Kind == docx.RevisionFormat })
			r.hasRevision = false
		})
		items = append(items, widget.MenuItem{Label: title + " " + i18n.T("doc.dropdown.shownChanges"), Disabled: r.mode != layout.Markup,
			Run: func() { e.ResolveRevision(0, true, accept); r.hasRevision = false; s.wordChanged(v); widget.Changed(c) }})
		add(title+i18n.T("word.review.allChanges"), func() { e.ResolveRevision(0, true, accept); r.hasRevision = false })
	case i18n.T("ribbon.toolbar.deleteComment"):
		items = append(items, widget.MenuItem{
			Label:    i18n.T("word.review.deleteCurrentComment"),
			Disabled: !r.hasComment || e.Document.Settings.ReadOnly,
			Run:      func() { s.run(c, "d:cmt:del") },
		}, widget.MenuItem{
			Label:    i18n.T("word.review.deleteAllComments"),
			Disabled: len(e.Document.Comments) == 0 || e.Document.Settings.ReadOnly,
			Run: func() {
				for _, comment := range slices.Clone(e.Document.Comments) {
					e.DeleteComment(comment.ID)
				}
				r.hasComment = false
				s.wordChanged(v)
				widget.Changed(c)
			},
		})
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(bounds.X, bounds.Y+bounds.H+3))
	return true
}

func (s *Shell) drawWordReviewDialogs(c *ui.Context, v *wordDocument) {
	s.drawWordRevisionAuthor(c, v)
	e, r := v.editor, &v.review
	s.drawWordRestriction(c, v)
	s.drawWordSpelling(c, v)
	s.drawWordProofingLanguage(c, v)
	s.drawWordCompare(c, v)
	p := s.palette()
	title := i18n.T("ribbon.toolbar.newComment2")
	if r.commentReply {
		title = i18n.T("word.review.reply")
	} else if r.commentEdit {
		title = i18n.T("word.review.editComment")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("word.review.commentText"), func() string { return r.commentText }, func(next string) { r.commentText = next })
			}, uilayout.Pad(16))
		}, OnOK: func() bool {
			if strings.TrimSpace(r.commentText) == "" {
				widget.Toast(i18n.T("word.review.enterAComment"))
				return false
			}
			if r.commentReply {
				e.ReplyToComment(r.commentID, r.commentText)
			} else if r.commentEdit {
				e.EditComment(r.commentID, r.commentText)
			} else {
				id := e.AddComment(i18n.T("docview.me"), r.commentText)
				if id < 0 {
					widget.Toast(i18n.T("word.review.selectTextInTheBodyOfTheDocument"))
					return false
				}
				s.selectWordComment(v, id)
			}
			s.wordChanged(v)
			return true
		},
	}, &r.commentOpen)
	if !r.findOpen {
		r.matches = nil
		return
	}
	s.drawWordFindPanel(c, v, func(tab int) {
		ui.Column(c, func() {
			if tab == 2 {
				wordTextValue(c, i18n.T("ribbon.toolbar.pageNumber"), func() string { return r.page }, func(next string) { r.page = next })
				ui.Row(c, func() {
					label(c, r.message, 12, p.Ink3)
					ui.Div(c, uilayout.Grow(1))
					if ui.Button(c, i18n.T("word.review.goTo")).Primary().Clicked() {
						page, _ := strconv.Atoi(strings.TrimSpace(r.page))
						if page > 0 && page <= len(e.Layout.Pages) {
							v.jump, v.jumpPage, v.jumpOffset = true, page-1, 0
							r.message = fmt.Sprintf(i18n.T("word.review.reachedPage"), page)
						} else {
							r.message = i18n.T("word.review.thisPageDoesNotExist")
						}
						widget.Changed(c)
					}
				}, uilayout.Middle())
				return
			}
			wordField(c, i18n.T("word.review.findWhat"), func() {
				field := ui.Input(c, ui.Field(r.findSignal(), func(v *docview.FindOptions) *string { return &v.Query })).A11yLabel(i18n.T("word.review.findWhat")).Layout(uilayout.Stretch())
				field.Changed()
				if r.findFocus {
					field.Focus()
					r.findFocus = false
				}
				if field.Changed() {
					r.matchIndex = -1
					r.message = ""
				}
			})
			if tab == 1 {
				wordTextValue(c, i18n.T("word.spelling.replaceWith"), func() string { return r.replacement }, func(next string) { r.replacement = next })
			}
			ui.Row(c, func() {
				ui.Checkbox(c, i18n.T("word.review.matchCase"), ui.Field(r.findSignal(), func(v *docview.FindOptions) *bool { return &v.CaseSensitive })).Changed()
				ui.Checkbox(c, i18n.T("word.review.findWholeWordsOnly"), ui.Field(r.findSignal(), func(v *docview.FindOptions) *bool { return &v.WholeWord })).Changed()
				ui.Checkbox(c, i18n.T("word.review.useWildcards"), ui.Field(r.findSignal(), func(v *docview.FindOptions) *bool { return &v.Wildcard })).Changed()
			}, uilayout.Gap(8))
			options := r.findSignal().Get(c)
			r.matches = e.Find(options)
			status := r.message
			if status == "" && options.Query != "" {
				status = i18n.T("word.review.noMatchesFound")
				if len(r.matches) > 0 {
					status = fmt.Sprintf(i18n.T("word.review.matches"), len(r.matches))
				}
			}
			ui.Row(c, func() {
				label(c, status, 12, p.Ink3)
				ui.Div(c, uilayout.Grow(1))
				if tab == 1 {
					if ui.Button(c, i18n.T("word.review.replace")).Clicked() && r.matchIndex >= 0 && r.matchIndex < len(r.matches) {
						e.ReplaceMatch(r.matches[r.matchIndex], r.replacement)
						r.matches = e.Find(r.findSignal().Peek())
						r.matchIndex--
						s.wordChanged(v)
						widget.Changed(c)
					}
					if ui.Button(c, i18n.T("word.review.replaceAll")).Clicked() {
						n := e.ReplaceAll(r.findSignal().Peek(), r.replacement)
						r.matches = e.Find(r.findSignal().Peek())
						r.matchIndex = -1
						r.message = fmt.Sprintf(i18n.T("word.review.replacedMatches"), n)
						s.wordChanged(v)
						widget.Changed(c)
					}
				} else if ui.Button(c, i18n.T("ribbon.toolbar.previous2")).Clicked() {
					s.wordFindTravel(v, -1)
					widget.Changed(c)
				}
				if ui.Button(c, i18n.T("word.review.findNext")).Primary().Clicked() {
					s.wordFindTravel(v, 1)
					widget.Changed(c)
				}
			}, uilayout.Middle(), uilayout.Gap(7))
		}, uilayout.Pad(16), uilayout.Gap(10))
	})
}

func (s *Shell) drawWordFindPanel(c *ui.Context, v *wordDocument, fields func(tab int)) {
	p, r := s.palette(), &v.review
	y := float32(theme.TabBarHeight + theme.MenuBarHeight - 7)
	if !s.collapsed {
		y += theme.RibbonHeight
	}
	panel := ui.Overlay(c, ui.OverlayOptions{Place: ui.ScreenTopRight, Margin: 16, ShiftY: y}, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				for i, name := range []string{i18n.T("ribbon.toolbar.find"), i18n.T("word.review.replace"), i18n.T("word.review.goTo")} {
					ink := p.Ink2
					if i == r.findTab {
						ink = s.accent()
					}
					tab := ui.Row(c, func() { label(c, name, 12, ink) }, uilayout.H(28), uilayout.PadVH(0, 8), uilayout.Middle()).
						Semantics(a11y.RoleTab, name)
					if i == r.findTab {
						tab.A11yState(a11y.Selected).PaintOver(func(l *paint.List, b geom.Rect) {
							l.Fill(geom.R(b.X+4, b.Y+b.H-2, b.W-8, 2), geom.Rad(1), ink)
						})
					}
					if tab.Focusable(input.CursorPointer).Clicked {
						r.findTab, r.findFocus, r.message = i, true, ""
						widget.Changed(c)
					}
				}
				ui.Div(c, uilayout.Grow(1))
				if ui.Button(c, i18n.T("shell.commands.close")).Text().Size(ui.Small).Clicked() {
					r.findOpen = false
					widget.Changed(c)
				}
			}, uilayout.PadVH(6, 12), uilayout.Middle())
			ui.Div(c, uilayout.H(1)).Bg(p.Line)
			fields(r.findTab)
		}, uilayout.W(350)).Bg(p.Panel).Border(1, p.Line).Radius(10).Clip().Shadow(paperShadow()).
			Semantics(a11y.RoleDialog, i18n.T("ribbon.toolbar.findAndReplace"))
	})
	if c.EscapeAt(panel.ID()) {
		r.findOpen = false
		widget.Changed(c)
	}
}

func (s *Shell) wordFindTravel(v *wordDocument, delta int) {
	r := &v.review
	if len(r.matches) == 0 {
		return
	}
	if r.matchIndex < 0 && delta < 0 {
		r.matchIndex = 0
	}
	r.matchIndex = (r.matchIndex + len(r.matches) + delta) % len(r.matches)
	r.message = fmt.Sprintf(i18n.T("word.review.match"), r.matchIndex+1, len(r.matches))
	s.revealWordSelection(v, r.matches[r.matchIndex])
}

func (s *Shell) drawWordCommentCards(c *ui.Context, v *wordDocument) {
	p := s.palette()
	e, r := v.editor, &v.review
	revisions := e.Document.Revisions()
	ui.Scroll(c, func() {
		if len(revisions) > 0 {
			label(c, i18n.T("ribbon.toolbar.trackChanges"), 11, p.Ink3)
			for i, rev := range revisions {
				ui.Key(c, "rev-"+strconv.Itoa(i), func() {
					selectRev := func() {
						r.revisionID, r.hasRevision = rev.ID, true
						if selection, ok := e.RevisionLocation(rev.ID); ok {
							s.revealWordSelection(v, selection)
						}
					}
					tag := map[string]string{"ins": i18n.T("ribbon.toolbar.insert"), "del": i18n.T("ribbon.toolbar.delete"), "format": i18n.T("ribbon.toolbar.format")}[string(rev.Kind)]
					wordReviewCard(c, s, rev.Author, wordReviewDate(rev.Date), tag+"  "+strings.ReplaceAll(rev.Text, "\n", " "), r.hasRevision && r.revisionID == rev.ID, wordAuthorColor(rev.Author), selectRev, func() {
						if ui.Button(c, i18n.T("ribbon.toolbar.accept")).A11yLabel(i18n.T("word.review.acceptChange")).Text().Size(ui.Small).Clicked() {
							e.ResolveRevision(rev.ID, false, true)
							s.wordChanged(v)
						}
						if ui.Button(c, i18n.T("ribbon.toolbar.reject")).A11yLabel(i18n.T("word.review.rejectChange")).Text().Size(ui.Small).Clicked() {
							e.ResolveRevision(rev.ID, false, false)
							s.wordChanged(v)
						}
					})
				})
			}
		}
		if len(e.Document.Comments) > 0 && len(revisions) > 0 {
			label(c, i18n.T("ribbon.toolbar.comment"), 11, p.Ink3)
		}
		if len(revisions) == 0 && len(e.Document.Comments) == 0 {
			label(c, i18n.T("word.review.noCommentsOrTrackedChanges"), 12, p.Ink3)
		}
		for _, comment := range e.Document.Comments {
			if comment.Reply {
				continue
			}
			ui.Key(c, comment.ID, func() {
				selected := r.hasComment && r.commentID == comment.ID
				wordReviewCard(c, s, comment.Author, wordReviewDate(comment.Date), comment.Text, selected, wordAuthorColor(comment.Author),
					func() { s.selectWordComment(v, comment.ID) }, func() {
						if ui.Button(c, i18n.T("word.review.reply")).Text().Size(ui.Small).Clicked() {
							r.commentID, r.commentReply, r.commentEdit, r.commentOpen, r.commentText = comment.ID, true, false, true, ""
						}
						resolve := i18n.T("word.review.resolve")
						if comment.Resolved {
							resolve = i18n.T("word.review.reopen")
						}
						if ui.Button(c, resolve).Text().Size(ui.Small).Clicked() {
							e.ResolveComment(comment.ID, !comment.Resolved)
							s.wordChanged(v)
						}
						if ui.Button(c, i18n.T("word.review.edit")).Text().Size(ui.Small).Clicked() {
							r.hasComment, r.commentID, r.commentReply, r.commentEdit, r.commentOpen, r.commentText = true, comment.ID, false, true, true, comment.Text
						}
						if ui.Button(c, i18n.T("ribbon.toolbar.delete")).Text().Size(ui.Small).Clicked() {
							e.DeleteComment(comment.ID)
							r.hasComment = false
							s.wordChanged(v)
						}
					})
				for _, reply := range e.Document.Comments {
					if reply.Reply && reply.ParentID == comment.ID {
						ui.Paragraph(c, reply.Author+"  "+reply.Text).Size(11).Color(p.Ink3).Layout(uilayout.PadVH(2, 14))
					}
				}
			})
		}
	}, uilayout.Grow(1), uilayout.Pad(10), uilayout.Gap(8))
}

func wordReviewCard(c *ui.Context, s *Shell, author, date, content string, selected bool, accent color.NRGBA, selectCard func(), actions func()) {
	p := s.palette()
	card := ui.Column(c, func() {
		ui.Row(c, func() {
			initial := []rune(author)
			if len(initial) > 0 {
				ui.Row(c, func() { label(c, string(initial[0]), 10, p.Panel) }, uilayout.Size(20, 20), uilayout.Middle(), uilayout.Center()).Bg(accent).Radius(10)
			}
			label(c, author, 12, p.Ink).Strong()
			ui.Div(c, uilayout.Grow(1))
			label(c, date, 11, p.Ink3)
		}, uilayout.Middle(), uilayout.Gap(6))
		row := ui.Row(c, func() { ui.Paragraph(c, content).Size(12).Color(p.Ink2).Layout(uilayout.Grow(1), uilayout.MinW(0)) }, uilayout.Stretch())
		if buttonHit(c, row, content, false, p.Hover).Clicked {
			selectCard()
			widget.Changed(c)
		}
		ui.Row(c, actions, uilayout.Middle(), uilayout.Gap(5))
	}, uilayout.Pad(9), uilayout.Gap(5)).Bg(p.Panel).Border(1, p.Line).Radius(8)
	if selected {
		card.Border(1.5, accent)
	}
	card.Paint(func(l *paint.List, r geom.Rect) {
		l.Line(geom.Pt(r.X+1, r.Y+6), geom.Pt(r.X+1, r.Y+r.H-6), 3, accent)
	})
}

func wordReviewDate(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(i18n.T("word.review.january2"))
}
