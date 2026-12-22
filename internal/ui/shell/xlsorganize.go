package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

type xlsOrganize struct {
	command, worksheet, source, target string
	choice, field, slicer              string
	region                             sheet.Range
	columns, selected                  []*ui.Signal[bool]
	targets                            []sheet.SlicerTarget
	slicers                            []sheet.Slicer
	form                               *ui.Signal[xlsOrganizeFormValues]
}

type xlsOrganizeFormValues struct {
	open   bool
	header bool
	query  string
}

func (d *xlsOrganize) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsOrganizeFormValues) *bool { return &v.open })
}

func (d *xlsOrganize) headerSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsOrganizeFormValues) *bool { return &v.header })
}

func (d *xlsOrganize) querySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsOrganizeFormValues) *string { return &v.query })
}

func (x *xlsDocument) runXLSOrganize(action string) (bool, error) {
	switch action {
	case "x:duplicates", "x:table", "x:sparkline", "x:slicer":
	default:
		return false, nil
	}
	ws, view := x.current()
	region := x.dataRegion()
	_, left, _, right := region.Limits()
	d := xlsOrganize{command: action, worksheet: ws.Name(), region: region, source: xlsAdvancedRange(region), target: sheet.FormatRef(view.Active()), form: ui.NewSignal(xlsOrganizeFormValues{open: true, header: true})}
	switch action {
	case "x:duplicates":
		d.columns = make([]*ui.Signal[bool], right-left+1)
		for i := range d.columns {
			d.columns[i] = ui.NewSignal(true)
		}
	case "x:sparkline":
		d.choice = string(sheet.SparklineLine)
	case "x:slicer":
		d.targets = x.book.SlicerTargets()
		d.slicers = x.book.Slicers(ws.Name())
		if len(d.targets) == 0 {
			return true, i18n.Error("sheet.m6.slicerSource")
		}
		d.choice, d.slicer = "0", "-1"
		d.field = d.targets[0].Fields[0]
		if len(d.slicers) != 0 {
			d.setSlicer("0")
		}
	}
	x.advanced.organize = d
	return true, nil
}

func (d *xlsOrganize) setSlicer(value string) {
	{
		var nextSlicer string
		var nextQuery string
		nextSlicer, nextQuery = value, ""
		d.slicer = nextSlicer
		d.querySignal().Set(nextQuery)
	}
	index, _ := strconv.Atoi(value)
	d.selected = nil
	if index >= 0 && index < len(d.slicers) {
		slicer := d.slicers[index]
		for _, option := range slicer.Choices {
			d.selected = append(d.selected, ui.NewSignal(len(slicer.Selected) == 0 || slices.Contains(slicer.Selected, option)))
		}
	}
}

func (s *Shell) drawXLSOrganize(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.organize
	if !d.openSignal().Get(c) {
		return
	}
	titles := map[string]string{
		"x:duplicates": i18n.T("sheet.m6.removeDuplicates"), "x:table": i18n.T("sheet.m6.createTable"),
		"x:sparkline": i18n.T("sheet.m6.sparkline"), "x:slicer": i18n.T("sheet.m6.slicer"),
	}
	xlsAdvancedModal(c, d.openSignal(), titles[d.command], 485, func() {
		ui.Column(c, func() {
			switch d.command {
			case "x:duplicates":
				s.drawXLSDuplicateFields(c, x, d)
			case "x:table":
				s.xlsFieldValue(c, i18n.T("sheet.advanced.dataRange"), func() string { return d.source }, func(next string) { d.source = next }, nil)
			case "x:sparkline":
				s.xlsFieldValue(c, i18n.T("sheet.advanced.dataRange"), func() string { return d.source }, func(next string) { d.source = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.m6.chartType"), func() string { return d.choice }, func(next string) { d.choice = next }, xlsOptions(
					[]string{i18n.T("sheet.m6.line"), i18n.T("sheet.m6.column"), i18n.T("sheet.m6.winLoss")},
					[]string{string(sheet.SparklineLine), string(sheet.SparklineColumn), string(sheet.SparklineWinLoss)},
				))
			case "x:slicer":
				s.drawXLSSlicerFields(c, d)
			}
		}, layout.Pad(16), layout.Gap(9))
	}, func() error { return x.applyXLSOrganize(d) })
}

func (s *Shell) drawXLSDuplicateFields(c *ui.Context, x *xlsDocument, d *xlsOrganize) {
	ws := x.book.Sheet(d.worksheet)
	if ws == nil {
		return
	}
	top, left, _, _ := d.region.Limits()
	label(c, d.source, 12, s.palette().Ink2)
	ui.Checkbox(c, i18n.T("sheet.data.myDataHasHeaders"), d.headerSignal()).Changed()
	label(c, i18n.T("sheet.m6.chooseColumns"), 12, s.palette().Ink2)
	ui.Scroll(c, func() {
		for i := range d.columns {
			ui.Key(c, i, func() {
				name := strings.TrimRight(sheet.FormatRef(sheet.Ref{Col: left + i}), "1")
				if d.headerSignal().Peek() {
					if title := xlsCellText(ws.Cell(top, left+i).Value); title != "" {
						name += " · " + title
					}
				}
				ui.Checkbox(c, name, d.columns[i]).Changed()
			})
		}
	}, layout.H(min(188, float32(len(d.columns))*28+8)), layout.Pad(4)).Border(1, s.palette().Line).Radius(5)
}

func (s *Shell) drawXLSSlicerFields(c *ui.Context, d *xlsOrganize) {
	index, _ := strconv.Atoi(d.slicer)
	if len(d.slicers) != 0 {
		options := []ui.Option{{Label: i18n.T("sheet.m6.newSlicer"), Value: "-1"}}
		for i, slicer := range d.slicers {
			options = append(options, ui.Option{Label: slicer.Caption + " · " + sheet.FormatRef(slicer.At), Value: strconv.Itoa(i)})
		}
		s.xlsFieldValue(c, i18n.T("sheet.m6.slicer"), func() string { return d.slicer }, d.setSlicer, options)
		index, _ = strconv.Atoi(d.slicer)
	}
	if index >= 0 && index < len(d.slicers) {
		ui.Input(c, d.querySignal()).Placeholder(i18n.T("sheet.data.search")).A11yLabel(i18n.T("sheet.data.search")).Changed()
		ui.Scroll(c, func() {
			all := true
			for _, choice := range d.selected {
				all = choice.Get(c) && all
			}
			allDraft := controlDraft(c, "slicer-select-all", all)
			if ui.Checkbox(c, i18n.T("sheet.data.selectAll"), allDraft).Changed() {
				for _, choice := range d.selected {
					choice.Set(allDraft.Peek())
				}
				widget.Changed(c)
			}
			query := strings.ToLower(d.querySignal().Peek())
			for i, value := range d.slicers[index].Choices {
				name := xlsPivotChoiceLabel(value)
				if strings.Contains(strings.ToLower(name), query) {
					ui.Key(c, fmt.Sprintf("%p", d.selected[i]), func() {
						ui.Checkbox(c, name, d.selected[i]).Changed()
					})
				}
			}
		}, layout.H(188), layout.Pad(4)).Border(1, s.palette().Line).Radius(5)
		return
	}
	options := make([]ui.Option, 0, len(d.targets))
	for i, target := range d.targets {
		options = append(options, ui.Option{Label: target.Sheet + " · " + target.Name, Value: strconv.Itoa(i)})
	}
	s.xlsFieldValue(c, i18n.T("sheet.m6.slicerSourceLabel"), func() string { return d.choice }, func(next string) { d.choice = next }, options)
	target, _ := strconv.Atoi(d.choice)
	fields := d.targets[target].Fields
	if !slices.Contains(fields, d.field) {
		d.field = fields[0]
	}
	s.xlsFieldValue(c, i18n.T("sheet.m6.field"), func() string { return d.field }, func(next string) { d.field = next }, ui.Opts(fields...))
	s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
}

func (x *xlsDocument) applyXLSOrganize(d *xlsOrganize) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	region, rangeErr := sheet.ParseRange(d.source)
	at, cellErr := sheet.ParseRef(d.target)
	switch d.command {
	case "x:duplicates":
		var columns []int
		_, left, _, _ := d.region.Limits()
		for i, checked := range d.columns {
			if checked.Peek() {
				columns = append(columns, left+i)
			}
		}
		count, err := x.book.RemoveDuplicates(d.worksheet, d.region, columns, d.headerSignal().Peek())
		if err == nil {
			x.doc.Dirty = x.book.Dirty()
			x.updateSelection()
			x.recalc(nil)
			widget.Toast(i18n.T("sheet.m6.duplicatesRemoved", "count", count))
		}
		return err
	case "x:table":
		if rangeErr == nil {
			return x.mutate(sheet.InsertTable{Sheet: d.worksheet, Range: region})
		}
	case "x:sparkline":
		if rangeErr == nil && cellErr == nil {
			return x.mutate(sheet.InsertSparkline{Sheet: d.worksheet, Sparkline: sheet.Sparkline{At: at, Source: region, Kind: sheet.SparklineKind(d.choice)}})
		}
	case "x:slicer":
		if index, _ := strconv.Atoi(d.slicer); index >= 0 {
			slicer := d.slicers[index]
			var values []sheet.Value
			for i, checked := range d.selected {
				if checked.Peek() {
					values = append(values, slicer.Choices[i])
				}
			}
			if len(values) == 0 {
				return i18n.Error("sheet.m6.selectSlicerItems")
			}
			if len(values) == len(slicer.Choices) {
				values = nil
			}
			return x.mutate(sheet.FilterSlicer{Slicer: slicer, Values: values})
		}
		if cellErr == nil {
			index, _ := strconv.Atoi(d.choice)
			target := d.targets[index]
			return x.mutate(sheet.InsertSlicer{Sheet: d.worksheet, At: at, TargetSheet: target.Sheet, Target: target.Name, Field: d.field})
		}
	}
	return i18n.Error("sheet.m6.invalidRange")
}

func paintXLSSparklines(list *paint.List, p theme.Palette, book *sheet.Workbook, ws *sheet.Sheet, grid sheetview.Grid) {
	for _, spark := range ws.Sparklines() {
		r := grid.RectOf(spark.At.Row, spark.At.Col).Inset(geom.VH(3, 4))
		if r.Empty() {
			continue
		}
		source := ws
		if spark.Source.Start.Sheet != "" {
			source = book.Sheet(spark.Source.Start.Sheet)
			if source == nil {
				continue
			}
		}
		ink := p.XLS
		if len(spark.Color) == 8 {
			ink = xlsColor(spark.Color[2:], ink)
		}
		top, left, bottom, right := spark.Source.Limits()
		length := max(bottom-top, right-left) + 1
		count := min(length, max(2, int(r.W)*2))
		points := make([]float64, count)
		minimum, maximum := math.Inf(1), math.Inf(-1)
		for i := range points {
			offset := i * (length - 1) / max(1, count-1)
			v := source.Cell(top+min(bottom-top, offset), left+min(right-left, offset)).Value
			points[i] = math.NaN()
			if v.Kind != sheet.Number {
				continue
			}
			points[i] = v.Num
			if spark.Kind == sheet.SparklineWinLoss {
				points[i] = math.Copysign(1, v.Num)
				if v.Num == 0 {
					points[i] = 0
				}
			}
			minimum, maximum = min(minimum, points[i]), max(maximum, points[i])
		}
		if math.IsInf(minimum, 1) {
			continue
		}
		if spark.Kind != sheet.SparklineLine {
			minimum, maximum = min(0, minimum), max(0, maximum)
		}
		y := func(value float64) float32 {
			if maximum == minimum {
				return r.Y + r.H/2
			}
			return r.Bottom() - float32((value-minimum)/(maximum-minimum))*r.H
		}
		baseline := y(0)
		step := r.W / float32(count)
		for i, value := range points {
			if math.IsNaN(value) {
				continue
			}
			cx, cy := r.X+(float32(i)+.5)*step, y(value)
			if spark.Kind == sheet.SparklineLine {
				if i > 0 && !math.IsNaN(points[i-1]) {
					list.Line(geom.Pt(cx-step, y(points[i-1])), geom.Pt(cx, cy), 1.4, ink)
				} else {
					list.Fill(geom.R(cx-.7, cy-.7, 1.4, 1.4), geom.Rad(.7), ink)
				}
			} else if cy != baseline {
				control := ink
				if value < 0 {
					control = p.Err
				}
				list.Fill(geom.R(cx-step*.35, min(cy, baseline), step*.7, float32(math.Abs(float64(cy-baseline)))), geom.Rad(0), control)
			}
		}
	}
}
