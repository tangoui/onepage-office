package shell

import (
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordExtraInsertMenu(c *ui.Context, action string) []widget.MenuItem {
	v := s.activeDocument()
	e := v.editor
	var items []widget.MenuItem
	add := func(key string, run func()) {
		items = append(items, widget.MenuItem{Label: i18n.T(key), Run: func() {
			run()
			s.wordChanged(v)
			widget.Changed(c)
		}})
	}
	switch action {
	case "d:blank-page":
		add("word.view.portrait", func() { e.InsertBlankPage(false) })
		add("word.view.landscape", func() { e.InsertBlankPage(true) })
	case "d:hdr":
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.pageNumber"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("word.insert.insertPageNumber"), Run: func() { s.openWordHeader(v, e.SectionIndex(), true, true); widget.Changed(c) }},
				{Label: i18n.T("doc.dropdown.removePageNumber"), Run: func() { e.RemovePageNumbers(); s.wordChanged(v); widget.Changed(c) }},
			}
		}})
		add("ribbon.toolbar.headerFooter", func() { s.wordInsertCommand("d:hdr") })
	case "d:attachment":
		add("doc.parity.addAttachment", func() { s.runWordParity("d:attachment") })
		add("doc.parity.object", func() { s.runWordParity("d:office-object") })
		add("doc.parity.insertDocument", func() { s.runWordParity("d:insert-document") })
	case "d:quick-parts":
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.dateTime"), Sub: func() []widget.MenuItem {
			now := time.Now()
			return []widget.MenuItem{
				{Label: now.Format(i18n.T("format.date")), Run: func() { e.Paste(now.Format(i18n.T("format.date"))); s.wordChanged(v); widget.Changed(c) }},
				{Label: now.Format("15:04"), Run: func() { e.Paste(now.Format("15:04")); s.wordChanged(v); widget.Changed(c) }},
				{Label: now.Format(i18n.T("format.date") + " 15:04"), Run: func() { e.Paste(now.Format(i18n.T("format.date") + " 15:04")); s.wordChanged(v); widget.Changed(c) }},
			}
		}})
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.fields"), Sub: func() []widget.MenuItem {
			var fields []widget.MenuItem
			for _, entry := range []struct{ title, code string }{
				{"ribbon.toolbar.pageNumber", "PAGE"}, {"doc.dropdown.totalPages", "NUMPAGES"},
			} {
				fields = append(fields, widget.MenuItem{Label: i18n.T(entry.title), Run: func() {
					e.InsertInline(&docx.Field{Kind: "simple", Instruction: entry.code, Inlines: []docx.Inline{&docx.Run{Text: "1"}}})
					s.wordChanged(v)
					widget.Changed(c)
				}})
			}
			return fields
		}})
		add("doc.dropdown.codeBlock", func() { v.insert.codeOpen = true; v.insert.codeText = "" })
	}
	return items
}

func (s *Shell) drawWordCodeBlock(c *ui.Context, v *wordDocument) {
	state := &v.insert
	if !state.codeOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("doc.dropdown.codeBlock"), Width: 480, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				bindField(c, &state.codeText, func(signal *ui.Signal[string]) *ui.TextAreaW {
					// TODO(signals-field)
					return ui.TextArea(c, signal).A11yLabel(i18n.T("doc.dropdown.codeBlock")).Rows(8)
				})
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			if state.codeText == "" {
				return false
			}
			v.editor.InsertInline(&docx.Run{Text: state.codeText, Props: docx.RunProps{FontASCII: "Courier New", SizeHalfPt: 20}})
			s.wordChanged(v)
			return true
		}}, &state.codeOpen)
}
