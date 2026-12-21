package shell

import (
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
	"onepage-office/internal/ui/widget"
)

type xlsFormulaTools struct {
	action     string
	name       string
	newNames   sheet.CreateNamesFromSelection
	evaluation sheet.FormulaEvaluation
	step       int
	errors     []sheet.Ref
	openState  *ui.Signal[bool]
}

func (d *xlsFormulaTools) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) recordXLSFunction(name string) {
	name = strings.ToUpper(name)
	index := slices.IndexFunc(xlsFunctionsList, func(fn formula.FuncInfo) bool { return fn.Name == name })
	if index < 0 {
		return
	}
	if i := slices.Index(x.recentFunctions, name); i >= 0 {
		x.recentFunctions = slices.Delete(x.recentFunctions, i, i+1)
	}
	x.recentFunctions = append([]string{name}, x.recentFunctions...)
	x.recentFunctions = x.recentFunctions[:min(8, len(x.recentFunctions))]
}

func (x *xlsDocument) xlsFunctionMenu(names []string) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(names)+1)
	for _, name := range names {
		items = append(items, widget.MenuItem{Label: name, Icon: "fx", Run: func() {
			x.recordXLSFunction(name)
			x.pendingFormula = "=" + name + "("
		}})
	}
	return append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.insertFunction"), Icon: "fx", Run: func() { x.openFunctions("") }})
}

func (x *xlsDocument) xlsPasteNameMenu() []widget.MenuItem {
	ws, _ := x.current()
	var items []widget.MenuItem
	for _, choice := range x.book.DefinedNames() {
		if choice.Scope != "Workbook" && !strings.EqualFold(choice.Scope, ws.Name()) {
			continue
		}
		name := choice.Name
		items = append(items, widget.MenuItem{Label: name, Icon: "toc", Run: func() {
			if x.edit == nil {
				x.pendingFormula = "=" + name
			} else {
				x.edit.activeEditor().Insert(name)
				x.edit.focus = true
			}
		}})
	}
	if len(items) == 0 {
		items = append(items, widget.MenuItem{Label: i18n.T("sheet.advancednames.thisWorkbookHasNoDefinedNames"), Disabled: true})
	}
	return items
}

func (x *xlsDocument) openFormulaTool(action string) error {
	if x.calculating {
		return i18n.Error("sheet.recalculatingTryAgainInAMoment")
	}
	ws, view := x.current()
	d := xlsFormulaTools{action: action, name: ws.Name(), openState: ui.NewSignal[bool](true)}
	switch action {
	case "x:create-names":
		d.newNames = sheet.CreateNamesFromSelection{Sheet: ws.Name(), Range: view.Primary(), Top: true}
	case "x:evaluate-formula":
		var err error
		d.evaluation, err = x.book.EvaluateFormula(ws.Name(), view.Active())
		if err != nil {
			return err
		}
	case "x:formula-errors":
		d.errors = ws.FormulaErrors()
	}
	x.advanced.formulaTools = d
	return nil
}

func (s *Shell) drawXLSFormulaTools(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.formulaTools
	if !d.openSignal().Get(c) {
		return
	}
	switch d.action {
	case "x:create-names":
		op := &d.newNames
		xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.parity.createNames"), 460, func() {
			ui.Column(c, func() {
				bindField(c, &op.Top, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("sheet.parity.topLabels"), signal)
				})
				bindField(c, &op.Left, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("sheet.parity.leftLabels"), signal)
				})
				bindField(c, &op.Bottom, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("sheet.parity.bottomLabels"), signal)
				})
				bindField(c, &op.Right, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("sheet.parity.rightLabels"), signal)
				})
			}, layout.Pad(16), layout.Gap(8))
		}, func() error { return x.mutate(*op) })
	case "x:evaluate-formula":
		s.drawXLSEvaluation(c, d)
	case "x:formula-errors":
		s.drawXLSFormulaErrors(c, x, d)
	}
}

func (s *Shell) drawXLSEvaluation(c *ui.Context, d *xlsFormulaTools) {
	widget.DialogSignal(c, &widget.DialogSpec{
		Title: i18n.T("sheet.parity.evaluateFormula"), Width: 520, Centered: true,
		NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Text(c, "="+d.evaluation.Cell.Formula).FontFamily("monospace")
				inputs := d.evaluation.Inputs
				if d.step > 0 && d.step <= len(inputs) {
					input := inputs[d.step-1]
					value := input.Address
					if input.Value != nil {
						value += " = " + xlsCellText(*input.Value)
					}
					ui.Text(c, value)
				}
				if d.step > len(inputs) {
					ui.Text(c, "= "+xlsCellText(d.evaluation.Cell.Value)).Strong()
				}
				if s.xlsDialogButton(c, i18n.T("sheet.parity.nextEvaluation"), false, d.step > len(inputs)) {
					d.step++
				}
			}, layout.Pad(16), layout.Gap(8))
		},
	}, d.openSignal())
}

func (s *Shell) drawXLSFormulaErrors(c *ui.Context, x *xlsDocument, d *xlsFormulaTools) {
	ws := x.book.Sheet(d.name)
	if ws == nil {
		d.openSignal().Set(false)
		return
	}
	widget.DialogSignal(c, &widget.DialogSpec{
		Title: i18n.T("sheet.parity.errorCheck"), Width: 500, Centered: true,
		NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			if len(d.errors) == 0 {
				ui.Text(c, i18n.T("sheet.parity.noFormulaErrors")).Layout(layout.Pad(16))
				return
			}
			ui.Scroll(c, func() {
				for _, at := range d.errors {
					ui.Key(c, sheet.FormatRef(at), func() {
						ui.Row(c, func() {
							address := sheet.FormatRef(at)
							if s.xlsDialogButton(c, address, false, false) {
								if err := x.switchSheet(d.name); err != nil {
									xlsToast(err)
								} else {
									_, view := x.current()
									xlsToast(view.GoTo(ws, address))
									d.openSignal().Set(false)
								}
							}
							cell := ws.Cell(at.Row, at.Col)
							label(c, "="+cell.Formula, 12, s.palette().Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
							label(c, xlsCellText(cell.Value), 12, s.palette().Err)
						}, layout.Gap(8), layout.Middle())
					})
				}
			}, layout.H(min(280, 27*float32(len(d.errors))+16)), layout.Pad(10), layout.Gap(4))
		},
	}, d.openSignal())
}
