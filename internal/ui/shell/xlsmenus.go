package shell

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) xlsRibbonState(it ribbon.Item, enabled, checked bool, stage string) (bool, bool, string) {
	x := s.activeXLS()
	if it.Pressed != "" && it.Pressed != "always" {
		checked = x.commandChecked(it.Pressed)
	}
	if it.Action != "" {
		return enabled, checked, stage
	}
	switch it.Label {
	case i18n.T("sheet.dropdown.splitTables"), i18n.T("sheet.dropdown.mergeTables"), i18n.T("sheet.dropdown.formatSettings"):
		return !x.calculating, checked, ""
	case i18n.T("sheet.parity.macroSecurity"), i18n.T("sheet.parity.addIns"):
		return true, checked, ""
	case i18n.T("sheet.parity.calcOptions"), i18n.T("sheet.dropdown.themes"), i18n.T("ribbon.toolbar.watermark"), i18n.T("ribbon.toolbar.background"):
		return true, checked, ""
	case i18n.T("sheet.parity.recentFunctions"), i18n.T("sheet.parity.otherFunctions"), i18n.T("sheet.parity.pasteName"):
		return true, checked, ""
	case i18n.T("sheet.parity.chineseConversion"):
		return true, checked, ""
	case i18n.T("slides.parity.arrangeWindows"):
		return s.xlsArrangeAvailable != nil && s.xlsArrangeAvailable(), checked, ""
	case i18n.T("sheet.unhide"):
		return len(x.book.Sheets()) > len(x.sheetNames()), checked, ""
	case i18n.T("sheet.parity.textDirection"), i18n.T("sheet.parity.cells"), i18n.T("sheet.parity.rowsAndColumns"), i18n.T("sheet.parity.worksheet"):
		return true, checked, ""
	case i18n.T("sheet.parity.refreshAll"):
		return len(x.book.Queries("")) > 0, checked, ""
	case i18n.T("sheet.parity.dataQuery"):
		return false, checked, ""
	case i18n.T("sheet.parity.aiAnalysis"):
		return true, checked, ""
	case i18n.T("sheet.parity.expand"), i18n.T("sheet.parity.collapse"):
		ws, view := x.current()
		_, available := xlsOutlineSelection(ws, view.Primary(), it.Label == i18n.T("sheet.parity.expand"))
		return !x.calculating && available, checked, ""
	case i18n.T("sheet.parity.group"), i18n.T("sheet.parity.ungroup"):
		return true, checked, ""
	case i18n.T("ribbon.toolbar.paste"), i18n.T("ribbon.toolbar.copy"), i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.tableStyles"), i18n.T("ribbon.toolbar.insert"), i18n.T("ribbon.toolbar.delete"), i18n.T("ribbon.toolbar.format"), i18n.T("ribbon.toolbar.fill"),
		i18n.T("word.view.pageSetup"), i18n.T("ribbon.toolbar.margins"), i18n.T("ribbon.toolbar.orientation"), i18n.T("ribbon.toolbar.size2"), i18n.T("ribbon.toolbar.printArea"), i18n.T("ribbon.toolbar.pageBreak"),
		i18n.T("sheet.ribbon.printScale"), i18n.T("sheet.ribbon.cellStyles"), i18n.T("sheet.edit.math"), i18n.T("sheet.edit.statistical"),
		i18n.T("ribbon.toolbar.commonFunctions"), i18n.T("ribbon.toolbar.financial"), i18n.T("ribbon.toolbar.logical"), i18n.T("ribbon.toolbar.text"), i18n.T("ribbon.toolbar.dateTime"), i18n.T("ribbon.toolbar.lookupReference"), i18n.T("ribbon.toolbar.nameManager"), i18n.T("ribbon.toolbar.pictures"), i18n.T("ribbon.toolbar.shapes"), i18n.T("ribbon.toolbar.symbol"), i18n.T("ribbon.toolbar.link"), i18n.T("ribbon.toolbar.textBox"), i18n.T("ribbon.toolbar.comment"), i18n.T("ribbon.toolbar.normal"), i18n.T("ribbon.toolbar.pageBreakPreview"), i18n.T("ribbon.toolbar.eyeComfortMode"), i18n.T("ribbon.toolbar.protectSheet"):
		return true, checked, ""
	case i18n.T("ribbon.toolbar.spelling"), i18n.T("ribbon.toolbar.compareFiles"), i18n.T("m6d.readAloud"),
		i18n.T("sheet.dropdown.resetNote"), i18n.T("sheet.dropdown.showNotes"):
		return !x.calculating, checked, ""
	case i18n.T("ribbon.toolbar.printTitles"), i18n.T("ribbon.toolbar.headerFooter"):
		return !x.calculating, checked, ""
	case i18n.T("ribbon.toolbar.protectWorkbook"):
		return !x.calculating, x.book.StructureLocked(), ""
	}
	return false, checked, "M5"
}

func (x *xlsDocument) ribbonValue(it ribbon.Item, fallback string) string {
	st := x.activeStyle()
	switch it.Action {
	case "x:font":
		if st.Font.Name != "" && st.Font.Name != "Calibri" {
			return st.Font.Name
		}
	case "x:size":
		if st.Font.Size > 0 {
			return strconv.FormatFloat(st.Font.Size, 'f', -1, 64)
		}
	case "x:fmt":
		for i, code := range xlsFormatCodes {
			if st.NumFmt == code {
				return xlsFormatNames()[i]
			}
		}
	}
	return fallback
}

func (s *Shell) runXLSRibbon(c *ui.Context, label string) {
	x := s.activeXLS()
	ws, view := x.current()
	switch label {
	case i18n.T("sheet.parity.refreshAll"):
		xlsToast(s.refreshXLSQueries(x, x.book.Queries("")))
	case i18n.T("sheet.parity.aiAnalysis"):
		s.openXLSDataAI(x)
	case i18n.T("sheet.parity.expand"), i18n.T("sheet.parity.collapse"):
		mode := "expand"
		if label == i18n.T("sheet.parity.collapse") {
			mode = "collapse"
		}
		if rows, ok := xlsOutlineSelection(ws, view.Primary(), mode == "expand"); ok {
			xlsToast(x.changeOutline(mode, rows))
		}
	case i18n.T("ribbon.toolbar.normal"):
		view.eye = false
		view.pageBreakPreview, view.reading = false, false
	case i18n.T("ribbon.toolbar.pageBreakPreview"):
		x.openPrint()
	case i18n.T("ribbon.toolbar.eyeComfortMode"):
		view.eye = !view.eye
	case i18n.T("ribbon.toolbar.protectSheet"):
		x.openProtection(ws.Name())
	case i18n.T("ribbon.toolbar.spelling"):
		s.run(c, "x:spell")
	case i18n.T("ribbon.toolbar.compareFiles"):
		s.run(c, "x:compare-files")
	case i18n.T("ribbon.toolbar.printTitles"), i18n.T("ribbon.toolbar.headerFooter"), i18n.T("ribbon.toolbar.protectWorkbook"):
		s.openXLSPrintSettings(x, label)
	case i18n.T("ribbon.toolbar.nameManager"):
		x.namesOpen = true
	case i18n.T("ribbon.toolbar.link"), i18n.T("ribbon.toolbar.textBox"), i18n.T("ribbon.toolbar.comment"):
		x.openXLSObject(label)
	case i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.copy"):
		s.copyXLS(c, x, label == i18n.T("ribbon.toolbar.cut"))
	}
	widget.Changed(c)
}

func (s *Shell) xlsMenu(c *ui.Context, x *xlsDocument, title string) []widget.MenuItem {
	if items := s.xlsTableBatchMenu(x, title); len(items) > 0 {
		return items
	}
	if items := s.xlsViewDropdown(x, title); len(items) > 0 {
		return items
	}
	if items := s.xlsReviewDropdown(c, x, title); len(items) > 0 {
		return items
	}
	if items := x.xlsFormulaDropdown(title); len(items) > 0 {
		return items
	}
	if items := s.xlsToolMenu(title); len(items) > 0 {
		return items
	}
	if items := s.xlsHomeParityMenu(c, x, title); len(items) > 0 {
		return items
	}
	ws, v := x.current()
	m := func(label, icon string, fn func()) widget.MenuItem {
		return widget.MenuItem{Label: label, Icon: icon, Run: fn}
	}
	op := func(label, icon string, fn func() error) widget.MenuItem {
		return m(label, icon, func() { xlsToast(fn()) })
	}
	sep := widget.MenuItem{Separator: true}
	if items := s.xlsObjectMenu(x, title); len(items) != 0 {
		return items
	}
	if items := x.printLayoutMenu(title); len(items) != 0 {
		return items
	}
	switch title {
	case i18n.T("ribbon.toolbar.watermark"), i18n.T("ribbon.toolbar.background"):
		return s.xlsBackgroundMenu(x, title == i18n.T("ribbon.toolbar.watermark"))
	case i18n.T("sheet.dropdown.themes"):
		return x.xlsThemeMenu()
	case i18n.T("ribbon.toolbar.filter"):
		return x.xlsFilterMenu(x.doc.RibbonTab == "ribbon.tab.home")
	case i18n.T("sheet.parity.recentFunctions"):
		return x.xlsFunctionMenu(x.recentFunctions)
	case i18n.T("sheet.parity.pasteName"):
		return x.xlsPasteNameMenu()
	case i18n.T("sheet.parity.chineseConversion"):
		return x.xlsChineseMenu()
	case i18n.T("sheet.unhide"):
		return x.unhideXLSMenu()
	case i18n.T("sheet.parity.group"), i18n.T("sheet.parity.ungroup"):
		return s.xlsOutlineMenu(x, title == i18n.T("sheet.parity.group"))
	case i18n.T("sheet.parity.dataCompare"):
		return s.xlsDataCompareMenu(x)
	case i18n.T("ribbon.toolbar.textToColumns"):
		return []widget.MenuItem{
			m(title, "cols", x.openTextColumns),
			op(i18n.T("sheet.dropdown.smartSplit"), "cols", func() error {
				return x.splitTextColumns(v.Primary(), 0, false)
			}),
			m(i18n.T("sheet.dropdown.advancedSplit"), "cols", func() {
				x.openTextColumns()
				x.textColumns.fixed = true
			}),
		}
	case i18n.T("sheet.parity.validity"):
		return []widget.MenuItem{
			op(title, "valid", x.openXLSValidation),
			op(i18n.T("sheet.parity.circleInvalid"), "valid", func() error {
				refs, err := x.book.InvalidCells(ws.Name())
				if err == nil {
					v.invalidCells = refs
				}
				return err
			}),
			m(i18n.T("sheet.parity.clearCircles"), "clear", func() { v.invalidCells = nil }),
		}
	case i18n.T("sheet.parity.refreshAll"):
		selected := x.book.Queries(ws.Name())
		return []widget.MenuItem{
			{Label: i18n.T("sheet.dropdown.refreshData"), Icon: "rotate", Disabled: len(selected) == 0, Run: func() {
				if len(selected) == 1 {
					xlsToast(s.refreshXLSQueries(x, selected))
				} else {
					_, err := x.runXLSExternalData("x:query-refresh")
					xlsToast(err)
				}
			}},
			op(i18n.T("sheet.parity.refreshAll"), "rotate", func() error {
				return s.refreshXLSQueries(x, x.book.Queries(""))
			}),
		}
	case i18n.T("sheet.parity.getData"):
		return s.xlsExternalMenu(x)
	case i18n.T("ribbon.toolbar.importData"):
		return s.xlsExternalMenu(x)
	case i18n.T("sheet.ribbon.clear"):
		return []widget.MenuItem{
			op(i18n.T("sheet.menus.clearContents"), "clear", x.deleteValues),
			op(i18n.T("ribbon.toolbar.clearFormatting"), "brush", func() error { return x.runCommand("x:clear", "") }),
		}
	case i18n.T("sheet.ribbon.cellStyles"):
		title := sheet.StylePatch{Bold: xlsPtr(true), FontSize: xlsPtr(16.0), FontColor: xlsPtr("1F4E78")}
		positive := sheet.StylePatch{Fill: xlsPtr("E2F0D9"), FontColor: xlsPtr("375623")}
		negative := sheet.StylePatch{Fill: xlsPtr("FCE8E6"), FontColor: xlsPtr("9C0006")}
		return []widget.MenuItem{
			op(i18n.T("shell.properties.title"), "text", func() error { return x.applyStyle(title) }),
			op(i18n.T("sheet.ribbon.positiveStyle"), "check", func() error { return x.applyStyle(positive) }),
			op(i18n.T("sheet.ribbon.negativeStyle"), "info", func() error { return x.applyStyle(negative) }),
		}
	case i18n.T("sheet.m6.whatIf"):
		return s.xlsWhatIfMenu(x)
	case i18n.T("ribbon.toolbar.duplicates"):
		return x.xlsDuplicateMenu()
	case i18n.T("ribbon.toolbar.moreCharts"):
		items := make([]widget.MenuItem, 0, len(xlsChartNames()))
		for _, choice := range xlsChartNames() {
			items = append(items, op(choice.label, "chart", func() error { return x.insertChart(choice.kind) }))
		}
		return items
	case i18n.T("ribbon.toolbar.cut"):
		return []widget.MenuItem{m(title, "cut", func() { s.copyXLS(c, x, true) })}
	case i18n.T("ribbon.toolbar.copy"):
		return []widget.MenuItem{
			m(title, "copy", func() { s.copyXLS(c, x, false) }),
			op(i18n.T("sheet.dropdown.copyPicture"), "image", func() error { return s.copyXLSPicture(x) }),
		}
	case i18n.T("ribbon.toolbar.paste"):
		return []widget.MenuItem{
			m(i18n.T("ribbon.toolbar.paste"), "paste", func() { s.pasteXLS(c, x, false) }),
			m(i18n.T("sheet.dropdown.pasteValues"), "", func() { s.pasteXLSMode(c, x, false, sheet.PasteValues) }),
			m(i18n.T("sheet.dropdown.pasteFormulas"), "", func() { s.pasteXLSMode(c, x, false, sheet.PasteFormulas) }),
			m(i18n.T("sheet.dropdown.pasteNoBorder"), "", func() { s.pasteXLSMode(c, x, false, sheet.PasteNoBorder) }),
			m(i18n.T("sheet.clipboard.transpose"), "", func() { s.pasteXLSMode(c, x, false, sheet.PasteTranspose) }),
			sep,
			m(i18n.T("sheet.dropdown.pasteVisible"), "", func() { s.pasteXLSMode(c, x, false, sheet.PasteValues|sheet.PasteVisible) }),
			op(i18n.T("sheet.dropdown.pastePicture"), "image", func() error { return s.pasteXLSPicture(x) }),
			m(i18n.T("sheet.dropdown.pastePlain"), "", func() { s.pasteXLSMode(c, x, false, sheet.PastePlainText) }),
			sep,
			m(i18n.T("sheet.menus.pasteSpecial"), "", func() { s.pasteXLS(c, x, true) }),
		}
	case i18n.T("ribbon.toolbar.font"), i18n.T("ribbon.toolbar.fontSize"), i18n.T("ribbon.toolbar.numberFormat"):
		options := xlsFontNames
		action := "x:font"
		if title == i18n.T("ribbon.toolbar.fontSize") {
			options = []string{"8", "9", "10", "11", "12", "14", "16", "18", "20", "24", "28", "36"}
			action = "x:size"
		}
		if title == i18n.T("ribbon.toolbar.numberFormat") {
			options = xlsFormatNames()
			action = "x:fmt"
		}
		items := make([]widget.MenuItem, 0, len(options))
		for _, o := range options {
			entry := op(o, "", func() error { return x.runCommand(action, action[2:]+":"+o) })
			items = append(items, entry)
		}
		return items
	case i18n.T("ribbon.toolbar.border"):
		pairs := [][2]string{{i18n.T("sheet.format.bottomBorder"), "b"}, {i18n.T("sheet.format.topBorder"), "t"}, {i18n.T("sheet.format.leftBorder"), "l"}, {i18n.T("sheet.format.rightBorder"), "r"}, {i18n.T("sheet.menus.noBorder"), "none"}, {i18n.T("sheet.menus.allBorders"), "all"}, {i18n.T("sheet.menus.outsideBorders"), "outer"}, {i18n.T("sheet.menus.thickOutsideBorders"), "thick"}, {i18n.T("sheet.menus.thickBottomBorder"), "bb"}, {i18n.T("sheet.menus.insideBorders"), "inner"}}
		items := make([]widget.MenuItem, 0, len(pairs)+2)
		for _, p := range pairs {
			items = append(items, op(p[0], "border", func() error { return x.applyBorder(p[1]) }))
		}
		return append(items, sep, m(i18n.T("sheet.menus.moreBorders"), "border", func() { x.openFormat(3) }))
	case i18n.T("ribbon.toolbar.fontColor"), i18n.T("ribbon.toolbar.fillColor"):
		return s.xlsColorMenu(x, title == i18n.T("ribbon.toolbar.fillColor"))
	case i18n.T("ribbon.toolbar.mergeCenter"):
		var items []widget.MenuItem
		for _, p := range [][2]string{{i18n.T("ribbon.toolbar.mergeCenter"), "center"}, {i18n.T("ribbon.toolbar.mergeCells"), "same"}, {i18n.T("sheet.menus.mergeCells"), "content"}, {i18n.T("sheet.menus.mergeAcross"), "rows"}, {i18n.T("sheet.menus.unmergeCells"), "un"}} {
			items = append(items, op(p[0], "merge", func() error { return x.mergeSelection(p[1]) }))
		}
		items = slices.Insert(items, len(items)-1, sep,
			op(i18n.T("sheet.dropdown.centerAcross"), "", func() error {
				return x.applyStyle(sheet.StylePatch{HAlign: xlsPtr("centerContinuous")})
			}), sep)
		return append(items, op(i18n.T("sheet.dropdown.unmergeAndFill"), "filld", func() error { return x.mergeSelection("unfill") }),
			sep, m(i18n.T("sheet.menus.formatCells"), "grid", func() { x.openFormat(1) }))
	case i18n.T("ribbon.toolbar.sort"):
		return []widget.MenuItem{
			op(i18n.T("sheet.data.ascending"), "up", func() error { return x.sortRegion(x.dataRegion(), true, []sheet.SortKey{{Col: v.Active().Col}}) }),
			op(i18n.T("sheet.data.descending"), "down", func() error {
				return x.sortRegion(x.dataRegion(), true, []sheet.SortKey{{Col: v.Active().Col, Desc: true}})
			}),
			sep, m(i18n.T("sheet.menus.customSort"), "sort", x.openSort),
		}
	case i18n.T("ribbon.toolbar.freezePanes"):
		at := v.Active()
		rows, cols := ws.Freeze()
		freeze := func(key, icon string, targetRows, targetCols int, disabled bool) widget.MenuItem {
			item := op(i18n.T(key), icon, func() error { return x.setFreeze(targetRows, targetCols) })
			item.Disabled = disabled
			item.Checked = !disabled && rows == targetRows && cols == targetCols
			return item
		}
		return []widget.MenuItem{
			freeze("sheet.menus.unfreezePanes", "", 0, 0, rows == 0 && cols == 0), sep,
			freeze("ribbon.toolbar.freezePanes", "freeze", at.Row, at.Col, at.Row == 0 && at.Col == 0),
			freeze("sheet.dropdown.freezeRow", "", at.Row, 0, at.Row == 0),
			freeze("sheet.dropdown.freezeColumn", "", 0, at.Col, at.Col == 0),
			freeze("sheet.dropdown.freezeHeader", "", x.dataRegion().Start.Row+1, 0, false),
			freeze("sheet.menus.freezeTopRow", "", 1, 0, false),
			freeze("sheet.menus.freezeFirstColumn", "", 0, 1, false),
		}
	case i18n.T("ribbon.toolbar.fill"):
		return x.xlsFillMenu()
	case i18n.T("ribbon.toolbar.sum"), i18n.T("ribbon.toolbar.autosum"):
		var items []widget.MenuItem
		for _, pair := range [][2]string{{"SUM", i18n.T("ribbon.toolbar.sum")}, {"AVERAGE", i18n.T("sheet.advanced.average")}, {"COUNT", i18n.T("sheet.advanced.count")}, {"MAX", i18n.T("sheet.advancedvalidation.maximum")}, {"MIN", i18n.T("word.commands.atLeast")}} {
			items = append(items, op(pair[1], "sum", func() error { return x.autoSum(pair[0]) }))
		}
		return append(items, sep, m(i18n.T("sheet.menus.moreFunctions"), "fx", func() { x.openFunctions("") }))
	case i18n.T("ribbon.toolbar.find"):
		return []widget.MenuItem{
			m(i18n.T("ribbon.toolbar.find"), "find", func() { x.openFind(i18n.T("ribbon.toolbar.find")) }), m(i18n.T("word.review.replace"), "conv", func() { x.openFind(i18n.T("word.review.replace")) }), m(i18n.T("word.review.goTo"), "next", func() { x.openFind(i18n.T("word.review.goTo")) }),
		}
	case i18n.T("ribbon.toolbar.insert"):
		return []widget.MenuItem{
			op(i18n.T("ribbon.toolbar.insertAbove"), "insrow", func() error { return x.changeAxis(true, true, false) }),
			op(i18n.T("ribbon.toolbar.insertBelow"), "", func() error { return x.changeAxis(true, true, true) }),
			op(i18n.T("ribbon.toolbar.insertLeft"), "", func() error { return x.changeAxis(false, true, false) }),
			op(i18n.T("ribbon.toolbar.insertRight"), "", func() error { return x.changeAxis(false, true, true) }), sep,
			m(i18n.T("sheet.menus.insertCells"), "", func() { x.openStructure(true) }),
			op(i18n.T("sheet.insertWorksheet"), "inspage", func() error { return x.addSheet(len(x.sheetNames())) }),
		}
	case i18n.T("ribbon.toolbar.delete"):
		return []widget.MenuItem{
			op(i18n.T("word.insert.deleteRows"), "delrow", func() error { return x.changeAxis(true, false, false) }),
			op(i18n.T("word.insert.deleteColumns"), "", func() error { return x.changeAxis(false, false, false) }), sep,
			m(i18n.T("sheet.menus.deleteCells"), "", func() { x.openStructure(false) }),
			m(i18n.T("sheet.deleteWorksheet"), "delpage", func() { x.deleteTab, x.deleteOpen = ws.Name(), true }),
		}
	case i18n.T("ribbon.toolbar.format"):
		return []widget.MenuItem{
			{Label: i18n.T("sheet.menus.cellSize"), Header: true},
			m(i18n.T("sheet.menus.rowHeight"), "", func() { x.openSize(true) }),
			m(i18n.T("sheet.menus.autofitRowHeight"), "", func() { a, _, b, _ := v.Primary().Limits(); s.xlsAutoFit(c, x, true, a, b) }),
			m(i18n.T("sheet.menus.columnWidth"), "", func() { x.openSize(false) }),
			m(i18n.T("sheet.menus.autofitColumnWidth"), "", func() { _, a, _, b := v.Primary().Limits(); s.xlsAutoFit(c, x, false, a, b) }), sep,
			{Label: i18n.T("sheet.menus.hideUnhide"), Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					op(i18n.T("sheet.menus.hideRows"), "", func() error { return x.hideAxis(true, true) }),
					op(i18n.T("sheet.menus.hideColumns"), "", func() error { return x.hideAxis(false, true) }),
					op(i18n.T("sheet.menus.unhideRows"), "", func() error { return x.hideAxis(true, false) }),
					op(i18n.T("sheet.menus.unhideColumns"), "", func() error { return x.hideAxis(false, false) }),
				}
			}}, sep, m(i18n.T("sheet.menus.formatCells"), "grid", func() { x.openFormat(0) }),
		}
	case i18n.T("ribbon.toolbar.conditionalFormatting"):
		return s.xlsConditionMenu(x)
	case i18n.T("ribbon.toolbar.tableStyles"):
		var items []widget.MenuItem
		for _, variant := range [][3]string{{i18n.T("sheet.menus.blueTable"), "4472C4", "DDEBF7"}, {i18n.T("sheet.menus.greenTable"), "70AD47", "E2EFDA"}, {i18n.T("sheet.menus.orangeTable"), "ED7D31", "FCE4D6"}, {i18n.T("sheet.menus.grayTable"), "7F7F7F", "EDEDED"}} {
			items = append(items, op(variant[0], "table", func() error { return x.tableStyle(variant[1], variant[2]) }))
		}
		return append(items, sep, op(i18n.T("sheet.menus.clearTableStyle"), "clear", func() error { return x.tableStyle("", "") }))
	case i18n.T("ribbon.toolbar.commonFunctions"), i18n.T("ribbon.toolbar.financial"), i18n.T("ribbon.toolbar.logical"), i18n.T("ribbon.toolbar.text"), i18n.T("ribbon.toolbar.dateTime"), i18n.T("ribbon.toolbar.lookupReference"), i18n.T("sheet.edit.math"), i18n.T("sheet.edit.statistical"):
		category := title
		if category == i18n.T("ribbon.toolbar.commonFunctions") {
			category = i18n.T("palette.common")
		}
		var items []widget.MenuItem
		for _, fn := range xlsFunctionsList {
			if i18n.T(fn.Category) == category {
				items = append(items, m(fn.Name, "fx", func() {
					x.recordXLSFunction(fn.Name)
					x.pendingFormula = "=" + fn.Name + "("
				}))
			}
		}
		return append(items, sep, m(i18n.T("sheet.menus.insertFunction"), "fx", func() { x.openFunctions("") }))
	case i18n.T("ribbon.toolbar.nameManager"):
		return s.xlsAdvancedNameMenu(x, []widget.MenuItem{m(i18n.T("sheet.menus.nameManager"), "toc", func() { x.namesOpen = true })})
	case i18n.T("ribbon.toolbar.zoom"):
		var items []widget.MenuItem
		for _, pct := range []int{50, 75, 100, 125, 150, 200} {
			items = append(items, m(fmt.Sprintf("%d%%", pct), "", func() { s.ws.SetZoom(x.doc.ID, pct) }))
		}
		return items
	}
	return nil
}

func (s *Shell) xlsColorMenu(x *xlsDocument, fill bool) []widget.MenuItem {
	var items []widget.MenuItem
	for _, v := range [][2]string{{i18n.T("settings.automatic"), ""}, {i18n.T("word.commands.black"), "1F2328"}, {i18n.T("word.appearance.white"), "FFFFFF"}, {i18n.T("ribbon.toolbar.green"), "1F9D55"}, {i18n.T("ribbon.toolbar.blue"), "2B6CF0"}, {i18n.T("word.commands.red"), "E5484D"}, {i18n.T("word.commands.yellow"), "FFC800"}, {i18n.T("slides.menus.orange"), "E8590C"}, {i18n.T("word.commands.purple"), "7C5CFF"}, {i18n.T("sheet.menus.lightGreen"), "E9F5EE"}} {
		name, hex := v[0], v[1]
		if fill && hex == "" {
			name = i18n.T("sheet.menus.noFill")
		}
		swatch := xlsColor(hex, s.palette().Panel)
		items = append(items, widget.MenuItem{Label: name, Swatch: &swatch, Run: func() {
			if fill {
				x.colorFill = hex
				xlsToast(x.runCommand("x:fill", ""))
			} else {
				x.colorInk = hex
				xlsToast(x.runCommand("x:color", ""))
			}
		}})
	}
	return items
}

func (s *Shell) xlsConditionMenu(x *xlsDocument) []widget.MenuItem {
	ws, _ := x.current()
	dialog := func(k sheet.CondKind, label string) widget.MenuItem {
		return widget.MenuItem{Label: label, Run: func() { x.openCondition(k, label) }}
	}
	var bars []widget.MenuItem
	for _, item := range [][2]string{{i18n.T("ribbon.toolbar.blue"), "5B9BD5"}, {i18n.T("ribbon.toolbar.green"), "63BE7B"}, {i18n.T("word.commands.red"), "F8696B"}, {i18n.T("slides.menus.orange"), "FFB628"}} {
		swatch := xlsColor(item[1], s.palette().XLS)
		bars = append(bars, widget.MenuItem{Label: item[0], Swatch: &swatch, Run: func() {
			xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondDataBar, MaxColor: item[1]}))
		}})
	}
	clears := []widget.MenuItem{
		{Label: i18n.T("sheet.menus.clearRulesFromSelectedCells"), Run: func() {
			rng := x.conditionRegion()
			xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name(), Rng: &rng}))
		}},
		{Label: i18n.T("sheet.menus.clearRulesFromEntireSheet"), Run: func() { xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name()})) }},
	}
	return s.xlsAdvancedConditionMenu(x, []widget.MenuItem{
		{Label: i18n.T("sheet.menus.highlightCellsRules"), Icon: "cond", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				dialog(sheet.CondGreater, i18n.T("sheet.menus.greaterThan")), dialog(sheet.CondLess, i18n.T("sheet.menus.lessThan")), dialog(sheet.CondBetween, i18n.T("sheet.menus.between")), dialog(sheet.CondEqual, i18n.T("sheet.menus.equalTo")), dialog(sheet.CondTextContains, i18n.T("sheet.menus.textThatContains")), dialog(sheet.CondDuplicate, i18n.T("sheet.menus.duplicateValues")),
			}
		}},
		{Label: i18n.T("sheet.advancedcondition.topBottomRules"), Icon: "sort", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{dialog(sheet.CondTop, i18n.T("sheet.menus.top10Items"))}
		}},
		{Label: i18n.T("sheet.advancedcondition.dataBars"), Icon: "chart", Sub: func() []widget.MenuItem { return bars }},
		{Label: i18n.T("sheet.advancedcondition.colorScales"), Icon: "fill", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("sheet.menus.greenYellowRed"), Run: func() {
					xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "F8696B", MidColor: "FFEB84", MaxColor: "63BE7B"}))
				}},
				{Label: i18n.T("sheet.menus.redYellowGreen"), Run: func() {
					xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "63BE7B", MidColor: "FFEB84", MaxColor: "F8696B"}))
				}},
			}
		}},
		{Separator: true}, dialog(sheet.CondGreater, i18n.T("sheet.menus.newRule")),
		{Label: i18n.T("sheet.menus.clearRules"), Icon: "clear", Sub: func() []widget.MenuItem { return clears }},
		{Label: i18n.T("sheet.menus.manageRules"), Run: func() { x.conditions.manager = true }},
	})
}

func (x *xlsDocument) tableStyle(dark, light string) error {
	ws, _ := x.current()
	r := x.dataRegion()
	var ops []sheet.Op
	for row := r.Start.Row; row <= r.End.Row; row++ {
		region := xlsRange(row, r.Start.Col, row, r.End.Col)
		fill, ink := "", ""
		bold := row == r.Start.Row && dark != ""
		if bold {
			fill, ink = dark, "FFFFFF"
		} else if (row-r.Start.Row)%2 == 1 {
			fill = light
		}
		ops = append(ops, sheet.SetStyle{Sheet: ws.Name(), Rng: region, Patch: sheet.StylePatch{Fill: xlsPtr(fill), FontColor: xlsPtr(ink), Bold: xlsPtr(bold)}})
	}
	return x.mutate(ops...)
}

func (x *xlsDocument) fillSelected(direction sheet.Dir) error {
	_, view := x.current()
	top, left, bottom, right := view.Primary().Limits()
	var source sheet.Range
	var count int
	switch direction {
	case sheet.Down:
		if top == bottom && top > 0 {
			top--
		}
		source, count = xlsRange(top, left, top, right), bottom-top
	case sheet.Right:
		if left == right && left > 0 {
			left--
		}
		source, count = xlsRange(top, left, bottom, left), right-left
	case sheet.Up:
		if top == bottom && bottom+1 < sheet.MaxRows {
			bottom++
		}
		source, count = xlsRange(bottom, left, bottom, right), bottom-top
	case sheet.Left:
		if left == right && right+1 < sheet.MaxCols {
			right++
		}
		source, count = xlsRange(top, right, bottom, right), right-left
	}
	if count <= 0 {
		return i18n.Error("sheet.menus.selectARangeToFill")
	}
	return x.fillWith(source, direction, count, sheet.FillCopies)
}

func (s *Shell) xlsGridMenu(c *ui.Context, x *xlsDocument, at geom.Point, cell *sheet.Ref) {
	items := []widget.MenuItem{
		{Label: i18n.T("ribbon.toolbar.cut"), Icon: "cut", Shortcut: "⌘X", Run: func() { s.copyXLS(c, x, true) }},
		{Label: i18n.T("ribbon.toolbar.copy"), Icon: "copy", Shortcut: "⌘C", Run: func() { s.copyXLS(c, x, false) }},
		{Label: i18n.T("ribbon.toolbar.paste"), Icon: "paste", Shortcut: "⌘V", Run: func() { s.pasteXLS(c, x, false) }},
		{Label: i18n.T("sheet.menus.pasteSpecial"), Run: func() { s.pasteXLS(c, x, true) }}, {Separator: true},
		{Label: i18n.T("ribbon.toolbar.insert"), Icon: "insrow", Sub: func() []widget.MenuItem { return s.xlsMenu(c, x, i18n.T("ribbon.toolbar.insert")) }},
		{Label: i18n.T("ribbon.toolbar.delete"), Icon: "delrow", Sub: func() []widget.MenuItem { return s.xlsMenu(c, x, i18n.T("ribbon.toolbar.delete")) }},
		{Label: i18n.T("sheet.menus.clearContents"), Run: func() { xlsToast(x.deleteValues()) }},
		{Label: i18n.T("sheet.menus.formatCells"), Icon: "grid", Run: func() { x.openFormat(0) }},
	}
	items = append(items, s.xlsAIContextItems(x, cell)...)
	widget.OpenMenu(c, "xls-grid-menu", s.xlsObjectCellMenu(x, x.xlsValidationChoicesMenu(items)), at)
}
