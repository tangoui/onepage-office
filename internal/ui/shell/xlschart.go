package shell

import (
	"fmt"
	"image/color"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	chartview "onepage-office/internal/ui/chart"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type xlsChartDialog struct {
	open    bool
	id, err string
	form    *ui.Signal[xlsChartDialogFormValues]
}

type xlsChartDialogFormValues struct {
	kind   string
	source string
}

func (d *xlsChartDialog) kindSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsChartDialogFormValues) *string { return &v.kind })
}

func (d *xlsChartDialog) sourceSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsChartDialogFormValues) *string { return &v.source })
}

type xlsChartDrag struct {
	id           string
	start, delta geom.Point
}

var xlsChartNames = i18n.ByLocale(func() []struct {
	label string
	kind  chart.Kind
} {
	return []struct {
		label string
		kind  chart.Kind
	}{
		{i18n.T("ribbon.toolbar.columnChart"), chart.Column}, {i18n.T("sheet.chart.lineChart"), chart.Line}, {i18n.T("sheet.chart.barChart"), chart.Bar},
		{i18n.T("ribbon.toolbar.pieChart"), chart.Pie}, {i18n.T("sheet.chart.doughnutChart"), chart.Doughnut},
	}
})

func (x *xlsDocument) insertChart(kind chart.Kind) error {
	ws, v := x.current()
	source := v.Primary()
	_, _, _, right := source.Limits()
	start := source.Start
	start.Col = min(right+1, sheet.MaxCols-1)
	if err := x.mutate(sheet.AddChart{Sheet: ws.Name(), Anchor: start, Source: source, Kind: kind}); err != nil {
		return err
	}
	for _, ch := range x.book.Charts(ws.Name()) {
		if ch.Anchor == start {
			v.chartID = ch.ID
		}
	}
	return nil
}

func (x *xlsDocument) openChart(ch sheet.WorksheetChart) {
	source := sheet.FormatRef(ch.Source.Start)
	if ch.Source.Start != ch.Source.End {
		source += ":" + sheet.FormatRef(ch.Source.End)
	}
	for _, item := range xlsChartNames() {
		if item.kind == ch.Model.Kind {
			x.chartDialog = xlsChartDialog{open: true, id: ch.ID, form: ui.NewSignal(xlsChartDialogFormValues{kind: item.label, source: source})}
			return
		}
	}
}

func (s *Shell) drawXLSChartDialog(c *ui.Context, x *xlsDocument) {
	d := &x.chartDialog
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("sheet.chart.editChart"), Width: 420,
		Body: func(c *ui.Context, _ int) {
			options := make([]string, len(xlsChartNames()))
			for i, choice := range xlsChartNames() {
				options[i] = choice.label
			}
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, i18n.T("sheet.chart.chartType"), 13, s.palette().Ink2).Layout(layout.W(80))
					ui.Select(c, d.kindSignal(), ui.Opts(options...)).A11yLabel(i18n.T("sheet.chart.chartType")).Layout(layout.Grow(1)).Changed()
				}, layout.Gap(8), layout.Middle())
				ui.Row(c, func() {
					label(c, i18n.T("sheet.advanced.dataRange"), 13, s.palette().Ink2).Layout(layout.W(80))
					ui.Input(c, d.sourceSignal()).A11yLabel(i18n.T("sheet.advanced.dataRange")).Layout(layout.Grow(1)).Changed()
				}, layout.Gap(8), layout.Middle())
				if d.err != "" {
					label(c, d.err, 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			source, err := sheet.ParseRange(d.sourceSignal().Peek())
			if err == nil {
				ws, _ := x.current()
				for _, item := range xlsChartNames() {
					if item.label == d.kindSignal().Peek() {
						err = x.mutate(sheet.EditChart{Sheet: ws.Name(), ID: d.id, Source: source, Kind: item.kind})
						break
					}
				}
			}
			if err != nil {
				d.err = err.Error()
				return false
			}
			return true
		},
	}, &d.open)
}

func objectPoint(ws *sheet.Sheet, grid sheetview.Grid, ref sheet.Ref, x, y, scale float32) (geom.Point, bool) {
	axis := func(tracks []sheetview.Track, target int, size func(int) float32, header float32) (float32, bool) {
		for _, track := range tracks {
			if track.Index == target {
				return track.Origin, true
			}
		}
		if len(tracks) == 0 {
			return header, false
		}
		first, last := tracks[0], tracks[len(tracks)-1]
		if target > last.Index {
			if target-last.Index > 128 {
				return 0, false
			}
			pos := last.Origin
			for i := last.Index; i < target; i++ {
				pos += size(i) * scale
			}
			return pos, true
		}
		if first.Frozen {
			for i := range tracks {
				if !tracks[i].Frozen {
					first = tracks[i]
					break
				}
			}
		}
		if first.Index-target > 128 {
			return 0, false
		}
		pos := first.Origin
		for i := target; i < first.Index; i++ {
			pos -= size(i) * scale
		}
		return pos, true
	}
	px, okX := axis(grid.Cols(), ref.Col, func(i int) float32 { return sheetview.ColPixels(ws, i) }, grid.HeaderWidth)
	py, okY := axis(grid.Rows(), ref.Row, func(i int) float32 { return sheetview.RowPixels(ws, i) }, grid.HeaderHeight)
	return geom.Pt(px+x*scale, py+y*scale), okX && okY
}

func xlsChartRect(ws *sheet.Sheet, v *xlsSheetView, ch sheet.WorksheetChart, bounds geom.Rect) geom.Rect {
	scale := float32(v.Zoom) / 100
	start, ok := objectPoint(ws, v.grid, ch.Anchor, float32(ch.X), float32(ch.Y), scale)
	if !ok {
		return geom.Rect{}
	}
	if ch.Width > 0 && ch.Height > 0 {
		return geom.R(bounds.X+start.X, bounds.Y+start.Y, float32(ch.Width)*scale, float32(ch.Height)*scale)
	}
	end, ok := objectPoint(ws, v.grid, ch.End, float32(ch.EndX), float32(ch.EndY), scale)
	if !ok {
		return geom.Rect{}
	}
	return geom.R(bounds.X+start.X, bounds.Y+start.Y, end.X-start.X, end.Y-start.Y)
}

func (s *Shell) paintXLSCharts(l *paint.List, bounds geom.Rect, ws *sheet.Sheet, v *xlsSheetView, charts []sheet.WorksheetChart) {
	p := s.palette()
	l.Clip(geom.R(bounds.X+v.grid.HeaderWidth, bounds.Y+v.grid.HeaderHeight, bounds.W-v.grid.HeaderWidth, bounds.H-v.grid.HeaderHeight), geom.Rad(0))
	for _, item := range charts {
		r := xlsChartRect(ws, v, item, bounds)
		if v.chartDrag.id == item.ID {
			r = r.Offset(v.chartDrag.delta.X, v.chartDrag.delta.Y)
		}
		if r.W <= 0 || r.H <= 0 || r.Right() < bounds.X || r.Bottom() < bounds.Y ||
			r.X > bounds.Right() || r.Y > bounds.Bottom() {
			continue
		}
		l.Fill(r, geom.Rad(2), p.Panel)
		border := p.Line2
		if v.chartID == item.ID {
			border = p.XLS
		}
		l.Stroke(r, geom.Rad(2), 1, border)
		chartview.Draw(l, geom.R(r.X+10, r.Y+10, r.W-20, r.H-20), item.Model, chartview.Options{
			Scale: float32(v.Zoom) / 100,
			Label: func(value string, pos geom.Point, size float32, ink color.NRGBA) {
				shaped := text.Shape(value, text.Style{Size: size}, text.Options{NoWrap: true})
				if len(shaped.Glyphs) == 0 {
					return
				}
				pos.Y -= shaped.Glyphs[0].Y
				if item.Model.Kind != chart.Bar {
					pos.X -= shaped.Width / 2
				}
				l.Glyphs(pos, shaped.Glyphs, ink)
			},
		})
	}
	l.Pop()
}

func (s *Shell) xlsChartPointer(c *ui.Context, x *xlsDocument, ws *sheet.Sheet, v *xlsSheetView, bounds geom.Rect, e input.Pointer, charts []sheet.WorksheetChart) bool {
	if v.chartDrag.id != "" {
		switch e.Kind {
		case input.Move:
			v.chartDrag.delta = geom.Pt(e.Pos.X-v.chartDrag.start.X, e.Pos.Y-v.chartDrag.start.Y)
			formSignal(&v.gridRevision).Notify()
			return true
		case input.Release:
			drag := v.chartDrag
			v.chartDrag = xlsChartDrag{}
			if drag.delta.X*drag.delta.X+drag.delta.Y*drag.delta.Y >= 9 {
				for _, item := range charts {
					if item.ID == drag.id {
						rect := xlsChartRect(ws, v, item, bounds)
						row, col, area := v.grid.CellAt(geom.Pt(rect.X-bounds.X+drag.delta.X, rect.Y-bounds.Y+drag.delta.Y))
						if area == sheetview.Cell {
							xlsToast(x.mutate(sheet.MoveChart{Sheet: ws.Name(), ID: item.ID, Anchor: sheet.Ref{Row: row, Col: col}}))
						}
						break
					}
				}
			}
			widget.Changed(c)
			return true
		}
	}
	if e.Kind != input.Press || e.Button != input.ButtonLeft || !bounds.Contains(e.Pos) {
		return false
	}
	for i := len(charts) - 1; i >= 0; i-- {
		item := charts[i]
		if xlsChartRect(ws, v, item, bounds).Contains(e.Pos) {
			v.chartID = item.ID
			if e.Clicks >= 2 {
				x.openChart(item)
			} else {
				v.chartDrag = xlsChartDrag{id: item.ID, start: e.Pos}
			}
			widget.Changed(c)
			return true
		}
	}
	v.chartID = ""
	return false
}

func xlsChartKind(key string) (chart.Kind, error) {
	for _, item := range xlsChartNames() {
		if string(item.kind) == key {
			return item.kind, nil
		}
	}
	return "", fmt.Errorf(i18n.T("sheet.chart.unknownChartType"), key)
}

func (s *Shell) xlsChartContextMenu(c *ui.Context, x *xlsDocument, ws *sheet.Sheet, view *xlsSheetView, bounds geom.Rect, pos geom.Point, charts []sheet.WorksheetChart) bool {
	for i := len(charts) - 1; i >= 0; i-- {
		item := charts[i]
		if xlsChartRect(ws, view, item, bounds).Contains(pos) {
			view.chartID = item.ID
			widget.OpenMenu(c, "xls-chart", []widget.MenuItem{
				{Label: i18n.T("sheet.chart.editChart"), Icon: "chart", Run: func() { x.openChart(item) }},
			}, pos)
			return true
		}
	}
	return false
}
