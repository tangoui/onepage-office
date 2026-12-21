package shell

import (
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/textformat"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type wordTextSave struct {
	open, closeAfter bool
	doc              *workspace.Doc
	path, encoding   string
}

func (s *Shell) drawWordTextSave(c *ui.Context) {
	state := &s.docSave.text
	if !state.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("shell.textsave.saveAsPlainText"), Width: 420, OK: i18n.T("shell.commands.save"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				p := s.palette()
				label(c, filepath.Base(state.path), 13, p.Ink2)
				label(c, i18n.T("shell.textsave.textEncoding"), 13, p.Ink)
				bindField(c, &state.encoding, func(signal *ui.Signal[string]) *ui.SelectW {
					// TODO(signals-field)
					return ui.Select(c, signal, ui.Opts(string(textformat.UTF8), string(textformat.UTF16LE), string(textformat.UTF16BE),
						string(textformat.GB18030), string(textformat.Big5), string(textformat.ShiftJIS))).A11yLabel(i18n.T("shell.textsave.textEncoding")).Layout(layout.W(210))
				})
				label(c, i18n.T("shell.textsave.plainTextKeepsOnlyTheText"), 12, p.Ink3)
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			doc := state.doc
			if s.ws.FindPath(state.path) != nil && s.ws.FindPath(state.path) != doc {
				widget.Toast(i18n.T("word.save.thisFileIsAlreadyOpenInAnotherTab"))
				return false
			}
			v, _ := doc.Payload.(*wordDocument)
			if v == nil || v.editor == nil {
				return true
			}
			return s.finishWordSave(doc, v, state.path, textformat.Encoding(state.encoding), state.closeAfter)
		},
	}, &state.open)
	if !state.open {
		*state = wordTextSave{}
	}
}
