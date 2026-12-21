package shell

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsAdvanced struct {
	calcDiagnostic  xlsCalcDiagnostic
	watermark       xlsWatermarkDialog
	customPrint     xlsCustomPrintDialog
	fillMenu        xlsFillMenuDialog
	filterTools     xlsAdvancedFilter
	duplicateCounts xlsDuplicateCounts
	pivot           xlsPivotDialog
	validation      xlsValidationDialog
	names           xlsNameEditor
	organize        xlsOrganize
	whatIf          xlsWhatIf
	external        xlsExternalData
	dataTools       xlsDataTools
	record          xlsRecordDialog
	subtotal        xlsSubtotalDialog
	formulaTools    xlsFormulaTools
}

func (x *xlsDocument) runXLSAdvanced(action string) (bool, error) {
	switch action {
	case "x:pivot":
		return true, x.openXLSPivot()
	case "x:validation":
		return true, x.openXLSValidation()
	case "x:data-record":
		return true, x.openXLSRecord()
	case "x:subtotal":
		x.openXLSSubtotal()
		return true, nil
	case "x:create-names", "x:evaluate-formula", "x:formula-errors":
		return true, x.openFormulaTool(action)
	case "x:data-compare", "x:consolidate", "x:dropdown-list":
		x.openXLSDataTool(action)
		return true, nil
	}
	if handled, err := x.runXLSOrganize(action); handled {
		return true, err
	}
	if handled, err := x.runXLSWhatIf(action); handled {
		return true, err
	}
	return x.runXLSExternalData(action)
}

func (s *Shell) drawXLSAdvanced(c *ui.Context, x *xlsDocument) {
	s.drawXLSPivot(c, x)
	s.drawXLSValidation(c, x)
	s.drawXLSAdvancedNames(c, x)
	s.drawXLSOrganize(c, x)
	s.drawXLSWhatIf(c, x)
	s.drawXLSExternalData(c, x)
	s.drawXLSDataTools(c, x)
	s.drawXLSRecord(c, x)
	s.drawXLSSubtotal(c, x)
	s.drawXLSFormulaTools(c, x)
	s.drawXLSDuplicateCounts(c, x)
	s.drawXLSAdvancedFilter(c, x)
	s.drawXLSFillMenuDialog(c, x)
	s.drawXLSCustomPrint(c, x)
	s.drawXLSWatermark(c, x)
	s.drawXLSCalcDiagnosis(c, x)
}

type xlsPivotDialog struct {
	sourceSheet, source, destination, target    string
	row, column, value, filter, choice, summary string
	openState                                   *ui.Signal[bool]
}

func (d *xlsPivotDialog) openSignal() *ui.Signal[bool] {
	return formSignal(&d.openState)
}

func (x *xlsDocument) openXLSPivot() error {
	ws, _ := x.current()
	source := x.dataRegion()
	d := xlsPivotDialog{sourceSheet: ws.Name(), source: xlsAdvancedRange(source), destination: i18n.T("sheet.advanced.newWorksheet"), target: "A1", summary: string(sheet.PivotSum), openState: ui.NewSignal[bool](true)}
	if headers, err := x.book.PivotHeaders(ws.Name(), source); err == nil {
		d.row, d.value = headers[0], headers[len(headers)-1]
	}
	x.advanced.pivot = d
	return nil
}

func xlsAdvancedRange(region sheet.Range) string {
	return sheet.FormatRef(region.Start) + ":" + sheet.FormatRef(region.End)
}

func (s *Shell) drawXLSPivot(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.pivot
	if !d.openSignal().Get(c) {
		return
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.advanced.createPivottable"), 510, func() {
		ui.Column(c, func() {
			s.xlsAdvancedField(c, i18n.T("sheet.advanced.dataRange"), &d.source, nil)
			region, err := sheet.ParseRange(d.source)
			headers, headerErr := x.book.PivotHeaders(d.sourceSheet, region)
			if err == nil && headerErr == nil {
				if !slices.Contains(headers, d.value) {
					d.value = headers[len(headers)-1]
				}
				optional := append([]ui.Option{{Label: i18n.T("sheet.advanced.none")}}, ui.Opts(headers...)...)
				s.xlsAdvancedField(c, i18n.T("slides.menus.rows"), &d.row, optional)
				s.xlsAdvancedField(c, i18n.T("slides.menus.columns"), &d.column, optional)
				s.xlsAdvancedField(c, i18n.T("sheet.advanced.values"), &d.value, ui.Opts(headers...))
				s.xlsAdvancedField(c, i18n.T("sheet.advanced.summarizeBy"), &d.summary, xlsOptions(
					[]string{i18n.T("ribbon.toolbar.sum"), i18n.T("sheet.advanced.count"), i18n.T("sheet.advanced.average")},
					[]string{string(sheet.PivotSum), string(sheet.PivotCount), string(sheet.PivotAverage)},
				))
				if s.xlsAdvancedField(c, i18n.T("ribbon.toolbar.filter"), &d.filter, optional) {
					d.choice = ""
				}
				if d.filter != "" {
					choices := x.xlsPivotChoices(d.sourceSheet, region, headers, d.filter)
					options := []ui.Option{{Label: i18n.T("sheet.advanced.all")}}
					for i, choice := range choices {
						options = append(options, ui.Option{Label: xlsPivotChoiceLabel(choice), Value: strconv.Itoa(i)})
					}
					s.xlsAdvancedField(c, i18n.T("sheet.advanced.filterItems"), &d.choice, options)
				}
			} else {
				label(c, i18n.T("sheet.advanced.enterADataRangeWithValidColumnHeaders"), 12, s.palette().Ink3)
			}
			s.xlsAdvancedField(c, i18n.T("sheet.advanced.placement"), &d.destination, ui.Opts(i18n.T("sheet.advanced.newWorksheet"), i18n.T("sheet.advanced.existingWorksheet")))
			if d.destination == i18n.T("sheet.advanced.existingWorksheet") {
				s.xlsAdvancedField(c, i18n.T("sheet.advanced.startingCell"), &d.target, nil)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, x.applyXLSPivot)
}

func (x *xlsDocument) xlsPivotChoices(name string, region sheet.Range, headers []string, field string) []sheet.Value {
	ws := x.book.Sheet(name)
	if ws == nil {
		return nil
	}
	top, left, bottom, _ := region.Limits()
	for i, title := range headers {
		if title != field {
			continue
		}
		seen := make(map[sheet.Value]bool)
		var choices []sheet.Value
		for r := top + 1; r <= bottom && len(choices) < 1000; r++ {
			v := ws.Cell(r, left+i).Value
			key := v
			key.Str = strings.ToLower(key.Str)
			if !seen[key] {
				seen[key] = true
				choices = append(choices, v)
			}
		}
		return choices
	}
	return nil
}

func xlsPivotChoiceLabel(value sheet.Value) string {
	switch value.Kind {
	case sheet.Empty:
		return i18n.T("sheet.advanced.blank")
	default:
		return xlsDisplay(value, "")
	}
}

func (x *xlsDocument) applyXLSPivot() error {
	d := &x.advanced.pivot
	region, err := sheet.ParseRange(d.source)
	if err != nil {
		return i18n.Error("sheet.advanced.invalidDataRange")
	}
	headers, err := x.book.PivotHeaders(d.sourceSheet, region)
	if err != nil {
		return err
	}
	op := sheet.InsertPivotTable{
		SourceSheet: d.sourceSheet, Source: region, Row: d.row, Column: d.column, Value: d.value,
		Filter: d.filter, Aggregate: sheet.PivotAggregate(d.summary), TargetSheet: d.sourceSheet,
	}
	if d.filter != "" && d.choice != "" {
		choices := x.xlsPivotChoices(d.sourceSheet, region, headers, d.filter)
		i, err := strconv.Atoi(d.choice)
		if err != nil || i < 0 || i >= len(choices) {
			return i18n.Error("sheet.advanced.selectAValidFilterItem")
		}
		op.FilterValue = &choices[i]
	}
	var ops []sheet.Op
	if d.destination == i18n.T("sheet.advanced.newWorksheet") {
		op.TargetSheet = i18n.T("ribbon.toolbar.pivottable")
		for i := 2; x.book.Sheet(op.TargetSheet) != nil; i++ {
			op.TargetSheet = i18n.T("sheet.advanced.pivottable") + strconv.Itoa(i)
		}
		ops = append(ops, sheet.AddSheet{Name: op.TargetSheet})
	} else {
		op.At, err = sheet.ParseRef(d.target)
		if err != nil {
			return i18n.Error("sheet.advanced.enterAValidDestinationCell")
		}
		if op.At.Sheet != "" {
			op.TargetSheet = op.At.Sheet
		}
	}
	for i := 1; ; i++ {
		op.Name = i18n.T("ribbon.toolbar.pivottable") + strconv.Itoa(i)
		if !x.book.HasPivotName(op.Name) {
			break
		}
	}
	if err := x.mutate(append(ops, op)...); err != nil {
		return err
	}
	if err := x.switchSheet(op.TargetSheet); err != nil {
		return err
	}
	ws, view := x.current()
	return view.GoTo(ws, sheet.FormatRef(sheet.Ref{Row: op.At.Row, Col: op.At.Col}))
}

// A select popup can extend beyond its dialog. MaskClosable(false) keeps
// the dialog open while the popup handles the pointer press.
func xlsAdvancedModal(c *ui.Context, open *ui.Signal[bool], title string, width float32, body func(), apply func() error) {
	modalControl := widget.Modal(c, open, title)
	modal := modalControl.Width(min(width, .92*c.Size().W)).Centered().
		MaskClosable(false).OkText(i18n.T("sheet.advanced.ok")).CancelText(i18n.T("pdf.print.cancel")).Body(body)
	if modal.Ok() {
		err := apply()
		xlsToast(err)
		if err == nil {
			open.Set(false)
			widget.Changed(c)
		}
	}
}

func (s *Shell) xlsAdvancedField(c *ui.Context, title string, value *string, options []ui.Option) bool {
	if len(options) == 0 {
		s.xlsField(c, title, value, nil)
		return false
	}
	changed := false
	ui.Row(c, func() {
		label(c, title, 12.8, s.palette().Ink2).Layout(layout.W(85), layout.Shrink(0))
		changed = bindField(c, value, func(signal *ui.Signal[string]) *ui.SelectW {
			// TODO(signals-field)
			return ui.Select(c, signal, options).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0))
		}).Changed()
	}, layout.Gap(8), layout.Middle())
	return changed
}
