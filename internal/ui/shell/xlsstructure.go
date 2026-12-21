package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsStructureDialog struct {
	open, insert bool
	modeState    *ui.Signal[string]
}

func (d *xlsStructureDialog) modeSignal() *ui.Signal[string] {
	return formSignal(&d.modeState)
}

func (x *xlsDocument) openStructure(insert bool) {
	mode := i18n.T("sheet.structure.shiftCellsUp")
	if insert {
		mode = i18n.T("sheet.structure.shiftCellsDown")
	}
	x.structure = xlsStructureDialog{open: true, insert: insert, modeState: ui.NewSignal[string](mode)}
}

func (s *Shell) drawXLSStructure(c *ui.Context, x *xlsDocument) {
	d := &x.structure
	if !d.open {
		return
	}
	title, horizontal, vertical := i18n.T("ribbon.toolbar.delete"), i18n.T("sheet.structure.shiftCellsLeft"), i18n.T("sheet.structure.shiftCellsUp")
	if d.insert {
		title, horizontal, vertical = i18n.T("ribbon.toolbar.insert"), i18n.T("sheet.structure.shiftCellsRight"), i18n.T("sheet.structure.shiftCellsDown")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 340, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.RadioGroup(c, d.modeSignal(), ui.Opts(horizontal, vertical, i18n.T("sheet.structure.entireRow"), i18n.T("sheet.structure.entireColumn"))).Vertical().Changed()
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			var err error
			switch d.modeSignal().Peek() {
			case i18n.T("sheet.structure.entireRow"):
				err = x.changeAxis(true, d.insert, false)
			case i18n.T("sheet.structure.entireColumn"):
				err = x.changeAxis(false, d.insert, false)
			default:
				ws, v := x.current()
				err = x.mutate(sheet.ShiftCells{Sheet: ws.Name(), Range: v.Primary(), Row: d.modeSignal().Peek() == vertical, Insert: d.insert})
				if err == nil {
					x.recalc(nil)
				}
			}
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (x *xlsDocument) changeAxis(row, insert, after bool) error {
	ws, v := x.current()
	t, l, b, r := v.Primary().Limits()
	at, n, limit := l, r-l+1, sheet.MaxCols
	if row {
		at, n, limit = t, b-t+1, sheet.MaxRows
	}
	if after {
		at += n
	}
	if at >= limit || n >= limit {
		return i18n.Error("sheet.structure.theOperationExceedsTheWorksheetBounds")
	}
	var op sheet.Op
	switch {
	case row && insert:
		op = sheet.InsertRows{Sheet: ws.Name(), At: at, N: n}
	case row:
		op = sheet.DeleteRows{Sheet: ws.Name(), At: at, N: n}
	case insert:
		op = sheet.InsertCols{Sheet: ws.Name(), At: at, N: n}
	default:
		op = sheet.DeleteCols{Sheet: ws.Name(), At: at, N: n}
	}
	if err := x.mutate(op); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

func (x *xlsDocument) hideAxis(row, hide bool) error {
	ws, v := x.current()
	t, l, b, r := v.Primary().Limits()
	first, last := l, r
	if row {
		first, last = t, b
	}
	return x.mutate(sheet.SetAxisHidden{Sheet: ws.Name(), Row: row, Hidden: hide, First: first, Last: last})
}
