package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

type wordNoteSettings struct {
	open                bool
	kind, format, start string
}

func (d *wordNoteSettings) load(v *wordDocument) {
	end := d.kind == "end"
	current := v.editor.Document.NoteNumbering(end)
	d.start = strconv.Itoa(max(1, current.Start))
	d.format = current.Format
	if d.format == "" {
		d.format = "decimal"
		if end {
			d.format = "lowerRoman"
		}
	}
}

func (s *Shell) drawWordNoteSettings(c *ui.Context, v *wordDocument) {
	state := &v.insert.noteSettings
	if !state.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.dropdown.noteSettings"), Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				previous := state.kind
				wordSelectValue(c, i18n.T("doc.dropdown.noteType"), func() string { return state.kind }, func(next string) { state.kind = next }, wordOptions(
					[]string{"", "end"}, []string{i18n.T("doc.dropdown.footnote"), i18n.T("doc.dropdown.endnote")}))
				if previous != state.kind {
					state.load(v)
				}
				wordSelectValue(c, i18n.T("ribbon.toolbar.format"), func() string { return state.format }, func(next string) { state.format = next }, wordOptions(
					[]string{"decimal", "lowerRoman", "upperRoman", "lowerLetter", "upperLetter"},
					[]string{"1, 2, 3", "i, ii, iii", "I, II, III", "a, b, c", "A, B, C"}))
				wordTextValue(c, i18n.T("doc.dropdown.startNumber"), func() string { return state.start }, func(next string) { state.start = next })
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			n, err := strconv.Atoi(strings.TrimSpace(state.start))
			if err != nil || n < 1 || n > 32767 {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			v.editor.SetNoteNumbering(state.kind == "end", docx.NoteNumbering{Format: state.format, Start: n})
			s.wordChanged(v)
			return true
		},
	}, &state.open)
}
