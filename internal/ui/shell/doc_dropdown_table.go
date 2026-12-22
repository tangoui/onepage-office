package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordTableMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	table, _, _ := v.editor.TableAtCaret()
	return []widget.MenuItem{
		{Label: i18n.T("word.insert.insertTable2"), Run: func() { s.wordInsertCommand("d:table"); widget.Changed(c) }},
		{Separator: true},
		{Label: i18n.T("doc.dropdown.textToTable"), Disabled: !v.editor.CanConvertTextToTable(), Run: func() {
			v.insert.convertTable, v.insert.tableSeparator = "table", "\t"
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.tableToText"), Disabled: table == nil, Run: func() {
			v.insert.convertTable, v.insert.tableSeparator = "text", "\t"
			widget.Changed(c)
		}},
	}
}

func (s *Shell) drawWordTableConversion(c *ui.Context, v *wordDocument) {
	p := &v.insert
	if p.convertTable == "" {
		return
	}
	title := i18n.T("doc.dropdown.textToTable")
	if p.convertTable == "text" {
		title = i18n.T("doc.dropdown.tableToText")
	}
	widget.ModeDialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordSelectValue(c, i18n.T("doc.dropdown.separator"), func() string { return p.tableSeparator }, func(next string) { p.tableSeparator = next },
					wordOptions([]string{"\t", ",", ";", "|"}, []string{i18n.T("doc.dropdown.tabs"), ",", ";", "|"}))
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			if p.convertTable == "table" {
				v.editor.ConvertTextToTable(p.tableSeparator)
			} else {
				v.editor.ConvertTableToText(p.tableSeparator)
			}
			s.wordChanged(v)
			return true
		},
	}, &p.convertTable)
}
