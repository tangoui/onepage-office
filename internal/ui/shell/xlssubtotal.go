package shell

import (
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsSubtotalDialog struct {
	open, replace, breaks, below bool
	name, grouping, function     string
	region                       sheet.Range
	columns                      []bool
}

func (x *xlsDocument) openXLSSubtotal() {
	ws, _ := x.current()
	region := x.dataRegion()
	_, left, _, right := region.Limits()
	d := xlsSubtotalDialog{open: true, replace: true, below: true, name: ws.Name(), grouping: strconv.Itoa(left),
		function: "sum", region: region, columns: make([]bool, right-left+1)}
	d.columns[len(d.columns)-1] = true
	x.advanced.subtotal = d
}

func xlsAggregateOptions() []ui.Option {
	return xlsOptions([]string{
		i18n.T("ribbon.toolbar.sum"), i18n.T("sheet.advanced.count"), i18n.T("sheet.advanced.average"),
		i18n.T("sheet.advancedvalidation.maximum"), i18n.T("sheet.parity.minimum"),
	}, []string{"sum", "count", "average", "max", "min"})
}

func (s *Shell) drawXLSSubtotal(c *ui.Context, x *xlsDocument) {
	d := &x.advanced.subtotal
	if !d.open {
		return
	}
	ws := x.book.Sheet(d.name)
	if ws == nil {
		d.open = false
		return
	}
	top, left, _, right := d.region.Limits()
	options := make([]ui.Option, 0, right-left+1)
	for col := left; col <= right; col++ {
		title := xlsCellText(ws.Cell(top, col).Value)
		if title == "" {
			title = sheet.FormatRef(sheet.Ref{Row: top, Col: col})
		}
		options = append(options, ui.Option{Label: title, Value: strconv.Itoa(col)})
	}
	apply := func(op sheet.SetSubtotals) error {
		if err := x.mutate(op); err != nil {
			return err
		}
		x.recalc(nil)
		d.open = false
		return nil
	}
	xlsAdvancedModal(c, &d.open, i18n.T("ribbon.toolbar.subtotal"), 525, func() {
		ui.Column(c, func() {
			s.xlsAdvancedField(c, i18n.T("sheet.parity.groupBy"), &d.grouping, options)
			s.xlsAdvancedField(c, i18n.T("sheet.parity.function"), &d.function, xlsAggregateOptions())
			label(c, i18n.T("sheet.parity.subtotalColumns"), 12, s.palette().Ink2)
			ui.Scroll(c, func() {
				for i, option := range options {
					if option.Value != d.grouping {
						ui.Key(c, i, func() {
							bindField(c, &d.columns[i], func(signal *ui.Signal[bool]) *ui.CheckboxW {
								// TODO(signals-field)
								return ui.Checkbox(c, option.Label, signal)
							})
						})
					}
				}
			}, layout.H(min(160, 25*float32(len(options))+4)), layout.Gap(4))
			bindField(c, &d.replace, func(signal *ui.Signal[bool]) *ui.CheckboxW {
				// TODO(signals-field)
				return ui.Checkbox(c, i18n.T("sheet.parity.replaceSubtotal"), signal)
			})
			bindField(c, &d.breaks, func(signal *ui.Signal[bool]) *ui.CheckboxW {
				// TODO(signals-field)
				return ui.Checkbox(c, i18n.T("sheet.parity.subtotalPageBreaks"), signal)
			})
			bindField(c, &d.below, func(signal *ui.Signal[bool]) *ui.CheckboxW {
				// TODO(signals-field)
				return ui.Checkbox(c, i18n.T("sheet.parity.subtotalBelow"), signal)
			})
			if s.xlsDialogButton(c, i18n.T("sheet.parity.removeSubtotals"), false, false) {
				xlsToast(apply(sheet.SetSubtotals{Sheet: d.name, Remove: true}))
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		group, _ := strconv.Atoi(d.grouping)
		op := sheet.SetSubtotals{Sheet: d.name, Range: d.region, GroupBy: group, Function: d.function,
			Below: d.below, PageBreaks: d.breaks, Replace: d.replace, Label: i18n.T("sheet.parity.subtotalLabel")}
		for i, selected := range d.columns {
			if selected && left+i != group {
				op.Columns = append(op.Columns, left+i)
			}
		}
		return apply(op)
	})
}
