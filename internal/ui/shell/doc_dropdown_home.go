package shell

import (
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordSelectionMenu(c *ui.Context, v *wordDocument) []widget.MenuItem {
	objects := v.editor.SelectableObjects()
	table, _, _ := v.editor.TableAtCaret()
	return []widget.MenuItem{
		{Label: i18n.T("doc.dropdown.selectAll"), Run: func() { v.editor.SelectAll(); widget.Changed(c) }},
		{Label: i18n.T("doc.dropdown.selectObjects"), Disabled: len(objects) == 0, Run: func() {
			s.revealWordSelection(v, objects[0].Range)
			v.selectionOpen = true
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.selectTable"), Disabled: table == nil, Run: func() {
			if v.editor.SelectContainingTable() {
				v.wordViewFlags.tableGuides = true
			}
			widget.Changed(c)
		}},
		{Label: i18n.T("doc.dropdown.selectionPane"), Run: func() { v.selectionOpen = true; widget.Changed(c) }},
	}
}

func (s *Shell) drawWordSelectionPane(c *ui.Context, v *wordDocument) {
	if !v.selectionOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("doc.dropdown.selectionPane"), Width: 435, Centered: true,
		NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			objects := v.editor.SelectableObjects()
			ui.Scroll(c, func() {
				if len(objects) == 0 {
					ui.Text(c, i18n.T("doc.dropdown.noObjects"))
				}
				for i, object := range objects {
					ui.Key(c, i, func() {
						name := object.Name
						if name == "" {
							name = fmt.Sprintf("%s %d", i18n.T(object.Kind), i+1)
						}
						if ui.Button(c, name).Text().Clicked() {
							s.revealWordSelection(v, object.Range)
							v.selectionOpen = false
						}
					})
				}
			}, layout.MaxH(300), layout.Pad(16))
		}}, &v.selectionOpen)
}

func (s *Shell) wordPasteMenu(c *ui.Context, v *wordDocument) []widget.MenuItem {
	value := c.Window().ReadClipboard()
	var items []widget.MenuItem
	add := func(label string, paste func()) {
		items = append(items, widget.MenuItem{Label: i18n.T(label), Disabled: value == "" || v.editor.Document.Settings.ReadOnly,
			Run: func() { paste(); s.wordChanged(v); widget.Changed(c) }})
	}
	keepSource := s.wordClipboard.text == value && value != ""
	add("doc.dropdown.keepPasteFormat", func() {
		v.editor.PasteWithFont(value, s.wordClipboard.format)
	})
	items[len(items)-1].Disabled = items[len(items)-1].Disabled || !keepSource
	add("doc.dropdown.matchPasteFormat", func() {
		v.editor.PasteWithFont(value, v.editor.CurrentFont())
	})
	add("ribbon.toolbar.paste", func() { v.editor.Paste(value) })
	add("word.commands.keepTextOnly", func() { v.editor.Paste(value) })
	return items
}

func (s *Shell) wordHomeMenu(c *ui.Context, action string) []widget.MenuItem {
	v := s.activeDocument()
	format := func(label, action string) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(label), Run: func() {
			s.wordFormatCommand(action, "")
			widget.Changed(c)
		}}
	}
	pane := widget.MenuItem{Label: i18n.T("doc.dropdown.selectionPane"), Run: func() {
		v.selectionOpen = true
		widget.Changed(c)
	}}
	switch action {
	case "d:paragraph-menu":
		return []widget.MenuItem{
			format("ribbon.toolbar.decreaseIndent", "exec:outdent"),
			format("ribbon.toolbar.increaseIndent", "exec:indent"),
			{Separator: true},
			format("word.commands.tabs", "d:para"),
		}
	case "d:home-settings":
		return []widget.MenuItem{
			format("ribbon.toolbar.font", "d:fontdlg"),
			format("ribbon.toolbar.paragraph", "d:para"),
			{Label: i18n.T("word.commands.moreStyles"), Run: func() {
				v.wordViewFlags.taskPane, v.wordViewFlags.taskPaneReview = true, false
				widget.Changed(c)
			}},
		}
	case "d:home-arrange":
		editable := v.insert.image != nil && !v.editor.Document.Settings.ReadOnly
		return []widget.MenuItem{
			{Label: i18n.T("doc.dropdown.wrapText"), Disabled: !editable, Sub: func() []widget.MenuItem {
				var result []widget.MenuItem
				for _, entry := range []struct{ label, wrap string }{
					{"ribbon.toolbar.inLineWithText", "inline"},
					{"ribbon.toolbar.square", "square"},
					{"word.insert.tight", "tight"},
					{"word.insert.behindText", "behind"},
					{"word.insert.inFrontOfText", "front"},
					{"ribbon.toolbar.topAndBottom", "topBottom"},
				} {
					result = append(result, widget.MenuItem{Label: i18n.T(entry.label), Run: func() {
						s.setWordImageWrap(v, entry.wrap)
						s.wordChanged(v)
						widget.Changed(c)
					}})
				}
				return result
			}},
			{Label: i18n.T("ribbon.toolbar.align"), Disabled: !editable, Sub: func() []widget.MenuItem {
				var result []widget.MenuItem
				for _, entry := range []struct{ label, id string }{
					{"ribbon.toolbar.alignLeft", "dimg:al:left"},
					{"ribbon.toolbar.center", "dimg:al:center"},
					{"ribbon.toolbar.alignRight", "dimg:al:right"},
				} {
					result = append(result, widget.MenuItem{Label: i18n.T(entry.label), Run: func() { s.run(c, entry.id) }})
				}
				return result
			}},
			{Separator: true},
			pane,
		}
	}
	return nil
}

func (s *Shell) wordCaptureMenu(c *ui.Context, ocr bool) []widget.MenuItem {
	take, hide := "capture.takeScreenshot", "capture.excludeOffice"
	if ocr {
		take, hide = "doc.dropdown.screenOCR", "doc.dropdown.screenOCRHide"
	}
	busy := s.capture.busy || s.capture.ocrActive
	return []widget.MenuItem{
		{Label: i18n.T(take), Disabled: busy || s.capture.source == nil, Run: func() {
			s.openCaptureMode(false, ocr)
			widget.Changed(c)
		}},
		{Label: i18n.T(hide), Disabled: busy || s.capture.excludeSource == nil, Run: func() {
			s.openCaptureMode(true, ocr)
			widget.Changed(c)
		}},
	}
}
