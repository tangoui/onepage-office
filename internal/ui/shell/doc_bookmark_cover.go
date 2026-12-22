package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

type wordCoverDialog struct {
	open                    bool
	title, subtitle, author string
}

func (s *Shell) drawWordCover(c *ui.Context, v *wordDocument) {
	d := &v.cover
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.coverPage"), Width: 460, Centered: true,
		OK: i18n.T("ribbon.toolbar.insert"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("shell.properties.title"), func() string { return d.title }, func(next string) { d.title = next })
				wordTextValue(c, i18n.T("doc.parity.coverSubtitle"), func() string { return d.subtitle }, func(next string) { d.subtitle = next })
				wordTextValue(c, i18n.T("shell.properties.author"), func() string { return d.author }, func(next string) { d.author = next })
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			title := strings.TrimSpace(d.title)
			if title == "" {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			v.editor.InsertCover(title, strings.TrimSpace(d.subtitle), strings.TrimSpace(d.author))
			s.wordChanged(v)
			v.jump, v.jumpPage = true, 0
			return true
		},
	}, &d.open)
}

type wordBookmarkDialog struct {
	open     bool
	selected string
	name     string
}

func (s *Shell) drawWordBookmark(c *ui.Context, v *wordDocument) {
	d := &v.bookmark
	if !d.open {
		return
	}
	e := v.editor
	readOnly := e.Document.Settings.ReadOnly
	bookmarks := e.Bookmarks()
	var options []ui.Option
	var selected docview.Bookmark
	for _, mark := range bookmarks {
		options = append(options, ui.Option{Value: mark.ID, Label: mark.Name})
		if mark.ID == d.selected {
			selected = mark
		}
	}
	if selected.ID == "" && len(bookmarks) > 0 {
		selected = bookmarks[0]
		d.selected = selected.ID
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.bookmark"), Width: 460, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if !readOnly {
					wordTextValue(c, i18n.T("doc.parity.bookmarkName"), func() string { return d.name }, func(next string) { d.name = next })
					if ui.Button(c, i18n.T("doc.parity.bookmarkAdd")).Disabled(strings.TrimSpace(d.name) == "").Clicked() {
						if err := e.AddBookmark(strings.TrimSpace(d.name)); err != nil {
							widget.Toast(err.Error())
						} else {
							s.wordChanged(v)
							d.name = ""
						}
					}
				}
				if len(options) > 0 {
					wordSelectValue(c, i18n.T("doc.parity.bookmark"), func() string { return d.selected }, func(next string) { d.selected = next }, options)
					ui.Row(c, func() {
						if ui.Button(c, i18n.T("word.review.goTo")).Clicked() {
							s.revealWordSelection(v, docview.Selection{Anchor: selected.Position, Focus: selected.Position})
							d.open = false
						}
						if !readOnly && ui.Button(c, i18n.T("ribbon.toolbar.delete")).Clicked() {
							e.DeleteBookmark(selected.ID)
							s.wordChanged(v)
							d.selected = ""
						}
					}, layout.Gap(8))
				}
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &d.open)
}
