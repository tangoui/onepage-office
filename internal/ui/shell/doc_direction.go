package shell

import (
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordDirectionMenu(c *ui.Context) []widget.MenuItem {
	v := s.activeDocument()
	editor := v.editor
	index := editor.SectionIndex()
	current := editor.Document.Sections[index].TextDirection
	if current == "" {
		current = "lrTb"
	}
	choices := []struct{ mode, label string }{
		{"lrTb", "doc.parity.directionHorizontal"},
		{"tbRl", "doc.parity.directionVertical"},
		{"btLr", "doc.parity.directionCounterclockwise"},
	}
	items := make([]widget.MenuItem, 0, len(choices))
	for _, choice := range choices {
		items = append(items, widget.MenuItem{Label: i18n.T(choice.label), Checked: current == choice.mode, Run: func() {
			if current != choice.mode {
				editor.EditSections(func(sections []docx.Section) []docx.Section {
					sections[index].TextDirection = choice.mode
					return sections
				})
				s.wordChanged(v)
			}
			widget.Changed(c)
		}})
	}
	return append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.directionOptions"), Run: func() {
		s.openWordPageExtras(v, "direction")
		widget.Changed(c)
	}})
}
