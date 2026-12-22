package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func xlsCellText(v sheet.Value) string { return xlsDisplay(v, "@") }

// dataRegion finds the block containing the active cell. An explicit
// selection takes precedence over the surrounding data.
func (x *xlsDocument) dataRegion() sheet.Range {
	ws, v := x.current()
	rng := v.Primary()
	if rng.Start != rng.End {
		return rng
	}
	row, col := rng.Start.Row, rng.Start.Col
	top, left, bottom, right := row, col, row, col
	has := func(r, c int) bool {
		cell := ws.Cell(r, c)
		return cell.Value.Kind != sheet.Empty || cell.Formula != ""
	}
	for left > 0 && has(row, left-1) {
		left--
	}
	for right+1 < sheet.MaxCols && has(row, right+1) {
		right++
	}
	hasRow := func(row int) bool {
		for c := left; c <= right; c++ {
			if has(row, c) {
				return true
			}
		}
		return false
	}
	for top > 0 && hasRow(top-1) {
		top--
	}
	for bottom+1 < sheet.MaxRows && hasRow(bottom+1) {
		bottom++
	}
	// A merged title above headers is outside the tabular region.
	for _, m := range ws.Merges() {
		if m.Start.Row == top && m.End.Col > m.Start.Col && top < bottom {
			top = min(bottom, m.End.Row+1)
		}
	}
	return xlsRange(top, left, bottom, right)
}

func intersectsXLS(a, b sheet.Range) bool {
	at, al, ab, ar := a.Limits()
	bt, bl, bb, br := b.Limits()
	return at <= bb && ab >= bt && al <= br && ar >= bl
}

func (x *xlsDocument) sortRegion(region sheet.Range, header bool, keys []sheet.SortKey) error {
	ws, _ := x.current()
	for _, m := range ws.Merges() {
		if intersectsXLS(region, m) {
			return i18n.Error("sheet.data.thisOperationRequiresMergedCellsOfTheSame")
		}
	}
	if err := x.mutate(sheet.SortOp{Sheet: ws.Name(), Rng: region, HasHeader: header, Keys: keys}); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

type xlsSortDialog struct {
	open        bool
	region      sheet.Range
	levels      []*ui.Signal[xlsSortLevel]
	headerState *ui.Signal[bool]
}

func (d *xlsSortDialog) headerSignal() *ui.Signal[bool] {
	return formSignal(&d.headerState)
}

type xlsSortLevel struct{ column, basis, order string }

func (x *xlsDocument) openSort() {
	rng := x.dataRegion()
	col, _ := excelize.ColumnNumberToName(rng.Start.Col + 1)
	x.sort = xlsSortDialog{open: true, region: rng, levels: []*ui.Signal[xlsSortLevel]{ui.NewSignal(xlsSortLevel{col, i18n.T("ribbon.toolbar.number"), i18n.T("sheet.data.descending")})}, headerState: ui.NewSignal[bool](true)}
}

func (s *Shell) drawXLSSort(c *ui.Context, x *xlsDocument) {
	d := &x.sort
	if !d.open {
		return
	}
	ws, _ := x.current()
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.sort"), Width: 520, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					if s.xlsDialogButton(c, i18n.T("sheet.data.addLevel"), false, len(d.levels) >= 8) {
						d.levels = append(d.levels, ui.NewSignal(d.levels[len(d.levels)-1].Peek()))
						widget.Changed(c)
					}
					if s.xlsDialogButton(c, i18n.T("sheet.data.deleteLevel"), false, len(d.levels) == 1) {
						d.levels = d.levels[:len(d.levels)-1]
						widget.Changed(c)
					}
					ui.Div(c, layout.Grow(1))
					ui.Checkbox(c, i18n.T("sheet.data.myDataHasHeaders"), d.headerSignal()).Changed()
				}, layout.Middle(), layout.Gap(10))
				options := make([]ui.Option, 0, d.region.End.Col-d.region.Start.Col+1)
				for i := d.region.Start.Col; i <= d.region.End.Col; i++ {
					col, _ := excelize.ColumnNumberToName(i + 1)
					name := i18n.T("sheet.data.column") + col
					if title := xlsCellText(ws.Cell(d.region.Start.Row, i).Value); d.headerSignal().Peek() && title != "" {
						name = title
					}
					options = append(options, ui.Option{Label: name, Value: col})
				}
				ui.Column(c, func() {
					ui.Row(c, func() {
						label(c, i18n.T("slides.menus.columns"), 11.5, p.Ink3).Layout(layout.W(80))
						label(c, i18n.T("sheet.data.column2"), 11.5, p.Ink3).Layout(layout.MinW(0), layout.Grow(1))
						label(c, i18n.T("sheet.data.sortOn"), 11.5, p.Ink3).Layout(layout.W(110))
						label(c, i18n.T("sheet.data.order"), 11.5, p.Ink3).Layout(layout.W(110))
					}, layout.H(32), layout.Middle(), layout.PadVH(0, 10), layout.Gap(8)).Bg(p.Panel2)
					for i, level := range d.levels {
						ui.Key(c, fmt.Sprintf("%p", level), func() {
							ui.Row(c, func() {
								title := i18n.T("sheet.data.thenBy")
								if i == 0 {
									title = i18n.T("sheet.data.sortBy")
								}
								label(c, title, 12, p.Ink).Layout(layout.W(80))
								ui.Select(c, ui.Field(level, func(v *xlsSortLevel) *string { return &v.column }), options).Size(ui.Small).A11yLabel(i18n.T("sheet.data.column2")).Layout(layout.Grow(1), layout.MinW(0)).Changed()
								ui.Select(c, ui.Field(level, func(v *xlsSortLevel) *string { return &v.basis }), ui.Opts(i18n.T("ribbon.toolbar.number"), i18n.T("sheet.data.cellColor"), i18n.T("ribbon.toolbar.fontColor"))).Size(ui.Small).A11yLabel(i18n.T("sheet.data.sortOn")).Layout(layout.W(110)).Changed()
								ui.Select(c, ui.Field(level, func(v *xlsSortLevel) *string { return &v.order }), ui.Opts(i18n.T("sheet.data.descending"), i18n.T("sheet.data.ascending"))).Size(ui.Small).A11yLabel(i18n.T("sheet.data.order")).Layout(layout.W(110)).Changed()
							}, layout.Gap(8), layout.Middle(), layout.H(44), layout.PadVH(0, 10))
						})
					}
				}).Radius(6).Border(1, p.Line).Clip()
			}, layout.Pad(16), layout.Gap(12))
		},
		OnOK: func() bool {
			keys := make([]sheet.SortKey, 0, len(d.levels))
			for _, level := range d.levels {
				l := level.Peek()
				col, _ := excelize.ColumnNameToNumber(l.column)
				by := map[string]sheet.SortBy{i18n.T("sheet.data.cellColor"): sheet.SortByFill, i18n.T("ribbon.toolbar.fontColor"): sheet.SortByFontColor}[l.basis]
				keys = append(keys, sheet.SortKey{Col: col - 1, Desc: l.order == i18n.T("sheet.data.descending"), By: by})
			}
			err := x.sortRegion(d.region, d.headerSignal().Peek(), keys)
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

type xlsFilterPane struct {
	open       bool
	column     int
	anchor     ui.ID
	point      geom.Point
	checked    map[string]bool
	numeric    string
	first, end string
	numberOpen bool
	queryState *ui.Signal[string]
}

func (d *xlsFilterPane) querySignal() *ui.Signal[string] {
	return formSignal(&d.queryState)
}

type xlsFilterChoice struct {
	label string
	count int
}

func (x *xlsDocument) toggleFilter() error {
	ws, _ := x.current()
	if _, ok := ws.FilterRange(); ok {
		x.filter.open = false
		return x.mutate(sheet.ClearFilter{Sheet: ws.Name()})
	}
	rng := x.dataRegion()
	if rng.Start.Row == rng.End.Row {
		return i18n.Error("sheet.data.selectACellInTheDataRangeFirst")
	}
	return x.mutate(sheet.SetFilter{Sheet: ws.Name(), Rng: rng, Col: rng.Start.Col})
}

func (x *xlsDocument) setFilter(col int, allowed []string) error {
	ws, _ := x.current()
	rng, ok := ws.FilterRange()
	if !ok {
		return i18n.Error("sheet.data.noFilterRange")
	}
	return x.mutate(sheet.SetFilter{Sheet: ws.Name(), Rng: rng, Col: col, Allowed: allowed})
}

func (x *xlsDocument) filterChoices(col int, query string) []xlsFilterChoice {
	ws, _ := x.current()
	rng, _ := ws.FilterRange()
	query = strings.ToLower(strings.TrimSpace(query))
	counts := make(map[string]int)
	var order []string
	for r := rng.Start.Row + 1; r <= rng.End.Row; r++ {
		value := xlsCellText(ws.Cell(r, col).Value)
		if !strings.Contains(strings.ToLower(value), query) {
			continue
		}
		if counts[value] == 0 {
			order = append(order, value)
		}
		counts[value]++
	}
	out := make([]xlsFilterChoice, 0, len(order))
	for _, label := range order {
		out = append(out, xlsFilterChoice{label, counts[label]})
	}
	return out
}

func (x *xlsDocument) openFilter(col int, at geom.Point) {
	ws, _ := x.current()
	pane := xlsFilterPane{open: true, column: col, point: at, anchor: x.gridID, checked: make(map[string]bool)}
	for _, item := range x.filterChoices(col, "") {
		pane.checked[item.label] = ws.FilterAllows(col, item.label)
	}
	x.filter = pane
}

func (s *Shell) drawXLSFilter(c *ui.Context, x *xlsDocument) {
	d := &x.filter
	ws, _ := x.current()
	if d.open {
		p := s.palette()
		panel := ui.Overlay(c, ui.OverlayOptions{
			Anchor: d.anchor, AnchorRect: geom.R(d.point.X, d.point.Y, 1, 1), Place: ui.BottomStart,
		}, func() {
			ui.Column(c, func() {
				ui.Row(c, func() {
					for _, name := range []string{i18n.T("sheet.data.ascending"), i18n.T("sheet.data.descending")} {
						if s.xlsDialogButton(c, name, false, false) {
							rng, _ := ws.FilterRange()
							xlsToast(x.sortRegion(rng, true, []sheet.SortKey{{Col: d.column, Desc: name == i18n.T("sheet.data.descending")}}))
							d.open = false
						}
					}
				}, layout.Gap(6))
				filterType := i18n.T("sheet.data.numberFilters")
				for _, item := range x.filterChoices(d.column, "") {
					if _, err := strconv.ParseFloat(item.label, 64); item.label != "" && err != nil {
						filterType = i18n.T("sheet.data.textFilters")
						break
					}
				}
				if s.xlsDialogButton(c, filterType, false, false) {
					d.numeric = i18n.T("sheet.advancedvalidation.greaterThan")
					if filterType == i18n.T("sheet.data.textFilters") {
						d.numeric = i18n.T("sheet.data.contains")
					}
					d.open, d.numberOpen = false, true
				}
				if ws.FilteredColumn(d.column) && s.xlsDialogButton(c, i18n.T("sheet.data.clearFilter"), false, false) {
					xlsToast(x.setFilter(d.column, nil))
					d.open = false
				}
				ui.Input(c, d.querySignal()).Size(ui.Small).Placeholder(i18n.T("sheet.data.search")).A11yLabel(i18n.T("sheet.data.search")).Layout(layout.W(226)).Changed()
				choices := x.filterChoices(d.column, d.querySignal().Peek())
				ui.Scroll(c, func() {
					selected := true
					for _, req := range choices {
						selected = selected && d.checked[req.label]
					}
					selectedDraft := controlDraft(c, "filter-select-all", selected)
					if ui.Checkbox(c, i18n.T("sheet.data.selectAll"), selectedDraft).Changed() {
						for _, req := range choices {
							d.checked[req.label] = selectedDraft.Peek()
						}
						widget.Changed(c)
					}
					for _, req := range choices {
						ui.Key(c, req.label, func() {
							title, checked := req.label, d.checked[req.label]
							if title == "" {
								title = i18n.T("sheet.advanced.blank")
							}
							ui.Row(c, func() {
								checkedDraft := controlDraft(c, "filter-choice", checked)
								if ui.Checkbox(c, title, checkedDraft).Changed() {
									d.checked[req.label] = checkedDraft.Peek()
									widget.Changed(c)
								}
								ui.Div(c, layout.Grow(1))
								label(c, strconv.Itoa(req.count), 11, p.Ink3)
							}, layout.H(24), layout.Middle())
						})
					}
				}, layout.W(226), layout.H(min(190, 27+float32(len(choices))*24)), layout.Pad(4)).Border(1, p.Line).Radius(5)
				ui.Row(c, func() {
					ui.Div(c, layout.Grow(1))
					if s.xlsDialogButton(c, i18n.T("pdf.print.cancel"), false, false) {
						d.open = false
					}
					if s.xlsDialogButton(c, i18n.T("sheet.advanced.ok"), true, false) {
						allowed := make([]string, 0, len(d.checked))
						for value, ok := range d.checked {
							if ok {
								allowed = append(allowed, value)
							}
						}
						if len(allowed) == len(d.checked) {
							allowed = nil
						}
						xlsToast(x.setFilter(d.column, allowed))
						d.open = false
					}
				}, layout.Gap(6))
			}, layout.Gap(6))
		}, layout.Pad(8), layout.W(244)).Bg(p.Panel).Radius(6).Border(1, p.Line).Shadow(paperShadow()).
			Semantics(a11y.RoleDialog, i18n.T("ribbon.toolbar.filter"))
		if panel.Rect().W > 0 && c.PointerDownOutside(panel.Rect()) || c.EscapeAt(panel.ID()) {
			d.open = false
		}
	}
	if d.numberOpen {
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("sheet.data.customAutofilter"), Width: 400, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.xlsFieldValue(c, i18n.T("sheet.data.criteria"), func() string { return d.numeric }, func(next string) { d.numeric = next }, ui.Opts(i18n.T("sheet.advancedvalidation.greaterThan"), i18n.T("sheet.advancedvalidation.lessThan"), i18n.T("sheet.advancedvalidation.between"), i18n.T("sheet.data.top10Items"), i18n.T("sheet.advancedcondition.aboveAverage"), i18n.T("sheet.advancedcondition.belowAverage"), i18n.T("sheet.data.contains"), i18n.T("sheet.data.beginsWith"), i18n.T("sheet.data.endsWith")))
					s.xlsFieldValue(c, i18n.T("sheet.advanced.values"), func() string { return d.first }, func(next string) { d.first = next }, nil)
					if d.numeric == i18n.T("sheet.advancedvalidation.between") {
						s.xlsFieldValue(c, i18n.T("sheet.data.andLessThanOrEqualTo"), func() string { return d.end }, func(next string) { d.end = next }, nil)
					}
				}, layout.Pad(16), layout.Gap(8))
			},
			OnOK: func() bool {
				err := x.applyNumericFilter()
				xlsToast(err)
				return err == nil
			},
		}, &d.numberOpen)
	}
}

func (x *xlsDocument) applyNumericFilter() error {
	d := x.filter
	choices := x.filterChoices(d.column, "")
	first, firstErr := strconv.ParseFloat(d.first, 64)
	last, lastErr := strconv.ParseFloat(d.end, 64)
	var total float64
	var numbers []float64
	for _, choice := range choices {
		if value, err := strconv.ParseFloat(choice.label, 64); err == nil {
			total += value * float64(choice.count)
			for range choice.count {
				numbers = append(numbers, value)
			}
		}
	}
	switch d.numeric {
	case i18n.T("sheet.advancedvalidation.greaterThan"), i18n.T("sheet.advancedvalidation.lessThan"), i18n.T("sheet.advancedvalidation.between"):
		if firstErr != nil || d.numeric == i18n.T("sheet.advancedvalidation.between") && lastErr != nil {
			return i18n.Error("sheet.data.enterAValidFilterValue")
		}
	case i18n.T("sheet.data.top10Items"):
		if len(numbers) == 0 {
			return i18n.Error("sheet.data.thisColumnHasNoNumbers")
		}
		if firstErr != nil {
			first = 10
		}
		slices.Sort(numbers)
		first = numbers[len(numbers)-max(1, min(len(numbers), int(first)))]
	case i18n.T("sheet.advancedcondition.aboveAverage"), i18n.T("sheet.advancedcondition.belowAverage"):
		if len(numbers) == 0 {
			return i18n.Error("sheet.data.thisColumnHasNoNumbers")
		}
		first = total / float64(len(numbers))
	}
	allowed := make([]string, 0, len(choices))
	for _, choice := range choices {
		value, err := strconv.ParseFloat(choice.label, 64)
		q, t := strings.ToLower(d.first), strings.ToLower(choice.label)
		match := false
		switch d.numeric {
		case i18n.T("sheet.advancedvalidation.greaterThan"), i18n.T("sheet.advancedcondition.aboveAverage"):
			match = err == nil && value > first
		case i18n.T("sheet.advancedvalidation.lessThan"), i18n.T("sheet.advancedcondition.belowAverage"):
			match = err == nil && value < first
		case i18n.T("sheet.advancedvalidation.between"):
			match = err == nil && value >= first && value <= last
		case i18n.T("sheet.data.top10Items"):
			match = err == nil && value >= first
		case i18n.T("sheet.data.contains"):
			match = strings.Contains(t, q)
		case i18n.T("sheet.data.beginsWith"):
			match = strings.HasPrefix(t, q)
		case i18n.T("sheet.data.endsWith"):
			match = strings.HasSuffix(t, q)
		}
		if match {
			allowed = append(allowed, choice.label)
		}
	}
	return x.setFilter(d.column, allowed)
}

func xlsFilterPress(e input.Pointer, bounds geom.Rect, g geom.Rect) bool {
	return e.Kind == input.Press && e.Button == input.ButtonLeft && g.Offset(bounds.X, bounds.Y).Contains(e.Pos)
}
