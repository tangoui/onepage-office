package shell

import (
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsFillDrag struct {
	source, target sheet.Range
	direction      sheet.Dir
	count          int
	preview        string
	pointer        geom.Point
}

func fillDirection(src sheet.Range, ref sheet.Ref) (sheet.Dir, int) {
	top, left, bottom, right := src.Limits()
	row, col := ref.Row, ref.Col
	down, up := max(0, row-bottom), max(0, top-row)
	rightward, leftward := max(0, col-right), max(0, left-col)
	if max(down, up) >= max(rightward, leftward) {
		if up > down {
			return sheet.Up, up
		}
		return sheet.Down, down
	}
	if leftward > rightward {
		return sheet.Left, leftward
	}
	return sheet.Right, rightward
}

func fillRanges(src sheet.Range, dir sheet.Dir, n int) (sheet.Range, sheet.Range) {
	a, b, c, d := src.Limits()
	switch dir {
	case sheet.Down:
		return xlsRange(c+1, b, c+n, d), xlsRange(a, b, c+n, d)
	case sheet.Up:
		return xlsRange(a-n, b, a-1, d), xlsRange(a-n, b, c, d)
	case sheet.Right:
		return xlsRange(a, d+1, c, d+n), xlsRange(a, b, c, d+n)
	default:
		return xlsRange(a, b-n, c, b-1), xlsRange(a, b-n, c, d)
	}
}

func (x *xlsDocument) fillDoubleClick() error {
	ws, v := x.current()
	source := v.Primary()
	a, b, c, d := source.Limits()
	last := c
	for _, neighbor := range []int{b - 1, d + 1} {
		if neighbor < 0 || neighbor >= sheet.MaxCols {
			continue
		}
		if cell := ws.Cell(a, neighbor); cell.Value.Kind == sheet.Empty && cell.Formula == "" {
			continue
		}
		row := c + 1
		for ; row < sheet.MaxRows; row++ {
			cell := ws.Cell(row, neighbor)
			if cell.Value.Kind == sheet.Empty && cell.Formula == "" {
				break
			}
		}
		if row-1 > last {
			last = row - 1
			break
		}
	}
	return x.applyFill(source, sheet.Down, last-c)
}

func (x *xlsDocument) applyFill(src sheet.Range, dir sheet.Dir, n int) error {
	return x.fillWith(src, dir, n, x.book.FillSeries)
}

func (x *xlsDocument) fillWith(src sheet.Range, dir sheet.Dir, n int, fill func([][]sheet.Cell, sheet.Dir, int) [][]sheet.Cell) error {
	if n <= 0 {
		return nil
	}
	ws, view := x.current()
	dst, group := fillRanges(src, dir, n)
	top, left, bottom, right := group.Limits()
	if top < 0 || left < 0 || bottom >= sheet.MaxRows || right >= sheet.MaxCols ||
		int64(bottom-top+1)*int64(right-left+1) > 2_000_000 {
		return i18n.Error("sheet.fill.theFillRangeIsTooLarge")
	}
	for _, m := range ws.Merges() {
		mt, ml, mb, mr := m.Limits()
		if mt <= bottom && mb >= top && ml <= right && mr >= left {
			return i18n.Error("sheet.data.thisOperationRequiresMergedCellsOfTheSame")
		}
	}
	filled := fill(xlsMatrix(ws, src), dir, n)
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), At: dst.Start, Cells: filled}); err != nil {
		return err
	}
	_ = view.GoTo(ws, sheet.FormatRef(group.Start)+":"+sheet.FormatRef(group.End))
	x.recalc(nil)
	return nil
}

type xlsSeriesDialog struct {
	open      bool
	step, end *ui.Signal[string]
	form      *ui.Signal[xlsSeriesDialogFormValues]
}

type xlsSeriesDialogFormValues struct {
	direction string
	mode      string
}

func (d *xlsSeriesDialog) directionSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsSeriesDialogFormValues) *string { return &v.direction })
}

func (d *xlsSeriesDialog) modeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsSeriesDialogFormValues) *string { return &v.mode })
}

func (x *xlsDocument) openSeries() {
	_, view := x.current()
	top, left, bottom, right := view.Primary().Limits()
	dir := i18n.T("slides.menus.columns")
	if right-left > bottom-top {
		dir = i18n.T("slides.menus.rows")
	}
	x.series = xlsSeriesDialog{open: true, step: ui.NewSignal("1"), form: ui.NewSignal(xlsSeriesDialogFormValues{direction: dir, mode: i18n.T("sheet.fill.linear")})}
}

func (s *Shell) drawXLSSeries(c *ui.Context, x *xlsDocument) {
	d := &x.series
	if !d.open {
		return
	}
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("sheet.advancedvalidation.list"), Width: 400, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					ui.Column(c, func() {
						label(c, i18n.T("sheet.fill.seriesIn"), 12.5, p.Ink2)
						ui.RadioGroup(c, d.directionSignal(), ui.Opts(i18n.T("slides.menus.rows"), i18n.T("slides.menus.columns"))).Changed()
					}, layout.Grow(1))
					ui.Column(c, func() {
						label(c, i18n.T("pdf.export.type"), 12.5, p.Ink2)
						ui.RadioGroup(c, d.modeSignal(), ui.Opts(i18n.T("sheet.fill.linear"), i18n.T("sheet.fill.growth"))).Changed()
					}, layout.Grow(1))
				}, layout.Gap(12))
				for _, field := range []struct {
					label string
					value *ui.Signal[string]
				}{{i18n.T("sheet.fill.stepValue"), formSignal(&d.step)}, {i18n.T("sheet.fill.stopValue"), formSignal(&d.end)}} {
					ui.Row(c, func() {
						label(c, field.label, 12.5, p.Ink2).Layout(layout.W(65))
						ui.Input(c, field.value).A11yLabel(field.label).Layout(layout.Grow(1)).Changed()
					}, layout.Middle(), layout.Gap(8))
				}
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool {
			err := x.runSeries()
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (x *xlsDocument) runSeries() error {
	d := x.series
	step, err := strconv.ParseFloat(strings.TrimSpace(formSignal(&d.step).Peek()), 64)
	if err != nil || math.IsNaN(step) || math.IsInf(step, 0) {
		return i18n.Error("sheet.fill.enterAValidStepValue")
	}
	end, bounded := 0.0, strings.TrimSpace(formSignal(&d.end).Peek()) != ""
	if bounded {
		end, err = strconv.ParseFloat(strings.TrimSpace(formSignal(&d.end).Peek()), 64)
		if err != nil || math.IsNaN(end) || math.IsInf(end, 0) {
			return i18n.Error("sheet.fill.enterAValidStopValue")
		}
	}
	ws, view := x.current()
	start := view.Primary().Start
	n := view.Primary().End.Row - start.Row + 1
	limit := sheet.MaxRows - start.Row
	horizontal := d.directionSignal().Peek() == i18n.T("slides.menus.rows")
	if horizontal {
		n, limit = view.Primary().End.Col-start.Col+1, sheet.MaxCols-start.Col
	}
	if n == 1 {
		n = min(10, limit)
	}
	v := 1.0
	if cell := ws.Cell(start.Row, start.Col); cell.Value.Kind == sheet.Number {
		v = cell.Value.Num
	}
	next := func(v float64) float64 { return v + step }
	if d.modeSignal().Peek() == i18n.T("sheet.fill.growth") {
		next = func(v float64) float64 { return v * step }
	}
	ascending := next(v) >= v
	row := make([]sheet.Cell, 0, n)
	for i := 0; i < n && (!bounded || ascending && v <= end || !ascending && v >= end); i++ {
		r, c := start.Row+i, start.Col
		if horizontal {
			r, c = start.Row, start.Col+i
		}
		row = append(row, sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: v}, StyleID: ws.Cell(r, c).StyleID})
		v = next(v)
	}
	values := [][]sheet.Cell{row}
	if !horizontal {
		values = make([][]sheet.Cell, len(row))
		for i := range row {
			values[i] = row[i : i+1]
		}
	}
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), At: start, Cells: values}); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}
