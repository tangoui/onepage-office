package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
)

type xlsRecordDialog struct {
	adding       bool
	worksheet    string
	region       sheet.Range
	row          int
	column, find string
	fields       []string
	openState    *ui.Signal[bool]
}

func (d *xlsRecordDialog) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) openXLSRecord() error {
	ws, v := x.current()
	region := x.dataRegion()
	top, left, bottom, right := region.Limits()
	if right-left+1 > 256 {
		return i18n.Error("sheet.parity.rangeTooLarge")
	}
	d := xlsRecordDialog{worksheet: ws.Name(), region: region, column: strconv.Itoa(left), openState: ui.NewSignal[bool](true)}
	d.load(ws, max(top+1, min(v.Active().Row, bottom)), top == bottom)
	x.advanced.record = d
	return nil
}

func (d *xlsRecordDialog) load(ws *sheet.Sheet, row int, adding bool) {
	d.row, d.adding = row, adding
	_, left, _, right := d.region.Limits()
	d.fields = make([]string, right-left+1)
	if !adding {
		for i := range d.fields {
			d.fields[i] = sheetview.EditText(ws.Cell(row, left+i), nil)
		}
	}
}

func (s *Shell) drawXLSRecord(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.record
	if !d.openSignal().Get(c) {
		return
	}
	ws := x.book.Sheet(d.worksheet)
	if ws == nil {
		d.openSignal().Set(false)
		return
	}
	top, left, bottom, right := d.region.Limits()
	options := make([]ui.Option, 0, right-left+1)
	for col := left; col <= right; col++ {
		title := xlsCellText(ws.Cell(top, col).Value)
		if title == "" {
			title = strings.TrimSuffix(sheet.FormatRef(sheet.Ref{Col: col}), "1")
		}
		options = append(options, ui.Option{Label: title, Value: strconv.Itoa(col)})
	}
	find := func(direction int) {
		col, _ := strconv.Atoi(d.column)
		row := ws.FindRecord(d.region, col, d.row, direction, d.find)
		if row < 0 {
			xlsToast(i18n.Error("sheet.parity.noRecord"))
		} else {
			d.load(ws, row, false)
		}
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.parity.record"), 525, func() {
		ui.Column(c, func() {
			s.xlsFieldValue(c, i18n.T("sheet.parity.searchColumn"), func() string { return d.column }, func(next string) { d.column = next }, options)
			s.xlsFieldValue(c, i18n.T("sheet.parity.searchValue"), func() string { return d.find }, func(next string) { d.find = next }, nil)
			ui.Row(c, func() {
				if s.xlsDialogButton(c, i18n.T("sheet.parity.previousRecord"), false, top == bottom) {
					find(-1)
				}
				if s.xlsDialogButton(c, i18n.T("sheet.parity.nextRecord"), false, top == bottom) {
					find(1)
				}
				if s.xlsDialogButton(c, i18n.T("sheet.parity.newRecord"), false, d.adding || bottom+1 >= sheet.MaxRows) {
					d.load(ws, bottom+1, true)
				}
			}, layout.Gap(6))
			ui.Scroll(c, func() {
				for i, option := range options {
					ui.Key(c, left+i, func() {
						s.xlsFieldValue(c, option.Label, func() string { return d.fields[i] }, func(next string) { d.fields[i] = next }, nil)
					})
				}
			}, layout.H(min(280, 32*float32(len(options))+10)), layout.Gap(6))
		}, layout.Pad(16), layout.Gap(8))
	}, func() error { return x.applyXLSRecord(ws, d, left) })
}

func (x *xlsDocument) applyXLSRecord(ws *sheet.Sheet, d *xlsRecordDialog, left int) error {
	if d.row >= sheet.MaxRows {
		return i18n.Error("sheet.m6.invalidRange")
	}
	op := sheet.SetDataRecord{Sheet: ws.Name(), Row: d.row, Fields: make(map[int]sheet.Cell)}
	var formats []sheet.Op
	for i, value := range d.fields {
		col := left + i
		prior := ws.Cell(d.row, col)
		if d.adding && (prior.Formula != "" || prior.Value.Kind != sheet.Empty) {
			return i18n.Error("sheet.parity.recordOccupied")
		}
		if value == sheetview.EditText(prior, nil) {
			continue
		}
		cell, format := sheetview.ParseEntry(value, prior)
		op.Fields[col] = cell
		if format != nil {
			formats = append(formats, sheet.SetStyle{
				Sheet: ws.Name(), Rng: xlsRange(d.row, col, d.row, col), Patch: sheet.StylePatch{NumFmt: format},
			})
		}
	}
	if err := x.mutate(append([]sheet.Op{op}, formats...)...); err != nil {
		return err
	}
	x.recalc(nil)
	return x.views[ws.Name()].GoTo(ws, sheet.FormatRef(sheet.Ref{Row: d.row, Col: left}))
}
