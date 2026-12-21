package shell

import (
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordLineNumberMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	e := v.editor
	index := e.SectionIndex()
	current := e.Document.Sections[index].LineNumbering
	mode := current.Restart
	if current.CountBy == 0 {
		mode = "off"
	} else if mode == "" {
		mode = "newPage"
	}
	items := make([]widget.MenuItem, 0, 5)
	for _, choice := range []struct{ mode, label string }{
		{"off", "ribbon.toolbar.none"}, {"continuous", "doc.parity.linesContinuous"},
		{"newPage", "doc.parity.linesPerPage"}, {"newSection", "doc.parity.linesPerSection"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(choice.label), Checked: mode == choice.mode, Run: func() {
			next := current
			if choice.mode == "off" {
				next = docx.LineNumbering{}
			} else {
				next.CountBy, next.Restart = max(1, next.CountBy), choice.mode
			}
			if next != current {
				e.EditSections(func(sections []docx.Section) []docx.Section {
					sections[index].LineNumbering = next
					return sections
				})
				s.wordChanged(v)
			}
			widget.Changed(c)
		}})
	}
	suppressed := e.CurrentParagraph().SuppressLineNumbers
	items = append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T("doc.parity.linesSuppress"), Checked: suppressed, Run: func() {
		e.FormatParagraphs(func(props *docx.ParaProps) { props.SuppressLineNumbers = !suppressed })
		s.wordChanged(v)
		widget.Changed(c)
	}})
	return append(items, widget.MenuItem{Separator: true}, widget.MenuItem{Label: i18n.T("doc.dropdown.lineOptions"), Run: func() {
		s.openWordPageExtras(v, "lines")
		widget.Changed(c)
	}})
}
