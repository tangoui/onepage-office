package shell

import (
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
	"onepage-office/internal/ui/widget"
)

type xlsTextColumns struct {
	sheet, delimiter string
	widths           string
	fixed            bool
	region           sheet.Range
	form             *ui.Signal[xlsTextColumnsFormValues]
}

type xlsTextColumnsFormValues struct {
	open      bool
	overwrite bool
}

func (d *xlsTextColumns) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsTextColumnsFormValues) *bool { return &v.open })
}

func (d *xlsTextColumns) overwriteSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsTextColumnsFormValues) *bool { return &v.overwrite })
}

func (x *xlsDocument) openTextColumns() {
	ws, v := x.current()
	x.textColumns = xlsTextColumns{sheet: ws.Name(), region: v.Primary(), delimiter: "sheet.m6.comma", form: ui.NewSignal(xlsTextColumnsFormValues{open: true})}
}

func (s *Shell) drawXLSTextColumns(c *ui.Context, x *xlsDocument) {
	d := &x.textColumns
	if !d.openSignal().Get(c) {
		return
	}
	title := "ribbon.toolbar.textToColumns"
	if d.fixed {
		title = "sheet.dropdown.advancedSplit"
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T(title), 430, func() {
		ui.Column(c, func() {
			if d.fixed {
				s.xlsFieldValue(c, i18n.T("sheet.m6.widths"), func() string { return d.widths }, func(next string) { d.widths = next }, nil)
			} else {
				s.xlsFieldValue(c, i18n.T("sheet.m6.delimiter"), func() string { return d.delimiter }, func(next string) { d.delimiter = next },
					localizedChoices("sheet.m6.comma", "sheet.m6.semicolon", "sheet.m6.tab", "sheet.m6.pipe", "sheet.m6.space"))
			}
			ui.Checkbox(c, i18n.T("sheet.ribbon.overwrite"), d.overwriteSignal()).Changed()
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		ws, _ := x.current()
		if ws.Name() != d.sheet {
			return i18n.Error("sheet.ribbon.selectionChanged")
		}
		delimiter := map[string]rune{
			"sheet.m6.comma": ',', "sheet.m6.semicolon": ';', "sheet.m6.tab": '\t',
			"sheet.m6.pipe": '|', "sheet.m6.space": ' ',
		}[d.delimiter]
		if d.fixed {
			opts, err := (&xlsExternalData{mode: "fixed", widths: d.widths}).textOptions()
			if err != nil {
				return err
			}
			return x.splitTextColumnFields(d.region, 0, opts.Widths, d.overwriteSignal().Peek())
		}
		return x.splitTextColumns(d.region, delimiter, d.overwriteSignal().Peek())
	})
}

func (x *xlsDocument) splitTextColumns(region sheet.Range, delimiter rune, overwrite bool) error {
	return x.splitTextColumnFields(region, delimiter, nil, overwrite)
}

func (x *xlsDocument) splitTextColumnFields(region sheet.Range, delimiter rune, widths []int, overwrite bool) error {
	ws, _ := x.current()
	top, left, bottom, right := region.Limits()
	if left != right {
		return i18n.Error("sheet.ribbon.selectOneColumn")
	}
	var ops []sheet.Op
	var failure error
	ws.Iter(xlsRange(top, left, bottom, right), func(row, col int, cell sheet.Cell) bool {
		if cell.Value.Kind != sheet.String || cell.Formula != "" || cell.Value.Str == "" {
			return true
		}
		values, err := sheet.SplitTextFields(cell.Value.Str, delimiter, widths)
		if err != nil {
			failure = err
			return false
		}
		if len(values) < 2 {
			return true
		}
		if len(values) > sheet.MaxCols-col {
			failure = i18n.Error("sheet.commands.theResultIsOutsideTheWorksheetBounds")
			return false
		}
		cells := make([]sheet.Cell, len(values))
		for offset, value := range values {
			target := ws.Cell(row, col+offset)
			if offset != 0 && !overwrite && (target.Value.Kind != sheet.Empty || target.Formula != "") {
				failure = i18n.Error("sheet.ribbon.splitOverlap")
				return false
			}
			cells[offset] = sheet.Cell{StyleID: target.StyleID}
			if value != "" {
				cells[offset].Value = sheet.Value{Kind: sheet.String, Str: value}
			}
		}
		ops = append(ops, sheet.SetCells{Sheet: ws.Name(), At: sheet.Ref{Row: row, Col: col}, Cells: [][]sheet.Cell{cells}})
		return true
	})
	if failure != nil {
		return failure
	}
	if len(ops) == 0 {
		return nil
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

type xlsTraceDialog struct {
	open   bool
	title  string
	ranges []sheet.Range
}

func (x *xlsDocument) traceXLSReferences(precedents bool) error {
	ws, view := x.current()
	active := view.Active()
	title := "sheet.ribbon.dependents"
	refs := make([]sheet.Range, 0)
	if precedents {
		title = "sheet.ribbon.precedents"
		for _, token := range formula.Refs(ws.Cell(active.Row, active.Col).Formula) {
			region := token.Ref
			if region.Start.Sheet == "" {
				region.Start.Sheet = ws.Name()
			}
			refs = append(refs, region)
		}
	} else {
		for _, source := range x.book.Sheets() {
			rows, cols := source.Bounds()
			source.Iter(xlsRange(0, 0, rows-1, cols-1), func(row, col int, cell sheet.Cell) bool {
				for _, token := range formula.Refs(cell.Formula) {
					target := token.Ref.Start.Sheet
					if target == "" {
						target = source.Name()
					}
					if strings.EqualFold(target, ws.Name()) && intersectsXLS(token.Ref, sheet.Range{Start: active, End: active}) {
						at := sheet.Ref{Sheet: source.Name(), Row: row, Col: col}
						refs = append(refs, sheet.Range{Start: at, End: at})
						break
					}
				}
				return true
			})
		}
	}
	var traces []sheet.Range
	for _, region := range refs {
		if strings.EqualFold(region.Start.Sheet, ws.Name()) {
			traces = append(traces, xlsRange(region.Start.Row, region.Start.Col, region.End.Row, region.End.Col))
		}
	}
	if precedents {
		view.precedentTrace = traces
	} else {
		view.dependentTrace = traces
	}
	x.traceDialog = xlsTraceDialog{open: true, title: title, ranges: refs}
	return nil
}

func (s *Shell) drawXLSTrace(c *ui.Context, x *xlsDocument) {
	d := &x.traceDialog
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T(d.title), Width: 440, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Scroll(c, func() {
				if len(d.ranges) == 0 {
					ui.Text(c, i18n.T("sheet.ribbon.noReferences"))
				}
				for index, region := range d.ranges {
					ui.Key(c, index, func() {
						if ui.Button(c, xlsAdvancedRange(region)).Clicked() {
							if err := x.goToTrace(region); err != nil {
								xlsToast(err)
							} else {
								d.open = false
							}
						}
					})
				}
			}, layout.H(min(230, 36*float32(max(1, len(d.ranges))))), layout.Pad(10))
		},
	}, &d.open)
}

func (x *xlsDocument) goToTrace(region sheet.Range) error {
	if !x.book.SheetVisible(region.Start.Sheet) {
		return i18n.Error("sheetview.theSelectedCellIsHidden")
	}
	if err := x.switchSheet(region.Start.Sheet); err != nil {
		return err
	}
	ws, view := x.current()
	region.Start.Sheet, region.End.Sheet = "", ""
	if err := view.GoTo(ws, xlsAdvancedRange(region)); err != nil {
		return err
	}
	view.Reveal(view.Active())
	x.updateSelection()
	return nil
}

func (x *xlsDocument) moveXLSNote(next bool) error {
	ws, view := x.current()
	notes := x.book.SheetNotes(ws.Name())
	var addresses []int
	for at := range notes {
		addresses = append(addresses, at.Row*sheet.MaxCols+at.Col)
	}
	if len(addresses) == 0 {
		return i18n.Error("sheet.ribbon.noNotes")
	}
	slices.Sort(addresses)
	active := view.Active()
	index, found := slices.BinarySearch(addresses, active.Row*sheet.MaxCols+active.Col)
	if next && found {
		index++
	}
	if !next {
		index--
	}
	index = (index + len(addresses)) % len(addresses)
	row, col := addresses[index]/sheet.MaxCols, addresses[index]%sheet.MaxCols
	at := sheet.Ref{Sheet: ws.Name(), Row: row, Col: col}
	if err := x.goToTrace(sheet.Range{Start: at, End: at}); err != nil {
		return err
	}
	x.openXLSObject(i18n.T("ribbon.toolbar.comment"))
	return nil
}
