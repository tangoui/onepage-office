package shell

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/widget"
)

type pdfTableEditor struct {
	value                      engine.PDFTable
	selected, rowSpan, colSpan string
	dirty                      bool
	err                        string
	form                       *ui.Signal[pdfTableEditorFormValues]
}

type pdfTableEditorFormValues struct {
	cell engine.PDFTableCell
	size string
}

func (d *pdfTableEditor) cellSignal() *ui.Signal[engine.PDFTableCell] {
	return ui.Field(formSignal(&d.form), func(v *pdfTableEditorFormValues) *engine.PDFTableCell { return &v.cell })
}

func (d *pdfTableEditor) sizeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfTableEditorFormValues) *string { return &v.size })
}

func (s *Shell) openPDFTableEditor(v *pdfDocument, page int, table engine.PDFTable, row, column int) {
	d := pdfContentDialog{open: true, tool: "insertTable", page: page}
	d.table.value = table
	d.table.selectCell(row, column)
	v.contentDialog = d
}

func (s *Shell) editPDFTableAt(v *pdfDocument, page int, pt engine.Point) bool {
	var tables []engine.PDFTable
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		tables, err = engine.PDFTables(context.Background(), doc, page)
		return err
	}); err != nil {
		return false
	}
	for i := len(tables) - 1; i >= 0; i-- {
		t := tables[i]
		b := t.Bounds
		if pt.X >= b.Min.X && pt.X < b.Max.X && pt.Y >= b.Min.Y && pt.Y < b.Max.Y {
			row := int((pt.Y - b.Min.Y) / (b.Max.Y - b.Min.Y) * float64(t.Rows))
			col := int((pt.X - b.Min.X) / (b.Max.X - b.Min.X) * float64(t.Columns))
			s.openPDFTableEditor(v, page, t, row, col)
			return true
		}
	}
	return false
}

func (d *pdfTableEditor) selectCell(row, col int) {
	d.cellSignal().Set(engine.PDFTableCell{Row: row, Column: col, RowSpan: 1, ColumnSpan: 1})
	for _, cell := range d.value.Cells {
		if row >= cell.Row && row < cell.Row+cell.RowSpan && col >= cell.Column && col < cell.Column+cell.ColumnSpan {
			d.cellSignal().Set(cell)
			break
		}
	}
	d.selected = fmt.Sprintf("%d,%d", d.cellSignal().Peek().Row, d.cellSignal().Peek().Column)
	if d.cellSignal().Peek().Font == "" {
		ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *string { return &v.Font }).Set("Noto Sans SC")
	}
	if d.cellSignal().Peek().Align == "" {
		ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *string { return &v.Align }).Set("left")
	}
	if d.cellSignal().Peek().Size == 0 {
		ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *float64 { return &v.Size }).Set(12)
	}
	d.sizeSignal().Set(strconv.FormatFloat(d.cellSignal().Peek().Size, 'f', -1, 64))
	d.rowSpan = strconv.Itoa(d.cellSignal().Peek().RowSpan)
	d.colSpan = strconv.Itoa(d.cellSignal().Peek().ColumnSpan)
	d.dirty = false
}

func (d *pdfTableEditor) applyCell() bool {
	if !d.dirty {
		return true
	}
	cell := d.cellSignal().Peek()
	var err error
	cell.Size, err = strconv.ParseFloat(strings.TrimSpace(d.sizeSignal().Peek()), 64)
	if err != nil || cell.Size < 1 || cell.Size > 96 {
		d.err = i18n.T("ribbon.toolbar.fontSize")
		return false
	}
	cell.RowSpan, _ = strconv.Atoi(d.rowSpan)
	cell.ColumnSpan, _ = strconv.Atoi(d.colSpan)
	if err := d.value.SetCell(cell); err != nil {
		d.err = err.Error()
		return false
	}
	{
		var nextCell engine.PDFTableCell
		var nextDirty bool
		var nextErr string
		nextCell, nextDirty, nextErr = cell, false, ""
		d.cellSignal().Set(nextCell)
		d.dirty = nextDirty
		d.err = nextErr
	}
	return true
}

func (s *Shell) drawPDFTableEditor(c *ui.Context, v *pdfDocument, content *pdfContentDialog) {
	d := &content.table
	title := i18n.T("pdf.parity.insertTable")
	if d.value.ID != "" {
		title = i18n.T("pdf.parity.editTable")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 530, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.drawPDFTableAxes(c, d)
				options := make([]ui.Option, 0, d.value.Rows*d.value.Columns)
				for row := range d.value.Rows {
					for col := range d.value.Columns {
						name := string(rune('A' + col%26))
						if col >= 26 {
							name = "A" + name
						}
						options = append(options, ui.Option{Value: fmt.Sprintf("%d,%d", row, col), Label: name + strconv.Itoa(row+1)})
					}
				}
				s.pdfFormRow(c, i18n.T("pdf.parity.tableCell"), func() {
					selected := d.selected
					if bindField(c, &selected, func(signal *ui.Signal[string]) *ui.SelectW {
						// TODO(signals-field)
						return ui.Select(c, signal, options).A11yLabel(i18n.T("pdf.parity.tableCell")).Layout(layout.Grow(1))
					}).Changed() && d.applyCell() {
						row, col, _ := strings.Cut(selected, ",")
						r, _ := strconv.Atoi(row)
						j, _ := strconv.Atoi(col)
						d.selectCell(r, j)
					}
				})
				if ui.TextArea(c, ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *string { return &v.Text })).Rows(3).A11yLabel(i18n.T("word.insert.content")).Changed() {
					d.dirty = true
				}
				ui.Row(c, func() {
					if ui.Select(c, ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *string { return &v.Font }), ui.Opts("Noto Sans SC", "Helvetica", "Times-Roman", "Courier")).A11yLabel(i18n.T("ribbon.toolbar.font")).Layout(layout.Grow(1)).Changed() {
						d.dirty = true
					}
					if ui.Input(c, d.sizeSignal()).A11yLabel(i18n.T("ribbon.toolbar.fontSize")).Layout(layout.W(56)).Changed() {
						d.dirty = true
					}
					if ui.Select(c, ui.Field(d.cellSignal(), func(v *engine.PDFTableCell) *string { return &v.Align }), []ui.Option{
						{Value: "left", Label: i18n.T("ribbon.toolbar.alignLeft")},
						{Value: "center", Label: i18n.T("ribbon.toolbar.center")},
						{Value: "right", Label: i18n.T("ribbon.toolbar.alignRight")},
					}).A11yLabel(i18n.T("ribbon.toolbar.align")).Layout(layout.Grow(1)).Changed() {
						d.dirty = true
					}
				}, layout.Gap(8))
				ui.Row(c, func() {
					ui.Text(c, i18n.T("ribbon.toolbar.mergeCells"))
					for _, span := range []struct {
						label string
						value *string
					}{{"pdf.parity.rows", &d.rowSpan}, {"pdf.parity.columns", &d.colSpan}} {
						ui.Text(c, i18n.T(span.label))
						if bindField(c, span.value, func(signal *ui.Signal[string]) *ui.InputW {
							// TODO(signals-field)
							return ui.Input(c, signal).A11yLabel(i18n.T(span.label)).Layout(layout.W(48))
						}).Changed() {
							d.dirty = true
						}
					}
				}, layout.Middle(), layout.Gap(8))
				if d.err != "" {
					ui.Paragraph(c, d.err).Size(12).Color(s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			if !d.applyCell() {
				return false
			}
			if !s.runPDFRewrite(v, title, false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WritePDFTable(ctx, doc, content.page, d.value)
			}) {
				return false
			}
			s.setPDFTool(v, "select")
			return true
		}}, &content.open)
}

func (s *Shell) drawPDFTableAxes(c *ui.Context, d *pdfTableEditor) {
	ui.Row(c, func() {
		for _, axis := range []struct {
			column      bool
			index, size int
			add, remove string
		}{
			{false, d.cellSignal().Peek().Row, d.value.Rows, "ribbon.toolbar.insertAbove", "word.insert.deleteRows"},
			{true, d.cellSignal().Peek().Column, d.value.Columns, "ribbon.toolbar.insertLeft", "word.insert.deleteColumns"},
		} {
			if ui.Button(c, i18n.T(axis.add)).Disabled(axis.size >= 50).Clicked() {
				d.changeAxis(axis.column, axis.index, true)
			}
			if ui.Button(c, i18n.T(axis.remove)).Disabled(axis.size <= 1).Clicked() {
				d.changeAxis(axis.column, axis.index, false)
			}
		}
	}, layout.Gap(6))
}

func (d *pdfTableEditor) changeAxis(column bool, index int, insert bool) {
	if !d.applyCell() {
		return
	}
	if err := d.value.ChangeAxis(column, index, insert); err != nil {
		d.err = err.Error()
		return
	}
	d.selectCell(min(d.cellSignal().Peek().Row, d.value.Rows-1), min(d.cellSignal().Peek().Column, d.value.Columns-1))
}
