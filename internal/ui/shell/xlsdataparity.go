package shell

import (
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsDataTools struct {
	duplicates, extract                     bool
	action, name, source, reference, target string
	function                                string
	items                                   []string
	region                                  sheet.Range
	form                                    *ui.Signal[xlsDataToolsFormValues]
}

type xlsDataToolsFormValues struct {
	open       bool
	topLabels  bool
	leftLabels bool
	choice     string
}

func (d *xlsDataTools) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsDataToolsFormValues) *bool { return &v.open })
}

func (d *xlsDataTools) topLabelsSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsDataToolsFormValues) *bool { return &v.topLabels })
}

func (d *xlsDataTools) leftLabelsSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsDataToolsFormValues) *bool { return &v.leftLabels })
}

func (d *xlsDataTools) choiceSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsDataToolsFormValues) *string { return &v.choice })
}

func (x *xlsDocument) openXLSDataTool(action string) {
	ws, v := x.current()
	d := xlsDataTools{action: action, name: ws.Name(), region: v.Primary(), source: xlsAdvancedRange(x.dataRegion()), target: sheet.FormatRef(v.Active()), function: "sum", form: ui.NewSignal(xlsDataToolsFormValues{open: true})}
	if action == "x:consolidate" {
		_, left, bottom, _ := x.dataRegion().Limits()
		d.target = sheet.FormatRef(sheet.Ref{Row: min(bottom+2, sheet.MaxRows-1), Col: left})
	}
	if action == "x:dropdown-list" {
		d.items, _ = x.book.ValidationChoices(ws.Name(), v.Active())
	}
	x.advanced.dataTools = d
}

func (s *Shell) xlsDataCompareMenu(x *xlsDocument) []widget.MenuItem {
	var items []widget.MenuItem
	for index, key := range []string{"markDuplicates", "markUnique", "extractDuplicates", "extractUnique"} {
		items = append(items, widget.MenuItem{Label: i18n.T("sheet.parity." + key), Icon: "dup",
			Run: func() {
				x.openXLSDataTool("x:data-compare")
				d := &x.advanced.dataTools
				d.duplicates, d.extract = index%2 == 0, index >= 2
			},
		})
	}
	return items
}

func (s *Shell) drawXLSDataTools(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.dataTools
	if !d.openSignal().Get(c) {
		return
	}
	var key string
	switch d.action {
	case "x:data-compare":
		key = "dataCompare"
	case "x:consolidate":
		key = "consolidate"
	case "x:dropdown-list":
		key = "dropdownList"
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.parity."+key), 520, func() {
		ui.Column(c, func() {
			switch d.action {
			case "x:data-compare":
				s.xlsFieldValue(c, i18n.T("sheet.parity.source"), func() string { return d.source }, func(next string) { d.source = next }, nil)
				s.xlsFieldValue(c, i18n.T("sheet.parity.reference"), func() string { return d.reference }, func(next string) { d.reference = next }, nil)
			case "x:consolidate":
				s.xlsFieldValue(c, i18n.T("sheet.parity.function"), func() string { return d.function }, func(next string) { d.function = next }, xlsAggregateOptions())
				s.xlsFieldValue(c, i18n.T("sheet.advanced.startingCell"), func() string { return d.target }, func(next string) { d.target = next }, nil)
				s.drawXLSDataItems(c, d, i18n.T("sheet.parity.reference"), false)
				ui.Checkbox(c, i18n.T("sheet.parity.topLabels"), d.topLabelsSignal()).Changed()
				ui.Checkbox(c, i18n.T("sheet.parity.leftLabels"), d.leftLabelsSignal()).Changed()
			case "x:dropdown-list":
				label(c, xlsAdvancedRange(d.region), 12, s.palette().Ink3)
				s.drawXLSDataItems(c, d, i18n.T("sheet.parity.listItem"), true)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error { return x.applyXLSDataTool() })
}

func (s *Shell) drawXLSDataItems(c *ui.Context, d *xlsDataTools, field string, reorder bool) {
	ui.Row(c, func() {
		ui.Input(c, d.choiceSignal()).A11yLabel(field).Placeholder(field).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		if s.xlsDialogButton(c, i18n.T("sheet.parity.add"), false, strings.TrimSpace(d.choiceSignal().Peek()) == "") {
			d.items = append(d.items, strings.TrimSpace(d.choiceSignal().Peek()))
			d.choiceSignal().Set("")
		}
	}, layout.Gap(8), layout.Middle())
	if len(d.items) == 0 {
		return
	}
	ui.Scroll(c, func() {
		next, moveTo, remove := -1, -1, -1
		for i, item := range d.items {
			ui.Key(c, i, func() {
				ui.Row(c, func() {
					label(c, item, 12, s.palette().Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
					if reorder {
						if s.xlsDialogButton(c, i18n.T("ribbon.toolbar.moveUp"), false, i == 0) {
							next, moveTo = i, i-1
						}
						if s.xlsDialogButton(c, i18n.T("ribbon.toolbar.moveDown"), false, i+1 == len(d.items)) {
							next, moveTo = i, i+1
						}
					}
					if s.xlsDialogButton(c, i18n.T("pdf.toolpage.remove"), false, false) {
						remove = i
					}
				}, layout.Gap(6), layout.Middle())
			})
		}
		if remove >= 0 {
			d.items = append(d.items[:remove], d.items[remove+1:]...)
		} else if next >= 0 {
			d.items[next], d.items[moveTo] = d.items[moveTo], d.items[next]
		}
	}, layout.H(min(145, 34*float32(len(d.items))+8)), layout.Gap(4), layout.Pad(4))
}

func (x *xlsDocument) applyXLSDataTool() error {
	d := &x.advanced.dataTools
	switch d.action {
	case "x:data-compare":
		source, err := sheet.ParseRange(strings.TrimSpace(d.source))
		if err != nil {
			return i18n.Error("sheet.m6.invalidRange")
		}
		reference, err := sheet.ParseRange(strings.TrimSpace(d.reference))
		if err != nil {
			return i18n.Error("sheet.m6.invalidRange")
		}
		op := sheet.CompareData{Sheet: d.name, Source: source, ReferenceSheet: d.name, Reference: reference, Duplicates: d.duplicates}
		if d.extract {
			base := i18n.T("sheet.parity.dataCompare")
			op.ResultSheet = base
			for i := 2; x.book.Sheet(op.ResultSheet) != nil; i++ {
				op.ResultSheet = base + strconv.Itoa(i)
			}
		}
		if err := x.mutate(op); err != nil {
			return err
		}
		if op.ResultSheet != "" {
			return x.switchSheet(op.ResultSheet)
		}
		return nil
	case "x:consolidate":
		target, err := sheet.ParseRef(strings.TrimSpace(d.target))
		if err != nil {
			return i18n.Error("sheet.m6.invalidRange")
		}
		op := sheet.ConsolidateData{Sheet: d.name, At: target, Function: d.function, TopLabels: d.topLabelsSignal().Peek(), LeftLabels: d.leftLabelsSignal().Peek()}
		if target.Sheet != "" {
			op.Sheet = target.Sheet
		}
		for _, ref := range d.items {
			rng, err := sheet.ParseRange(ref)
			if err != nil {
				return i18n.Error("sheet.m6.invalidRange")
			}
			op.Sources = append(op.Sources, sheet.DataSource{Sheet: d.name, Range: rng})
		}
		if err := x.mutate(op); err != nil {
			return err
		}
		x.recalc(nil)
		return nil
	case "x:dropdown-list":
		if len(d.items) == 0 {
			return i18n.Error("sheet.parity.needListItem")
		}
		return x.mutate(sheet.SetValidation{Sheet: d.name, Range: d.region,
			Rule: &sheet.ValidationRule{Type: "list", Choices: d.items, AllowBlank: true}})
	}
	return nil
}
