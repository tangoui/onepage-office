package shell

import (
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type xlsFillMenuDialog struct {
	action, sheet          string
	value, position, other string
	region                 sheet.Range
	form                   *ui.Signal[xlsFillMenuDialogFormValues]
}

type xlsFillMenuDialogFormValues struct {
	open  bool
	byRow bool
}

func (d *xlsFillMenuDialog) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsFillMenuDialogFormValues) *bool { return &v.open })
}

func (d *xlsFillMenuDialog) byRowSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsFillMenuDialogFormValues) *bool { return &v.byRow })
}

func (x *xlsDocument) xlsFillMenu() []widget.MenuItem {
	ws, v := x.current()
	open := func(action, position string) func() {
		return func() {
			x.advanced.fillMenu = xlsFillMenuDialog{action: action, sheet: ws.Name(), region: v.Primary(), position: position, form: ui.NewSignal(xlsFillMenuDialogFormValues{open: true})}
			if action == "fillDate" {
				x.advanced.fillMenu.value = time.Now().Format(time.DateOnly)
			}
		}
	}
	dir := func(key, icon string, direction sheet.Dir) widget.MenuItem {
		return widget.MenuItem{Label: i18n.T(key), Icon: icon, Run: func() { xlsToast(x.fillSelected(direction)) }}
	}
	return []widget.MenuItem{
		dir("sheet.menus.fillDown", "filld", sheet.Down),
		dir("sheet.menus.fillRight", "next", sheet.Right),
		dir("sheet.dropdown.fillUp", "up", sheet.Up),
		dir("sheet.dropdown.fillLeft", "prev", sheet.Left),
		{Label: i18n.T("sheet.dropdown.fillSequence"), Icon: "count", Run: x.openSeries},
		{Label: i18n.T("sheet.dropdown.fillBlank"), Run: open("fillBlank", "")},
		{Label: i18n.T("sheet.dropdown.insertCellText"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("sheet.dropdown.textAtStart"), Run: open("insertCellText", "0")},
				{Label: i18n.T("sheet.dropdown.textInMiddle"), Run: open("insertCellText", "")},
				{Label: i18n.T("sheet.dropdown.textAtEnd"), Run: open("insertCellText", "-1")},
			}
		}},
		{Label: i18n.T("sheet.dropdown.fillDate"), Icon: "calendar", Run: open("fillDate", "1")},
		{Separator: true},
		{Label: i18n.T("sheet.dropdown.fillAcrossSheets"), Disabled: len(x.sheetNames()) < 2, Run: open("fillAcrossSheets", "")},
		{Label: i18n.T("sheet.menus.series"), Run: x.openSeries},
	}
}

func (s *Shell) drawXLSFillMenuDialog(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.fillMenu
	if !d.openSignal().Get(c) {
		return
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.dropdown."+d.action), 500, func() {
		ui.Column(c, func() {
			label(c, xlsAdvancedRange(d.region), 12, s.palette().Ink3)
			switch d.action {
			case "fillBlank":
				s.xlsFieldValue(c, i18n.T("sheet.advanced.values"), func() string { return d.value }, func(next string) { d.value = next }, nil)
			case "insertCellText":
				s.xlsFieldValue(c, i18n.T("ribbon.toolbar.text"), func() string { return d.value }, func(next string) { d.value = next }, nil)
				if d.other == "middle" || d.position == "" {
					d.other = "middle"
					s.xlsFieldValue(c, i18n.T("sheet.dropdown.textPosition"), func() string { return d.position }, func(next string) { d.position = next }, nil)
				}
			case "fillDate":
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.startDate"), func() string { return d.value }, func(next string) { d.value = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.fill.stepValue"), func() string { return d.position }, func(next string) { d.position = next }, nil)
				ui.Checkbox(c, i18n.T("slides.menus.rows"), d.byRowSignal()).Changed()
			case "fillAcrossSheets":
				var options []ui.Option
				for _, name := range x.sheetNames() {
					if name != d.sheet {
						options = append(options, ui.Option{Label: name, Value: name})
					}
				}
				if len(options) > 0 && d.other == "" {
					d.other = options[0].Value
				}
				s.xlsFieldValue(c, i18n.T("sheet.dropdown.fillTargetSheet"), func() string { return d.other }, func(next string) { d.other = next }, options)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		var ops []sheet.Op
		switch d.action {
		case "fillBlank":
			cell, format := sheetview.ParseEntry(d.value, sheet.Cell{})
			ops = append(ops, sheet.FillBlankCells{Sheet: d.sheet, Range: d.region, Value: cell, NumFmt: format})
		case "insertCellText":
			position, err := strconv.Atoi(strings.TrimSpace(d.position))
			if err != nil || d.other == "middle" && position < 0 {
				return i18n.Error("sheet.dropdown.invalidTextPosition")
			}
			ops = append(ops, sheet.InsertCellText{Sheet: d.sheet, Range: d.region, Text: d.value, Position: position})
		case "fillDate":
			step, err := strconv.Atoi(strings.TrimSpace(d.position))
			if err != nil {
				return i18n.Error("sheet.fill.enterAValidStepValue")
			}
			ops = append(ops, sheet.FillDates{Sheet: d.sheet, Range: d.region, Start: d.value, Step: step, ByRow: d.byRowSignal().Peek()})
		case "fillAcrossSheets":
			ops = append(ops, sheet.FillAcrossSheets{Sheet: d.sheet, Target: d.other, Range: d.region})
		}
		if err := x.mutate(ops...); err != nil {
			return err
		}
		x.recalc(nil)
		return nil
	})
}
