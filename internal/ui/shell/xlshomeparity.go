package shell

import (
	"slices"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) xlsHomeParityMenu(c *ui.Context, x *xlsDocument, title string) []widget.MenuItem {
	ws, view := x.current()
	item := func(key, icon string, run func()) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: run}
	}
	edit := func(key, icon string, run func() error) widget.MenuItem {
		return item(key, icon, func() { xlsToast(run()) })
	}
	sep := widget.MenuItem{Separator: true}
	switch title {
	case i18n.T("sheet.parity.textDirection"):
		var items []widget.MenuItem
		active := x.activeStyle().TextRotation
		for _, option := range []struct {
			key   string
			angle int
		}{
			{"horizontalText", 0}, {"angleUp", 45}, {"angleDown", 135},
			{"verticalText", 255}, {"rotateUp", 90}, {"rotateDown", 180},
		} {
			entry := edit("sheet.parity."+option.key, "text", func() error {
				return x.applyStyle(sheet.StylePatch{TextRotation: &option.angle})
			})
			entry.Checked = active == option.angle
			items = append(items, entry)
		}
		return append(items, sep, item("sheet.menus.formatCells", "grid", func() { x.openFormat(1) }))
	case i18n.T("ribbon.toolbar.underline"):
		var items []widget.MenuItem
		for _, choice := range [][2]string{{"sheet.format.singleUnderline", "single"}, {"sheet.format.doubleUnderline", "double"}, {"sheet.dropdown.accountingUnderline", "doubleAccounting"}} {
			entry := edit(choice[0], "ul", func() error { return x.applyStyle(sheet.StylePatch{Underline: &choice[1]}) })
			entry.Checked = x.activeStyle().Font.Underline == choice[1]
			items = append(items, entry)
		}
		return items
	case i18n.T("sheet.dropdown.formatSettings"):
		if x.doc.RibbonTab == "ribbon.tab.data" {
			return []widget.MenuItem{item("sheet.dropdown.outlineSettings", "gear", func() {
				x.outlineSettings = xlsOutlineSettings{name: ws.Name(), form: ui.NewSignal(xlsOutlineSettingsFormValues{open: true, summary: ws.OutlineSummary()})}
			})}
		}
		return []widget.MenuItem{item("sheet.menus.formatCells", "grid", func() { x.openFormat(0) })}
	case i18n.T("sheet.parity.cells"):
		return []widget.MenuItem{
			item("sheet.menus.insertCells", "insrow", func() { x.openStructure(true) }),
			item("sheet.menus.deleteCells", "delrow", func() { x.openStructure(false) }),
			sep,
			item("sheet.menus.formatCells", "grid", func() { x.openFormat(0) }),
		}
	case i18n.T("sheet.parity.rowsAndColumns"):
		return []widget.MenuItem{
			item("sheet.menus.rowHeight", "", func() { x.openSize(true) }),
			item("sheet.menus.autofitRowHeight", "", func() {
				top, _, bottom, _ := view.Primary().Limits()
				s.xlsAutoFit(c, x, true, top, bottom)
			}),
			item("sheet.menus.columnWidth", "", func() { x.openSize(false) }),
			item("sheet.menus.autofitColumnWidth", "", func() {
				_, left, _, right := view.Primary().Limits()
				s.xlsAutoFit(c, x, false, left, right)
			}),
			item("sheet.dropdown.standardWidth", "", x.openStandardWidth),
			sep,
			{Label: i18n.T("sheet.menus.insertCells"), Icon: "insrow", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					item("sheet.menus.insertCells", "insrow", func() { x.openStructure(true) }),
					sep,
					edit("ribbon.toolbar.insertAbove", "insrow", func() error { return x.changeAxis(true, true, false) }),
					edit("ribbon.toolbar.insertBelow", "", func() error { return x.changeAxis(true, true, true) }),
					edit("ribbon.toolbar.insertLeft", "", func() error { return x.changeAxis(false, true, false) }),
					edit("ribbon.toolbar.insertRight", "", func() error { return x.changeAxis(false, true, true) }),
				}
			}},
			{Label: i18n.T("sheet.menus.deleteCells"), Icon: "delrow", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					item("sheet.menus.deleteCells", "delrow", func() { x.openStructure(false) }),
					sep,
					edit("word.insert.deleteRows", "delrow", func() error { return x.changeAxis(true, false, false) }),
					edit("word.insert.deleteColumns", "", func() error { return x.changeAxis(false, false, false) }),
				}
			}},
			sep,
			{Label: i18n.T("sheet.menus.hideUnhide"), Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					edit("sheet.menus.hideRows", "", func() error { return x.hideAxis(true, true) }),
					edit("sheet.menus.hideColumns", "", func() error { return x.hideAxis(false, true) }),
					edit("sheet.menus.unhideRows", "", func() error { return x.hideAxis(true, false) }),
					edit("sheet.menus.unhideColumns", "", func() error { return x.hideAxis(false, false) }),
				}
			}},
		}
	case i18n.T("sheet.parity.worksheet"):
		names := x.sheetNames()
		index := slices.Index(names, ws.Name())
		items := xlsTabMenu(x, ws.Name(), index, len(names))
		move := widget.MenuItem{Label: i18n.T("sheet.parity.moveWorksheet"), Icon: "move", Disabled: len(names) < 2, Sub: func() []widget.MenuItem {
			var choices []widget.MenuItem
			for i, name := range names {
				if i != index {
					choices = append(choices, widget.MenuItem{Label: name, Run: func() { xlsToast(x.moveSheet(ws.Name(), i)) }})
				}
			}
			return choices
		}}
		items = slices.Insert(items, 4, move)
		for _, key := range []string{"sheet.dropdown.mergeTables", "sheet.dropdown.splitTables"} {
			title := i18n.T(key)
			items = append(items, widget.MenuItem{Label: title, Sub: func() []widget.MenuItem { return s.xlsTableBatchMenu(x, title) }})
		}
		return items
	}
	return nil
}
