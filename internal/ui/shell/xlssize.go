package shell

import (
	"math"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type xlsSizeDialog struct {
	open, row, standard bool
	size                string
}

type xlsResizeDrag struct {
	row            bool
	index          int
	start, preview float32
	original       float32
}

func (x *xlsDocument) openSize(row bool) {
	ws, v := x.current()
	at := v.Active()
	size := xlsColumnUnits(sheetview.ColPixels(ws, at.Col))
	if row {
		size = float64(sheetview.RowPixels(ws, at.Row)) * .75
	}
	x.size = xlsSizeDialog{open: true, row: row, size: strconv.FormatFloat(size, 'f', 1, 64)}
}

func (x *xlsDocument) openStandardWidth() {
	ws, _ := x.current()
	x.size = xlsSizeDialog{open: true, standard: true, size: strconv.FormatFloat(ws.DefaultColumnWidth(), 'f', 2, 64)}
}

func xlsColumnUnits(px float32) float64 { return max(0, float64(px-5)/9) }

func (x *xlsDocument) resizeAxis(row bool, first, last int, n float64) error {
	ws, _ := x.current()
	if n <= 0 || row && n > 409 || !row && n > 255 {
		return i18n.Error("sheet.size.enterAValidRowHeightOrColumnWidth")
	}
	return x.mutate(sheet.SetAxisSize{Sheet: ws.Name(), Row: row, First: first, Last: last, Size: n})
}

func (s *Shell) drawXLSSize(c *ui.Context, x *xlsDocument) {
	d := &x.size
	if !d.open {
		return
	}
	title, caption := i18n.T("sheet.size.columnWidth"), i18n.T("sheet.size.columnWidthCharacters")
	if d.standard {
		title = i18n.T("sheet.dropdown.standardWidth")
	} else if d.row {
		title, caption = i18n.T("sheet.size.rowHeight"), i18n.T("sheet.size.rowHeightPt")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 300, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.xlsFieldValue(c, caption, func() string { return d.size }, func(next string) { d.size = next }, nil)
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			n, err := strconv.ParseFloat(d.size, 64)
			if err != nil {
				widget.Toast(i18n.T("sheet.size.enterAValidRowHeightOrColumnWidth"))
				return false
			}
			ws, v := x.current()
			if d.standard {
				if n <= 0 || n > 255 || math.IsNaN(n) {
					widget.Toast(i18n.T("sheet.size.enterAValidRowHeightOrColumnWidth"))
					return false
				}
				err = x.mutate(sheet.SetDefaultColumnWidth{Sheet: ws.Name(), Width: n})
				xlsToast(err)
				return err == nil
			}
			a, b := v.Primary().Start, v.Primary().End
			first, last := a.Col, b.Col
			if d.row {
				first, last = a.Row, b.Row
			}
			err = x.resizeAxis(d.row, first, last, n)
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (s *Shell) xlsAutoFit(c *ui.Context, x *xlsDocument, row bool, first, last int) {
	ws, _ := x.current()
	for axis := first; axis <= last; axis++ {
		rng := xlsRange(0, axis, sheet.MaxRows-1, axis)
		span := float32(30)
		if row {
			rng, span = xlsRange(axis, 0, axis, sheet.MaxCols-1), 25
		}
		ws.Iter(rng, func(r, col int, cell sheet.Cell) bool {
			format := x.book.Style(cell.StyleID)
			size := float32(max(11, format.Font.Size) * 12.8 / 11)
			st := c.TextStyle(size, text.Regular)
			if format.Font.Bold {
				st.Weight = text.Semibold
			}
			measure := text.Measure(xlsDisplay(cell.Value, format.NumFmt), st, c.TextOpts(text.Options{
				NoWrap: !row || !format.Wrap, MaxWidth: sheetview.ColPixels(ws, col) - 12,
			}))
			if row {
				span = max(span, measure.H+6)
			} else {
				span = max(span, measure.W+16)
			}
			return true
		})
		value := xlsColumnUnits(span)
		if row {
			value = float64(span) * .75
		}
		xlsToast(x.resizeAxis(row, axis, axis, value))
	}
	widget.Changed(c)
}

func xlsResizePreview(bounds geom.Rect, drag *xlsResizeDrag) geom.Rect {
	if drag.row {
		return geom.R(0, drag.preview-bounds.Y, bounds.W, 1)
	}
	return geom.R(drag.preview-bounds.X, 0, 1, bounds.H)
}
