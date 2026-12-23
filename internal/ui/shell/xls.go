package shell

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type xlsDocument struct {
	fontsReplaced       bool
	doc                 *workspace.Doc
	book                *sheet.Workbook
	openError           error
	symbols             map[xlsSymbolKey][]paint.Op
	views               map[string]*xlsSheetView
	aggregate           string
	gridID              ui.ID
	addressFocus        bool
	dragTab             string
	dragStart           geom.Point
	renameTab           string
	renameFocus         bool
	deleteTab           string
	deleteOpen          bool
	edit                *xlsEditing
	functions           xlsFunctions
	calcPost            func(func())
	calculating         bool
	calcAgain           bool
	calcStatus          string
	pendingEdits        []xlsPendingEdit
	clip                *xlsClipboard
	pasteDialog         xlsPasteDialog
	series              xlsSeriesDialog
	format              xlsCellDialog
	review              xlsReviewState
	readingColor        xlsReadingColor
	tableBatch          xlsTableBatchDialog
	outlineSettings     xlsOutlineSettings
	sort                xlsSortDialog
	filter              xlsFilterPane
	conditions          xlsConditions
	find                xlsFind
	painter             *sheet.Style
	hideFormulaBar      bool
	pendingFormula      string
	recentFunctions     []string
	colorFill, colorInk string
	size                xlsSizeDialog
	structure           xlsStructureDialog
	textColumns         xlsTextColumns
	traceDialog         xlsTraceDialog
	namesOpen           bool
	chartDialog         xlsChartDialog
	objectDialog        xlsObjectDialog
	shapeInsert         xlsShapeInsert
	advanced            xlsAdvanced
	protection          xlsProtection
	groupSheets         bool
	source              xlsSource
	save                xlsSaveState
	printView           xlsPrintView
	calcWait            chan struct{}
	afterCalc           func()
	editorFont          string
	renameValueState    *ui.Signal[string]
	addressState        *ui.Signal[string]
	editRevision        *ui.Signal[struct{}]
	editKeysRevision    *ui.Signal[struct{}]
	selectionRevision   *ui.Signal[struct{}]
}

func (d *xlsDocument) addressSignal() *ui.Signal[string] {
	return formSignal(&d.addressState)
}

func (d *xlsDocument) renameValueSignal() *ui.Signal[string] {
	return formSignal(&d.renameValueState)
}

type xlsSheetView struct {
	sheetview.View
	sheetview.Selection
	viewportRevision                     *ui.Signal[struct{}]
	gridRevision                         *ui.Signal[struct{}]
	grid                                 sheetview.Grid
	dragArea                             sheetview.Area
	fill                                 *xlsFillDrag
	hideGrid, showFormulas, eye          bool
	pageBreakPreview, showNotes, reading bool
	breakPages                           []sheet.Range
	precedentTrace, dependentTrace       []sheet.Range
	readingTint                          string
	visibleNotes                         map[sheet.Ref]bool
	invalidCells                         []sheet.Ref
	resize                               *xlsResizeDrag
	textCache                            map[xlsTextKey]*text.Layout
	numericGlyphs                        []paint.Glyph
	chartID                              string
	chartDrag                            xlsChartDrag
	bar                                  *xlsBarDrag
}

type xlsScrollPosition struct {
	row, col int
	x, y     float32
}

func (v *xlsSheetView) scrollPosition() xlsScrollPosition {
	return xlsScrollPosition{v.ScrollRow, v.ScrollCol, v.OffsetX, v.OffsetY}
}

func (v *xlsSheetView) publishScroll(before xlsScrollPosition) {
	if before != v.scrollPosition() {
		formSignal(&v.viewportRevision).Notify()
	}
}

func (s *Shell) activeXLS() *xlsDocument {
	x, _ := s.ws.Active().Payload.(*xlsDocument)
	return x
}

func xlsRibbonHit(c *ui.Context, box *ui.Box, name string, disabled bool, hover color.NRGBA, xls bool) ui.Interaction {
	if xls && disabled {
		box.Semantics(a11y.RoleButton, name).A11yState(a11y.Disabled)
		return box.Interact(input.CursorDefault)
	}
	return buttonHit(c, box, name, disabled, hover)
}

func newXLSDocument(d *workspace.Doc, book *sheet.Workbook) *xlsDocument {
	return &xlsDocument{doc: d, book: book, views: make(map[string]*xlsSheetView)}
}

func (x *xlsDocument) current() (*sheet.Sheet, *xlsSheetView) {
	ws := x.book.ActiveSheet()
	view := x.views[ws.Name()]
	if view == nil {
		view = &xlsSheetView{}
		_ = view.GoTo(ws, "A1")
		x.views[ws.Name()] = view
	}
	return ws, view
}

func (x *xlsDocument) updateSelection() {
	ws, view := x.current()
	x.aggregate = view.Aggregate(ws).Status()
	formSignal(&x.selectionRevision).Notify()
}

func (x *xlsDocument) mutate(ops ...sheet.Op) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	if err := x.book.Do(ops...); err != nil {
		return err
	}
	x.doc.Dirty = x.book.Dirty()
	for _, view := range x.views {
		view.breakPages = nil
	}
	x.updateSelection()
	return nil
}

func (x *xlsDocument) sheetNames() []string {
	sheets := x.book.Sheets()
	names := make([]string, 0, len(sheets))
	for _, ws := range sheets {
		if x.book.SheetVisible(ws.Name()) {
			names = append(names, ws.Name())
		}
	}
	return names
}

func (x *xlsDocument) tabPosition(at int) int {
	visible := 0
	sheets := x.book.Sheets()
	for i, ws := range sheets {
		if x.book.SheetVisible(ws.Name()) {
			if visible == at {
				return i
			}
			visible++
		}
	}
	return len(sheets)
}

func (x *xlsDocument) switchSheet(name string) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	if err := x.book.SetActiveSheet(name); err != nil {
		return err
	}
	if x.edit != nil && !strings.EqualFold(x.edit.sheetName, name) {
		x.edit.fromBar, x.edit.focus = true, true
	}
	x.updateSelection()
	return nil
}

func (x *xlsDocument) addSheet(at int) error {
	n := len(x.book.Sheets()) + 1
	name := "Sheet" + strconv.Itoa(n)
	for x.book.Sheet(name) != nil {
		n++
		name = "Sheet" + strconv.Itoa(n)
	}
	ops := []sheet.Op{sheet.AddSheet{Name: name}}
	if pos := x.tabPosition(at); pos < len(x.book.Sheets()) {
		ops = append(ops, sheet.MoveSheet{Name: name, Index: pos})
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	return x.switchSheet(name)
}

func (x *xlsDocument) renameSheet(from, to string) error {
	to = strings.TrimSpace(to)
	if to == from || to == "" {
		return nil
	}
	if err := x.mutate(sheet.RenameSheet{From: from, To: to}); err != nil {
		return err
	}
	if view := x.views[from]; view != nil {
		x.views[to] = view
		delete(x.views, from)
	}
	return nil
}

func (x *xlsDocument) colorSheet(name, rgb string) error {
	return x.mutate(sheet.SetTabColor{Sheet: name, RGB: rgb})
}

func (x *xlsDocument) moveSheet(name string, to int) error {
	return x.mutate(sheet.MoveSheet{Name: name, Index: x.tabPosition(to)})
}

func (x *xlsDocument) deleteSheet(name string) error {
	if len(x.sheetNames()) < 2 {
		return i18n.Error("sheet.atLeastOneWorksheetMustRemainVisible")
	}
	if err := x.mutate(sheet.DeleteSheet{Name: name}); err != nil {
		return err
	}
	delete(x.views, name)
	return nil
}

func (x *xlsDocument) duplicateSheet(from string, at int) error {
	name := ""
	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		runes := []rune(from)
		name = string(runes[:min(len(runes), 31-len(suffix))]) + suffix
		if x.book.Sheet(name) == nil {
			break
		}
	}
	ops := []sheet.Op{sheet.DuplicateSheet{From: from, Name: name}}
	if pos := x.tabPosition(at); pos < len(x.book.Sheets()) {
		ops = append(ops, sheet.MoveSheet{Name: name, Index: pos})
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	return x.switchSheet(name)
}

func (x *xlsDocument) hideSheet(name string) error {
	names := x.sheetNames()
	if len(names) < 2 {
		return i18n.Error("sheet.atLeastOneWorksheetMustRemainVisible")
	}
	if x.book.ActiveSheet().Name() == name {
		next := names[0]
		if next == name {
			next = names[1]
		}
		if err := x.switchSheet(next); err != nil {
			return err
		}
	}
	return x.mutate(sheet.SetSheetVisible{Name: name})
}

func (x *xlsDocument) revealSheets() error {
	var ops []sheet.Op
	for _, ws := range x.book.Sheets() {
		if !x.book.SheetVisible(ws.Name()) {
			ops = append(ops, sheet.SetSheetVisible{Name: ws.Name(), Visible: true})
		}
	}
	return x.mutate(ops...)
}

func (s *Shell) drawSheet(c *ui.Context, d *workspace.Doc) {
	x, _ := d.Payload.(*xlsDocument)
	if x == nil {
		var book *sheet.Workbook
		var err error
		if d.Path == "" {
			book = sheet.NewWorkbook()
		} else {
			book, err = sheet.Open(context.Background(), d.Path)
		}
		x = newXLSDocument(d, book)
		x.openError = err
		if d.Path != "" && err == nil {
			x.source, _ = readXLSSource(d.Path)
		}
		d.Payload = x
		widget.Changed(c)
	}
	if x.openError != nil {
		ui.Row(c, func() {
			label(c, i18n.T("word.couldnTOpenTheFile")+x.openError.Error(), 13, s.palette().Err)
		}, layout.Grow(1), layout.Center(), layout.Middle()).Bg(s.palette().Panel)
		return
	}
	x.calcPost = s.pdf.post
	ui.Scope(c, "worksheet-edit-keys", func() {
		formSignal(&x.editKeysRevision).Get(c)
		s.xlsEditCommands(c, x)
	})
	ui.ConfigProvider(c).Dark(s.palette().Panel.R < 100).PrimaryColor(s.palette().XLS).Body(func() {
		if width := s.aiSidebarWidth(c, d); width > 0 {
			ui.Row(c, func() {
				ui.Column(c, func() { s.drawXLSBody(c, x) }, layout.Grow(1), layout.MinW(0), layout.MinH(0))
				s.drawAISidebar(c, d, width)
			}, layout.Grow(1), layout.MinH(0))
			return
		}
		s.drawXLSBody(c, x)
	})
}

func (s *Shell) drawXLSBody(c *ui.Context, x *xlsDocument) {
	ui.Key(c, x.doc.ID, func() {
		x.warmXLSEditor(c)
		if x.pendingFormula != "" {
			value := x.pendingFormula
			x.pendingFormula = ""
			s.beginXLSEdit(c, x, &value, false)
		}
		s.drawXLSFind(c, x)
		s.drawXLSSpeech(c, x)
		if !x.hideFormulaBar {
			s.drawXLSFormulaBar(c, x)
		}
		s.drawXLSGrid(c, x)
		s.drawXLSTabs(c, x)
		s.drawXLSFunctions(c, x)
		s.drawXLSPaste(c, x)
		s.drawXLSSeries(c, x)
		s.drawXLSFormat(c, x)
		s.drawXLSSort(c, x)
		s.drawXLSFilter(c, x)
		s.drawXLSConditions(c, x)
		s.drawXLSSize(c, x)
		s.drawXLSStructure(c, x)
		s.drawXLSAdvanced(c, x)
		s.drawXLSProofingLanguage(c, x)
		s.drawXLSReadingColor(c, x)
		s.drawXLSTableBatch(c, x)
		s.drawXLSOutlineSettings(c, x)
		s.drawXLSChartDialog(c, x)
		s.drawXLSObjectDialog(c, x)
		s.drawXLSShapeGallery(c, x)
		s.drawXLSProtection(c, x)
		s.drawXLSTextColumns(c, x)
		s.drawXLSTrace(c, x)
	})
}

func (s *Shell) drawXLSFormulaBar(c *ui.Context, x *xlsDocument) {
	formSignal(&x.selectionRevision).Get(c)
	ws, view := x.current()
	p := s.palette()
	if !x.addressFocus {
		x.addressSignal().Set(view.Address())
	}
	ui.Row(c, func() {
		ui.StackBox(c, func() {
			address := ui.Input(c, x.addressSignal()).Width(96).Size(ui.Small).Bg(p.Panel).A11yLabel(i18n.T("sheet.nameBox")).
				Layout(layout.H(24), layout.Shrink(0))
			address.Changed()
			x.addressFocus = address.Focused()
			if address.Submitted() {
				if err := view.GoTo(ws, x.addressSignal().Peek()); err != nil {
					widget.Toast(err.Error())
				} else {
					before := view.scrollPosition()
					view.Reveal(view.Active())
					view.publishScroll(before)
					x.updateSelection()
				}
				c.SetFocus(x.gridID)
			}
			names := ui.Row(c, func() { chevron(c, p.Ink4) }, layout.Abs(layout.Unset, 1, 1, 1),
				layout.W(17), layout.Center(), layout.Middle())
			if buttonHit(c, names, i18n.T("shell.properties.name"), false, p.Hover).Clicked {
				r := names.Rect()
				widget.OpenMenu(c, "xls-names", s.xlsMenu(c, x, i18n.T("ribbon.toolbar.nameManager")), geom.Pt(r.X, r.Bottom()+3))
			}
		}, layout.W(96), layout.H(24), layout.Shrink(0))
		ui.Row(c, func() {
			for i, icon := range []string{"x", "check", "fx"} {
				formSignal(&x.editRevision).Get(c)
				disabled := i < 2 && x.edit == nil
				ink := p.Ink3
				if disabled {
					ink = xlsTint(p.Panel, ink, .45)
				}
				button := ui.Row(c, func() {
					if icon == "fx" {
						label(c, "fx", 14.7, p.Ink3).FontFamily("Georgia, serif").Italic()
					} else {
						s.symbol(c, icon, 14, ink)
					}
				}, layout.Size(22, 22), layout.Center(), layout.Middle())
				hit := xlsRibbonHit(c, button, []string{i18n.T("pdf.print.cancel"), i18n.T("pdf.sign.type"), "fx"}[i], disabled, p.Hover, true)
				if i == 2 {
					s.controlTip(c, button, hit, i18n.T("ribbon.toolbar.insertFunction"), "⇧F3", "")
				}
				if hit.Clicked {
					switch i {
					case 0:
						s.finishXLSEdit(c, x, false)
					case 1:
						s.finishXLSEdit(c, x, true)
					case 2:
						x.openFunctions("")
					}
				}
			}
			ui.Div(c, layout.Size(1, 22)).Bg(p.Line)
		}, layout.Gap(1), layout.PadVH(0, 4), layout.Middle())
		ui.Scope(c, "worksheet-formula-field", func() {
			formSignal(&x.selectionRevision).Get(c)
			s.drawXLSFormulaField(c, x, ws, view)
		})
		s.drawXLSAIFormulaButton(c, x)
	}, layout.H(34), layout.Shrink(0), layout.Middle(), layout.Gap(6), layout.PadVH(0, 8)).
		Bg(p.Panel).PaintOver(func(l *paint.List, r geom.Rect) {
		l.Fill(geom.R(r.X, r.Bottom()-1, r.W, 1), geom.Rad(0), p.Line)
	})
}

func (s *Shell) drawXLSTabs(c *ui.Context, x *xlsDocument) {
	p := s.palette()
	names := x.sheetNames()
	active := x.book.ActiveSheet().Name()
	index := slices.Index(names, active)
	ui.Row(c, func() {
		ui.Row(c, func() {
			for i, nav := range []struct {
				icon, label string
				index       int
			}{{"first", i18n.T("sheet.firstWorksheet"), 0}, {"prev", i18n.T("sheet.previousWorksheet"), max(0, index-1)},
				{"next", i18n.T("sheet.nextWorksheet"), min(len(names)-1, index+1)}, {"last", i18n.T("sheet.lastWorksheet"), len(names) - 1}} {
				ui.Key(c, i, func() {
					box := ui.Row(c, func() { s.symbol(c, nav.icon, 13, p.Ink3) },
						layout.Size(20, 20), layout.Center(), layout.Middle()).Radius(4)
					if buttonHit(c, box, nav.label, false, p.Hover).Clicked {
						xlsToast(x.switchSheet(names[nav.index]))
					}
				})
			}
		}, layout.Gap(1), layout.Middle(), layout.PadSE(0, 0, 6))
		ui.ScrollH(c, func() {
			ui.Row(c, func() {
				for i, name := range names {
					ui.Key(c, name, func() { s.drawXLSTab(c, x, name, name == active || x.groupSheets, i, len(names)) })
				}
			}, layout.Gap(1), layout.H(29))
		}, layout.H(29), layout.MinW(0))
		add := ui.Row(c, func() { label(c, "＋", 14, p.Ink3) }, layout.H(28), layout.PadVH(0, 10), layout.Middle())
		if buttonHit(c, add, i18n.T("sheet.newWorksheet"), false, p.Hover).Clicked {
			xlsToast(x.addSheet(len(names)))
			widget.Changed(c)
		}
	}, layout.H(30), layout.Shrink(0), layout.Middle(), layout.Gap(1), layout.PadVH(0, 6)).
		Bg(p.Panel2).Clip().Paint(func(l *paint.List, r geom.Rect) {
		l.Fill(geom.R(r.X, r.Y, r.W, 1), geom.Rad(0), p.Line)
	})
	if x.deleteOpen {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("sheet.deleteWorksheet"), OK: i18n.T("ribbon.toolbar.delete"),
			Body: func(c *ui.Context, _ int) {
				ui.Text(c, fmt.Sprintf(i18n.T("sheet.permanentlyDeleteWorksheetFormulasThatReferToIt"), x.deleteTab))
			},
			OnOK: func() bool {
				err := x.deleteSheet(x.deleteTab)
				xlsToast(err)
				return err == nil
			},
		}, &x.deleteOpen)
	}
}

func (s *Shell) drawXLSTab(c *ui.Context, x *xlsDocument, name string, active bool, index, count int) {
	p := s.palette()
	ink := p.Ink2
	if active {
		ink = p.XLS
	}
	box := ui.Row(c, func() {
		if x.renameTab == name {
			in := ui.Input(c, x.renameValueSignal()).Width(90).Size(ui.Small).A11yLabel(i18n.T("sheet.renameWorksheet"))
			in.Changed()
			if x.renameFocus {
				in.Focus().SelectAll()
				x.renameFocus = false
			} else if in.Submitted() || !in.Focused() {
				xlsToast(x.renameSheet(name, x.renameValueSignal().Peek()))
				x.renameTab = ""
				widget.Changed(c)
			}
			for _, key := range c.KeysFor(in.ID()) {
				if key.Down && key.Key == input.KeyEscape {
					x.renameTab = ""
					widget.Changed(c)
				}
			}
		} else {
			title := label(c, name, 12.5, ink)
			if active {
				title.Strong()
			}
		}
	}, layout.H(29), layout.PadVH(0, 14), layout.Middle(), layout.Shrink(0))
	rgb := x.book.TabColor(name)
	box.Semantics(a11y.RoleTab, name).PaintOver(func(l *paint.List, r geom.Rect) {
		if active {
			l.Fill(geom.R(r.X, r.Bottom()-2, r.W, 2), geom.Rad(0), p.XLS)
		}
		if rgb != "" {
			l.Fill(geom.R(r.X+6, r.Bottom()-3, max(0, r.W-12), 3), geom.Rad(1), xlsColor(rgb, p.XLS))
		}
	})
	if active {
		box.A11yState(a11y.Selected).Bg(p.Panel)
	}
	hit := box.Focusable(input.CursorPointer)
	if hit.Hovered() && !active {
		box.Bg(p.Hover)
	}
	if hit.Clicked && x.dragTab == "" && x.renameTab == "" {
		x.groupSheets = false
		xlsToast(x.switchSheet(name))
		widget.Changed(c)
	}
	for _, e := range c.PointerEvents() {
		if e.Button != input.ButtonLeft {
			continue
		}
		if e.Kind == input.Press && box.Rect().Contains(e.Pos) && x.renameTab == "" {
			if e.Clicks >= 2 {
				x.startRename(name)
			} else {
				x.dragTab, x.dragStart = name, e.Pos
			}
		}
		if e.Kind == input.Release && box.Rect().Contains(e.Pos) && x.dragTab != "" {
			if x.dragTab != name && xlDistance(x.dragStart, e.Pos) > 4 {
				xlsToast(x.moveSheet(x.dragTab, index))
			} else {
				x.groupSheets = false
				xlsToast(x.switchSheet(name))
			}
			widget.Changed(c)
		}
	}
	if pos, ok := c.ContextMenuFor(box.ID()); ok {
		widget.OpenMenu(c, "xls-sheet-tab", xlsTabMenu(x, name, index, count), pos)
	}
	if index == count-1 {
		for _, e := range c.PointerEvents() {
			if e.Kind == input.Release {
				x.dragTab = ""
			}
		}
	}
}

func xlDistance(a, b geom.Point) float32 {
	return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y)
}

func (x *xlsDocument) startRename(name string) {
	{
		var nextRenameTab string
		var nextRenameValue string
		var nextRenameFocus bool
		nextRenameTab, nextRenameValue, nextRenameFocus = name, name, true
		x.renameTab = nextRenameTab
		x.renameValueSignal().Set(nextRenameValue)
		x.renameFocus = nextRenameFocus
	}
}

func xlsTabMenu(x *xlsDocument, name string, index, count int) []widget.MenuItem {
	colors := make([]widget.MenuItem, 0, 7)
	for _, v := range []struct{ label, hex string }{
		{i18n.T("ribbon.toolbar.green"), "1F9D55"}, {i18n.T("ribbon.toolbar.blue"), "2B6CF0"}, {i18n.T("word.commands.red"), "E5484D"},
		{i18n.T("slides.menus.orange"), "E8590C"}, {i18n.T("word.commands.yellow"), "F5C46B"}, {i18n.T("word.commands.purple"), "7C5CFF"},
	} {
		swatch := xlsColor(v.hex, color.NRGBA{})
		colors = append(colors, widget.MenuItem{Label: v.label, Swatch: &swatch, Run: func() { xlsToast(x.colorSheet(name, v.hex)) }})
	}
	colors = append(colors, widget.MenuItem{Label: i18n.T("word.commands.noColor"), Run: func() { xlsToast(x.colorSheet(name, "")) }})
	protection := i18n.T("sheet.protectSheet")
	if ws := x.book.Sheet(name); ws != nil && ws.Protected() {
		protection = i18n.T("sheet.unprotectSheet")
	}
	group := i18n.T("sheet.selectAllSheets")
	if x.groupSheets {
		group = i18n.T("sheet.ungroupSheets")
	}
	return []widget.MenuItem{
		{Label: i18n.T("sheet.insertWorksheet"), Icon: "inspage", Run: func() { xlsToast(x.addSheet(index + 1)) }},
		{Label: i18n.T("sheet.deleteWorksheet"), Icon: "delpage", Disabled: count < 2, Run: func() { x.deleteTab, x.deleteOpen = name, true }},
		{Label: i18n.T("sheet.rename"), Icon: "text", Run: func() { x.startRename(name) }},
		{Label: i18n.T("sheet.createACopy"), Icon: "dup", Run: func() { xlsToast(x.duplicateSheet(name, index+1)) }},
		{Separator: true},
		{Label: i18n.T("sheet.tabColor"), Icon: "fill", Sub: func() []widget.MenuItem { return colors }},
		{Label: i18n.T("sheet.hideSheet"), Icon: "eye", Disabled: count < 2, Run: func() { xlsToast(x.hideSheet(name)) }},
		{Label: i18n.T("sheet.unhide"), Disabled: count == len(x.book.Sheets()), Run: func() { xlsToast(x.revealSheets()) }},
		{Separator: true},
		{Label: protection, Icon: "lock", Run: func() { x.openProtection(name) }},
		{Label: group, Disabled: count < 2, Run: func() { x.groupSheets = !x.groupSheets }},
	}
}

func xlsToast(err error) {
	if err != nil {
		widget.Toast(err.Error())
	}
}
