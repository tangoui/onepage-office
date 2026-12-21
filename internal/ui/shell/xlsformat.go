package shell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func xlsPtr[T any](value T) *T { return &value }

var xlsFormatNames = i18n.ByLocale(func() []string {
	return []string{i18n.T("ribbon.toolbar.general"), i18n.T("ribbon.toolbar.number"), i18n.T("ribbon.toolbar.currency"), i18n.T("ribbon.toolbar.accounting"), i18n.T("ribbon.toolbar.percentage"), i18n.T("ribbon.toolbar.scientific"), i18n.T("ribbon.toolbar.date"), i18n.T("ribbon.toolbar.text")}
})
var xlsFormatCodes = []string{"General", "#,##0.00", "¥#,##0.00", "¥ #,##0.00", "0.0%", "0.00E+00", "yyyy/m/d", "@"}
var xlsFontNames = []string{"微软雅黑", "宋体", "等线", "黑体", "楷体", "Arial", "Times New Roman"}

type xlsCellForm struct {
	style sheet.Style
	size  string
}

type xlsCellDialog struct {
	open    bool
	tab     int
	form    *ui.Signal[xlsCellForm]
	preview string
}

func (x *xlsDocument) activeStyle() sheet.Style {
	ws, v := x.current()
	at := v.Active()
	return x.book.Style(ws.Cell(at.Row, at.Col).StyleID)
}

func (x *xlsDocument) applyStyle(patch sheet.StylePatch) error {
	ws, v := x.current()
	var ops []sheet.Op
	names := []string{ws.Name()}
	if x.groupSheets {
		names = x.sheetNames()
	}
	for _, region := range v.Ranges() {
		t, l, b, r := region.Limits()
		if int64(b-t+1)*int64(r-l+1) > 2_000_000 {
			rows, cols := ws.Bounds()
			region = xlsRange(t, l, max(t, min(b, rows-1)), max(l, min(r, cols-1)))
		}
		for _, name := range names {
			if x.book.Sheet(name).Protected() {
				return fmt.Errorf(i18n.T("sheet.format.worksheetIsProtectedCellsCanTBeFormatted"), name)
			}
			ops = append(ops, sheet.SetStyle{Sheet: name, Rng: region, Patch: patch})
		}
	}
	return x.mutate(ops...)
}

func xlsFullStyle(s sheet.Style) sheet.StylePatch {
	return sheet.StylePatch{
		FontName: &s.Font.Name, FontSize: &s.Font.Size, Bold: &s.Font.Bold, Italic: &s.Font.Italic,
		Underline: &s.Font.Underline, Strike: &s.Font.Strike, FontColor: &s.Font.Color,
		Fill: &s.Fill, Border: &s.Border, Wrap: &s.Wrap, HAlign: &s.HAlign, VAlign: &s.VAlign,
		NumFmt: &s.NumFmt, Indent: &s.Indent, Locked: &s.Locked, FormulaHidden: &s.FormulaHidden,
	}
}

func (x *xlsDocument) armPainter() {
	style := x.activeStyle()
	x.painter = &style
}

func (x *xlsDocument) applyPainter() error {
	if x.painter == nil {
		return nil
	}
	style := *x.painter
	x.painter = nil
	return x.applyStyle(xlsFullStyle(style))
}

func (x *xlsDocument) openFormat(tab int) {
	style := x.activeStyle()
	if style.Font.Name == "" || style.Font.Name == "Calibri" {
		style.Font.Name = "微软雅黑"
	}
	if style.Font.Size <= 0 {
		style.Font.Size = 11
	}
	ws, v := x.current()
	at := v.Active()
	x.format = xlsCellDialog{
		open: true, tab: max(0, min(5, tab)),
		form:    ui.NewSignal(xlsCellForm{style: style, size: strconv.FormatFloat(style.Font.Size, 'f', -1, 64)}),
		preview: sheetCellPreview(ws, at, style.NumFmt),
	}
}

func sheetCellPreview(ws *sheet.Sheet, at sheet.Ref, format string) string {
	return xlsDisplay(ws.Cell(at.Row, at.Col).Value, format)
}

func (x *xlsDocument) applyCellFormat() error {
	form := formSignal(&x.format.form).Peek()
	value, err := strconv.ParseFloat(form.size, 64)
	if err != nil || value < 1 || value > 409 {
		return i18n.Error("sheet.format.enterAValidFontSize")
	}
	form.style.Font.Size = value
	x.format.form.Set(form)
	return x.applyStyle(xlsFullStyle(form.style))
}

func (s *Shell) drawXLSFormat(c *ui.Context, x *xlsDocument) {
	d := &x.format
	if !d.open {
		return
	}
	form := formSignal(&d.form)
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("sheet.format.formatCells"), Width: 560, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				for i, name := range []string{i18n.T("sheet.format.number"), i18n.T("ribbon.toolbar.align"), i18n.T("ribbon.toolbar.font"), i18n.T("ribbon.toolbar.border"), i18n.T("sheet.format.pattern"), i18n.T("sheet.format.protect")} {
					color := p.Ink2
					if i == d.tab {
						color = p.XLS
					}
					box := ui.Row(c, func() { label(c, name, 12.8, color) }, layout.H(46), layout.PadVH(0, 13), layout.Middle()).Semantics(a11y.RoleTab, name)
					if i == d.tab {
						box.A11yState(a11y.Selected).PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X, r.Bottom()-2, r.W, 2), geom.Rad(0), p.XLS) })
					}
					if box.Focusable(input.CursorPointer).Clicked {
						d.tab = i
						widget.Changed(c)
					}
				}
			}, layout.Padding(geom.Insets{Left: 12})).PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X, r.Bottom()-1, r.W, 1), geom.Rad(0), p.Line) })
			ui.Column(c, func() {
				switch d.tab {
				case 0:
					s.drawXLSNumbers(c, x)
				case 1:
					s.xlsSignalField(c, i18n.T("sheet.format.horizontalAlignment"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.HAlign }), xlsOptions([]string{i18n.T("ribbon.toolbar.general"), i18n.T("ribbon.toolbar.alignLeft"), i18n.T("ribbon.toolbar.center"), i18n.T("ribbon.toolbar.alignRight")}, []string{"general", "left", "center", "right"}))
					s.xlsSignalField(c, i18n.T("sheet.format.verticalAlignment"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.VAlign }), xlsOptions([]string{i18n.T("sheet.format.top"), i18n.T("ribbon.toolbar.center"), i18n.T("sheet.format.bottom")}, []string{"top", "center", "bottom"}))
					ui.Checkbox(c, i18n.T("ribbon.toolbar.wrapText"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.Wrap })).Changed()
				case 2:
					s.xlsSignalField(c, i18n.T("ribbon.toolbar.font"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.Font.Name }), ui.Opts(xlsFontNames...))
					s.xlsSignalField(c, i18n.T("ribbon.toolbar.fontSize"), ui.Field(form, func(v *xlsCellForm) *string { return &v.size }), ui.Opts("8", "9", "10", "11", "12", "14", "16", "18", "20", "24", "28", "36"))
					ui.Row(c, func() {
						ui.Checkbox(c, i18n.T("ribbon.toolbar.bold"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.Font.Bold })).Changed()
						ui.Checkbox(c, i18n.T("ribbon.toolbar.italic"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.Font.Italic })).Changed()
						ui.Checkbox(c, i18n.T("ribbon.toolbar.strikethrough"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.Font.Strike })).Changed()
					}, layout.Gap(14))
					s.xlsSignalField(c, i18n.T("ribbon.toolbar.underline"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.Font.Underline }), xlsOptions([]string{i18n.T("ribbon.toolbar.none"), i18n.T("sheet.format.singleUnderline"), i18n.T("sheet.format.doubleUnderline")}, []string{"", "single", "double"}))
					s.xlsSignalField(c, i18n.T("word.appearance.color"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.Font.Color }), nil)
				case 3:
					for i, field := range []string{i18n.T("sheet.format.leftBorder"), i18n.T("sheet.format.rightBorder"), i18n.T("sheet.format.topBorder"), i18n.T("sheet.format.bottomBorder")} {
						checked := form.Peek().style.Border[i].Style > 0
						if bindField(c, &checked, func(signal *ui.Signal[bool]) *ui.CheckboxW {
							// TODO(signals-field)
							return ui.Checkbox(c, field, signal)
						}).Changed() {
							border := sheet.BorderSide{}
							if checked {
								border = sheet.BorderSide{Style: 1, Color: "1F2328"}
							}
							form.Update(func(v xlsCellForm) xlsCellForm {
								v.style.Border[i] = border
								return v
							})
						}
					}
				case 4:
					s.xlsSignalField(c, i18n.T("ribbon.toolbar.fillColor"), ui.Field(form, func(v *xlsCellForm) *string { return &v.style.Fill }), nil)
					ui.Div(c, layout.H(53)).Bg(xlsColor(form.Peek().style.Fill, p.Panel2)).Border(1, p.Line).Radius(5)
				case 5:
					ui.Checkbox(c, i18n.T("sheet.format.locked"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.Locked })).Changed()
					ui.Checkbox(c, i18n.T("sheet.format.hideFormulas"), ui.Field(form, func(v *xlsCellForm) *bool { return &v.style.FormulaHidden })).Changed()
				}
			}, layout.Pad(16), layout.MinH(210), layout.Gap(9))
		},
		OnOK: func() bool {
			err := x.applyCellFormat()
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (s *Shell) drawXLSNumbers(c *ui.Context, x *xlsDocument) {
	d := &x.format
	form := formSignal(&d.form)
	form.Get(c)
	p := s.palette()
	names := []int{0, 1, 2, 3, 6, 4, 5, 7}
	cat := 0
	for i, code := range xlsFormatCodes {
		if code == form.Peek().style.NumFmt {
			cat = i
			break
		}
	}
	if cat == 0 {
		switch {
		case strings.Contains(form.Peek().style.NumFmt, "%"):
			cat = 4
		case strings.Contains(form.Peek().style.NumFmt, "E+"):
			cat = 5
		case strings.Contains(form.Peek().style.NumFmt, "¥"):
			cat = 2
		case strings.Contains(form.Peek().style.NumFmt, "#") || strings.Contains(form.Peek().style.NumFmt, "0"):
			cat = 1
		}
	}
	desc := []string{
		i18n.T("sheet.format.generalCellsHaveNoSpecificNumberFormat"),
		i18n.T("sheet.format.numberIsUsedForGeneralDisplayOfNumbers"),
		i18n.T("sheet.format.currencyIsUsedForGeneralMonetaryValues"),
		i18n.T("sheet.format.accountingAlignsCurrencySymbolsAndDecimalPointsIn"),
		i18n.T("sheet.format.multipliesTheCellValueBy100AndDisplays"),
		i18n.T("sheet.format.displaysNumbersInScientificNotation"),
		i18n.T("sheet.format.displaysDateSerialNumbersAsDates"),
		i18n.T("sheet.format.textTreatsNumbersAsTextAndDisplaysThem"),
	}
	ui.Row(c, func() {
		ui.Column(c, func() {
			s.xlsDialogSection(c, i18n.T("sheet.format.category"))
			ui.Column(c, func() {
				for _, i := range names {
					ink := p.Ink
					if i == cat {
						ink = p.XLS
					}
					box := ui.Row(c, func() { label(c, xlsFormatNames()[i], 12.8, ink) }, layout.H(28), layout.PadVH(0, 8), layout.Middle()).Radius(4)
					if i == cat {
						box.Bg(p.KindSoft(x.doc.Kind)).A11yState(a11y.Selected)
					}
					if buttonHit(c, box, xlsFormatNames()[i], false, p.Hover).Clicked {
						ui.Field(form, func(v *xlsCellForm) *string { return &v.style.NumFmt }).Set(xlsFormatCodes[i])
						widget.Changed(c)
					}
				}
			}, layout.Pad(3)).Border(1, p.Line).Radius(5)
		}, layout.W(150), layout.Shrink(0), layout.Gap(4))
		ui.Column(c, func() {
			ws, v := x.current()
			d.preview = sheetCellPreview(ws, v.Active(), form.Peek().style.NumFmt)
			s.xlsDialogSection(c, i18n.T("sheet.format.sample"))
			ui.Row(c, func() { label(c, d.preview, 13, p.Ink).FontFamily("monospace") }, layout.H(36), layout.PadVH(0, 10), layout.Middle()).Bg(p.Panel2).Border(1, p.Line).Radius(6)
			if cat >= 1 && cat <= 5 {
				ui.Row(c, func() {
					label(c, i18n.T("sheet.format.decimalPlaces"), 12.8, p.Ink2).Layout(layout.Grow(1))
					if s.xlsDialogButton(c, "−", false, false) {
						ui.Field(form, func(v *xlsCellForm) *string { return &v.style.NumFmt }).Set(xlsChangeDecimals(form.Peek().style.NumFmt, -1))
					}
					if s.xlsDialogButton(c, "＋", false, false) {
						ui.Field(form, func(v *xlsCellForm) *string { return &v.style.NumFmt }).Set(xlsChangeDecimals(form.Peek().style.NumFmt, 1))
					}
				}, layout.Middle(), layout.Gap(5))
			}
			ui.Text(c, desc[cat]).Size(12).Color(p.Ink3)
		}, layout.Grow(1), layout.MinW(0), layout.Gap(5), layout.Stretch())
	}, layout.Gap(16))
}
func (s *Shell) xlsField(c *ui.Context, title string, value *string, choices []ui.Option) {
	ui.Row(c, func() {
		label(c, title, 12.8, s.palette().Ink2).Layout(layout.W(85), layout.Shrink(0))
		if len(choices) > 0 {
			bindField(c, value, func(signal *ui.Signal[string]) *ui.SelectW {
				// TODO(signals-field)
				return ui.Select(c, signal, choices).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0))
			})
		} else {
			bindField(c, value, func(signal *ui.Signal[string]) *ui.InputW {
				// TODO(signals-field)
				return ui.Input(c, signal).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0))
			})
		}
	}, layout.Gap(8), layout.Middle())
}

func (s *Shell) xlsSignalField(c *ui.Context, title string, value *ui.Signal[string], choices []ui.Option) {
	ui.Row(c, func() {
		label(c, title, 12.8, s.palette().Ink2).Layout(layout.W(85), layout.Shrink(0))
		if len(choices) > 0 {
			ui.Select(c, value, choices).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		} else {
			ui.Input(c, value).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		}
	}, layout.Gap(8), layout.Middle())
}

func xlsOptions(labels, values []string) []ui.Option {
	out := make([]ui.Option, len(labels))
	for i, label := range labels {
		out[i] = ui.Option{Label: label, Value: values[i]}
	}
	return out
}

func xlsNumFormat(label string) string {
	for i, name := range xlsFormatNames() {
		if label == name {
			return xlsFormatCodes[i]
		}
	}
	return map[string]string{"cur": "¥#,##0.00", "pct": "0.0%", "num": "#,##0", "": "General"}[label]
}

func xlsChangeDecimals(code string, delta int) string {
	if code == "" || code == "General" || code == "@" {
		code = "0"
	}
	head, rest, dotted := strings.Cut(code, ".")
	if !dotted {
		if delta < 0 {
			return code
		}
		suffix := strings.TrimLeft(code, "#0,")
		return strings.TrimSuffix(code, suffix) + ".0" + suffix
	}
	decimals := len(rest) - len(strings.TrimLeft(rest, "0"))
	suffix := rest[decimals:]
	decimals = max(0, min(15, decimals+delta))
	if decimals == 0 {
		return head + suffix
	}
	return head + "." + strings.Repeat("0", decimals) + suffix
}
