package shell

import (
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsConditions struct {
	percent                     bool
	open, manager               bool
	kind                        sheet.CondKind
	title, first, second, style string
}

var xlsCondPresets = i18n.ByLocale(func() []struct{ label, fill, ink string } {
	return []struct{ label, fill, ink string }{
		{i18n.T("sheet.condition.lightRedFillWithDarkRedText"), "FFC7CE", "9C0006"},
		{i18n.T("sheet.condition.yellowFillWithDarkYellowText"), "FFEB9C", "9C5700"},
		{i18n.T("sheet.condition.greenFillWithDarkGreenText"), "C6EFCE", "006100"},
		{i18n.T("sheet.condition.lightRedFill"), "FFC7CE", ""},
		{i18n.T("sheet.condition.redText"), "", "C00000"},
		{i18n.T("sheet.condition.redBorder"), "", ""},
	}
})

func (x *xlsDocument) addCondition(r sheet.Range, rule sheet.CondRule) error {
	ws, _ := x.current()
	return x.mutate(sheet.AddCondFmt{Sheet: ws.Name(), Rng: r, Rule: rule})
}

func (x *xlsDocument) conditionRegion() sheet.Range {
	_, v := x.current()
	r := v.Primary()
	if r.Start == r.End {
		data := x.dataRegion()
		if data.End.Row > data.Start.Row {
			top := data.Start.Row
			ws, _ := x.current()
			if ws.Cell(top, r.Start.Col).Value.Kind == sheet.String {
				top++
			}
			r = xlsRange(top, r.Start.Col, data.End.Row, r.Start.Col)
		}
	}
	return r
}

func (x *xlsDocument) styleAt(ws *sheet.Sheet, row, col int, cell sheet.Cell) (sheet.Style, *sheet.Bar) {
	st := sheet.Style{}
	if cell.StyleID != 0 {
		st = x.book.Style(cell.StyleID)
	}
	if !ws.HasConditions() {
		return st, nil
	}
	patch, bar, ok := ws.CondStyle(row, col)
	if ok {
		if patch.Fill != nil {
			st.Fill = *patch.Fill
		}
		if patch.FontColor != nil {
			st.Font.Color = *patch.FontColor
		}
		if patch.Border != nil {
			st.Border = *patch.Border
		}
		if patch.Bold != nil {
			st.Font.Bold = *patch.Bold
		}
		if patch.Italic != nil {
			st.Font.Italic = *patch.Italic
		}
	}
	return st, bar
}

func (x *xlsDocument) openCondition(kind sheet.CondKind, title string) {
	d := xlsConditions{open: true, kind: kind, title: title, first: "0", second: "1", style: xlsCondPresets()[0].label}
	if kind == sheet.CondTop || kind == sheet.CondBottom {
		d.first = "10"
	}
	if kind == sheet.CondTextContains {
		d.first = ""
	}
	x.conditions = d
}

func (s *Shell) drawXLSConditions(c *ui.Context, x *xlsDocument) {
	d := &x.conditions
	p := s.palette()
	if d.open {
		widget.Dialog(c, &widget.DialogSpec{
			Title: d.title, Width: 440, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					label(c, i18n.T("sheet.condition.formatCellsThatMeetTheCondition"), 13, p.Ink2)
					field := i18n.T("sheet.advanced.values")
					if d.kind == sheet.CondTop || d.kind == sheet.CondBottom {
						field = i18n.T("sheet.condition.numberOfItems")
						if d.percent {
							field = i18n.T("ribbon.toolbar.percentage")
						}
					}
					s.xlsFieldValue(c, field, func() string { return d.first }, func(next string) { d.first = next }, nil)
					if d.kind == sheet.CondBetween {
						s.xlsFieldValue(c, i18n.T("sheet.advancedvalidation.maximum"), func() string { return d.second }, func(next string) { d.second = next }, nil)
					}
					options := make([]string, len(xlsCondPresets()))
					for i, preset := range xlsCondPresets() {
						options[i] = preset.label
					}
					s.xlsFieldValue(c, i18n.T("sheet.condition.setTo"), func() string { return d.style }, func(next string) { d.style = next }, ui.Opts(options...))
				}, layout.Pad(16), layout.Gap(9))
			},
			OnOK: func() bool {
				err := x.applyConditionDialog()
				xlsToast(err)
				return err == nil
			},
		}, &d.open)
	}
	if d.manager {
		ws, _ := x.current()
		widget.Dialog(c, &widget.DialogSpec{
			Title: i18n.T("sheet.condition.conditionalFormattingRulesManager"), Width: 560, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if s.xlsDialogButton(c, i18n.T("sheet.condition.newRule"), false, false) {
						x.openCondition(sheet.CondGreater, i18n.T("sheet.condition.newFormattingRule"))
					}
					s.xlsDialogSection(c, i18n.T("sheet.condition.rulesAppliedInOrder"))
					rules := ws.ConditionalRanges()
					if len(rules) == 0 {
						label(c, i18n.T("sheet.condition.thisWorksheetHasNoConditionalFormattingRulesYet"), 12.5, p.Ink3)
					}
					for _, r := range rules {
						ui.Row(c, func() {
							name := sheet.FormatRef(r.Start) + ":" + sheet.FormatRef(r.End)
							label(c, name, 13, p.Ink).FontFamily("monospace").Layout(layout.Grow(1))
							if s.xlsDialogButton(c, i18n.T("ribbon.toolbar.delete"), false, false) {
								xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name(), Rng: &r}))
							}
						}, layout.Middle(), layout.Gap(8))
					}
				}, layout.Pad(16), layout.Gap(8))
			},
		}, &d.manager)
	}
}

func (x *xlsDocument) applyConditionDialog() error {
	d := x.conditions
	rule := sheet.CondRule{Kind: d.kind, Percent: d.percent}
	switch d.kind {
	case sheet.CondTextContains:
		rule.First = sheet.Value{Kind: sheet.String, Str: d.first}
	case sheet.CondDuplicate:
	case sheet.CondTop, sheet.CondBottom:
		p, err := strconv.Atoi(d.first)
		if err != nil || p <= 0 {
			return i18n.Error("sheet.condition.enterAValidNumberOfItems")
		}
		rule.N = p
	default:
		first, err := strconv.ParseFloat(d.first, 64)
		if err != nil {
			return i18n.Error("sheet.condition.enterAValidValue")
		}
		rule.First = sheet.Value{Kind: sheet.Number, Num: first}
		if d.kind == sheet.CondBetween {
			second, err := strconv.ParseFloat(d.second, 64)
			if err != nil || first > second {
				return i18n.Error("sheet.condition.enterAValidMaximum")
			}
			rule.Second = sheet.Value{Kind: sheet.Number, Num: second}
		}
	}
	for _, preset := range xlsCondPresets() {
		if preset.label != d.style {
			continue
		}
		if preset.fill != "" {
			rule.Style.Fill = &preset.fill
		}
		if preset.ink != "" {
			rule.Style.FontColor = &preset.ink
		}
		if preset.label == i18n.T("sheet.condition.redBorder") {
			edge := sheet.BorderSide{Style: 1, Color: "C00000"}
			rule.Style.Border = xlsPtr([4]sheet.BorderSide{edge, edge, edge, edge})
		}
		break
	}
	return x.addCondition(x.conditionRegion(), rule)
}
