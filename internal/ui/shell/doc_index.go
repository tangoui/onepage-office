package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type wordIndexDialog struct {
	open bool
	term string
}

func (s *Shell) drawWordIndexDialog(c *ui.Context, v *wordDocument) {
	data := &v.indexEntry
	if !data.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.markIndex"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("doc.parity.indexTerm"), func() string { return data.term }, func(next string) { data.term = next })
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			term := strings.Join(strings.Fields(data.term), " ")
			if term == "" {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			v.editor.MarkIndexEntry(term)
			s.wordChanged(v)
			return true
		},
	}, &data.open)
}
