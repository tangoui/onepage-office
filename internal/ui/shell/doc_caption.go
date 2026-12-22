package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type wordCaption struct {
	open        bool
	label, text string
}

func (s *Shell) drawWordCaption(c *ui.Context, v *wordDocument) {
	state := &v.insert.caption
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.caption"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordSelectValue(c, i18n.T("word.caption.label"), func() string { return state.label }, func(next string) { state.label = next }, wordOptions([]string{i18n.T("word.caption.figure"), i18n.T("word.caption.table"), i18n.T("ribbon.toolbar.equation")}, nil))
				wordTextValue(c, i18n.T("ribbon.toolbar.caption"), func() string { return state.text }, func(next string) { state.text = next })
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if strings.TrimSpace(state.text) == "" {
				widget.Toast(i18n.T("word.caption.enterACaption"))
				return false
			}
			v.editor.InsertCaption(state.label, state.text)
			s.wordChanged(v)
			return true
		},
	}, &state.open)
}

func (s *Shell) drawWordReference(c *ui.Context, v *wordDocument) {
	state := &v.insert.reference
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.crossReference"), Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			titles, ids := []string{}, []string{}
			for _, caption := range v.editor.Document.Captions() {
				titles, ids = append(titles, caption.Text), append(ids, caption.Bookmark)
			}
			ui.Column(c, func() {
				if len(ids) == 0 {
					ui.Text(c, i18n.T("word.caption.insertACaptionFirst"))
				} else {
					wordSelectValue(c, i18n.T("word.caption.referenceCaption"), func() string { return state.text }, func(next string) { state.text = next }, wordOptions(ids, titles))
				}
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			ref := v.editor.Document.CrossReference(state.text)
			if ref == nil {
				return false
			}
			v.editor.InsertInline(ref)
			s.wordChanged(v)
			return true
		},
	}, &state.open)
}
