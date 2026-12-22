package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsValidationDialog struct {
	name      string
	region    sheet.Range
	rule      *ui.Signal[sheet.ValidationRule]
	list      *ui.Signal[string]
	openState *ui.Signal[bool]
}

func (d *xlsValidationDialog) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) openXLSValidation() error {
	ws, v := x.current()
	rule, found, err := x.book.ValidationAt(ws.Name(), v.Active())
	if err != nil {
		return err
	}
	if !found {
		rule = sheet.ValidationRule{Type: "none", Operator: "between", AllowBlank: true}
	}
	if rule.Operator == "" {
		rule.Operator = "between"
	}
	x.advanced.validation = xlsValidationDialog{name: ws.Name(), region: v.Primary(), rule: ui.NewSignal(rule), list: ui.NewSignal(strings.Join(rule.Choices, ", ")), openState: ui.NewSignal[bool](true)}
	return nil
}

func (s *Shell) drawXLSValidation(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.validation
	if !d.openSignal().Get(c) {
		return
	}
	r := d.rule
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.parity.validity"), 460, func() {
		ui.Column(c, func() {
			label(c, xlsAdvancedRange(d.region), 12, s.palette().Ink3)
			s.xlsSignalField(c, i18n.T("sheet.advancedvalidation.allow"), ui.Field(r, func(v *sheet.ValidationRule) *string { return &v.Type }), xlsOptions(
				[]string{i18n.T("sheet.advancedvalidation.anyValue"), i18n.T("sheet.advancedvalidation.wholeNumber"), i18n.T("sheet.advancedvalidation.decimal"), i18n.T("sheet.advancedvalidation.list"), i18n.T("ribbon.toolbar.date"), i18n.T("sheet.advancedvalidation.time"), i18n.T("sheet.advancedvalidation.textLength")},
				[]string{"none", "whole", "decimal", "list", "date", "time", "textLength"},
			))
			switch r.Peek().Type {
			case "none", "":
			case "list":
				s.xlsSignalField(c, i18n.T("sheet.advancedvalidation.listValues"), d.list, nil)
				s.xlsSignalField(c, i18n.T("sheet.advancedvalidation.sourceRange"), ui.Field(r, func(v *sheet.ValidationRule) *string { return &v.First }), nil)
			default:
				s.xlsSignalField(c, i18n.T("sheet.advancedvalidation.comparison"), ui.Field(r, func(v *sheet.ValidationRule) *string { return &v.Operator }), xlsOptions(
					[]string{i18n.T("sheet.advancedvalidation.between"), i18n.T("sheet.advancedvalidation.notBetween"), i18n.T("sheet.advancedvalidation.equalTo"), i18n.T("sheet.advancedvalidation.notEqualTo"), i18n.T("sheet.advancedvalidation.greaterThan"), i18n.T("sheet.advancedvalidation.greaterThanOrEqualTo"), i18n.T("sheet.advancedvalidation.lessThan"), i18n.T("sheet.advancedvalidation.lessThanOrEqualTo")},
					[]string{"between", "notBetween", "equal", "notEqual", "greaterThan", "greaterThanOrEqual", "lessThan", "lessThanOrEqual"},
				))
				first := i18n.T("sheet.advanced.values")
				if r.Peek().Operator == "between" || r.Peek().Operator == "notBetween" {
					first = i18n.T("word.commands.atLeast")
				}
				s.xlsSignalField(c, first, ui.Field(r, func(v *sheet.ValidationRule) *string { return &v.First }), nil)
				if first == i18n.T("word.commands.atLeast") {
					s.xlsSignalField(c, i18n.T("sheet.advancedvalidation.maximum"), ui.Field(r, func(v *sheet.ValidationRule) *string { return &v.Second }), nil)
				}
			}
			if r.Peek().Type != "none" {
				ui.Checkbox(c, i18n.T("sheet.advancedvalidation.ignoreBlank"), ui.Field(r, func(v *sheet.ValidationRule) *bool { return &v.AllowBlank })).Changed()
			}
		}, layout.Pad(16), layout.Gap(9))
	}, x.applyXLSValidation)
}

func (x *xlsDocument) applyXLSValidation() error {
	d := &x.advanced.validation
	op := sheet.SetValidation{Sheet: d.name, Range: d.region}
	r := d.rule.Peek()
	if r.Type != "none" && r.Type != "" {
		list := d.list.Peek()
		r.Choices = nil
		if r.Type == "list" && strings.TrimSpace(list) != "" {
			for _, item := range strings.Split(strings.ReplaceAll(list, "，", ","), ",") {
				r.Choices = append(r.Choices, strings.TrimSpace(item))
			}
		}
		op.Rule = &r
	}
	return x.mutate(op)
}

func (x *xlsDocument) xlsValidationChoicesMenu(items []widget.MenuItem) []widget.MenuItem {
	ws, v := x.current()
	name, at := ws.Name(), v.Active()
	choices, _ := x.book.ValidationChoices(name, at)
	if len(choices) == 0 {
		return items
	}
	entry := widget.MenuItem{Label: i18n.T("sheet.advancedvalidation.pickFromDropDownList"), Icon: "valid", Sub: func() []widget.MenuItem {
		var options []widget.MenuItem
		seen := make(map[string]bool)
		for _, choice := range choices {
			if seen[choice] {
				continue
			}
			seen[choice] = true
			label := choice
			if label == "" {
				label = i18n.T("sheet.advanced.blank")
			}
			options = append(options, widget.MenuItem{Label: label, Run: func() {
				xlsToast(x.setCellInput(name, at, choice))
			}})
		}
		return options
	}}
	return append([]widget.MenuItem{entry, {Separator: true}}, items...)
}
