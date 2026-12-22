package shell

import (
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsSubtotalDialog struct {
	name, grouping, function string
	region                   sheet.Range
	columns                  []*ui.Signal[bool]
	form                     *ui.Signal[xlsSubtotalDialogFormValues]
}

type xlsSubtotalDialogFormValues struct {
	open    bool
	replace bool
	breaks  bool
	below   bool
}

func (d *xlsSubtotalDialog) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsSubtotalDialogFormValues) *bool { return &v.open })
}

func (d *xlsSubtotalDialog) replaceSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsSubtotalDialogFormValues) *bool { return &v.replace })
}

func (d *xlsSubtotalDialog) breaksSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsSubtotalDialogFormValues) *bool { return &v.breaks })
}

func (d *xlsSubtotalDialog) belowSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsSubtotalDialogFormValues) *bool { return &v.below })
}

func (x *xlsDocument) openXLSSubtotal() {
	ws, _ := x.current()
	region := x.dataRegion()
	_, left, _, right := region.Limits()
	d := xlsSubtotalDialog{name: ws.Name(), grouping: strconv.Itoa(left), function: "sum", region: region, columns: make([]*ui.Signal[bool], right-left+1), form: ui.NewSignal(xlsSubtotalDialogFormValues{open: true, replace: true, below: true})}
	for i := range d.columns {
		d.columns[i] = ui.NewSignal(i == len(d.columns)-1)
	}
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
	if !d.openSignal().Get(c) {
		return
	}
	ws := x.book.Sheet(d.name)
	if ws == nil {
		d.openSignal().Set(false)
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
		d.openSignal().Set(false)
		return nil
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("ribbon.toolbar.subtotal"), 525, func() {
		ui.Column(c, func() {
			s.xlsFieldValue(c, i18n.T("sheet.parity.groupBy"), func() string { return d.grouping }, func(next string) { d.grouping = next }, options)
			s.xlsFieldValue(c, i18n.T("sheet.parity.function"), func() string { return d.function }, func(next string) { d.function = next }, xlsAggregateOptions())
			label(c, i18n.T("sheet.parity.subtotalColumns"), 12, s.palette().Ink2)
			ui.Scroll(c, func() {
				for i, option := range options {
					if option.Value != d.grouping {
						ui.Key(c, i, func() {
							ui.Checkbox(c, option.Label, d.columns[i]).Changed()
						})
					}
				}
			}, layout.H(min(160, 25*float32(len(options))+4)), layout.Gap(4))
			ui.Checkbox(c, i18n.T("sheet.parity.replaceSubtotal"), d.replaceSignal()).Changed()
			ui.Checkbox(c, i18n.T("sheet.parity.subtotalPageBreaks"), d.breaksSignal()).Changed()
			ui.Checkbox(c, i18n.T("sheet.parity.subtotalBelow"), d.belowSignal()).Changed()
			if s.xlsDialogButton(c, i18n.T("sheet.parity.removeSubtotals"), false, false) {
				xlsToast(apply(sheet.SetSubtotals{Sheet: d.name, Remove: true}))
			}
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		group, _ := strconv.Atoi(d.grouping)
		op := sheet.SetSubtotals{Sheet: d.name, Range: d.region, GroupBy: group, Function: d.function,
			Below: d.belowSignal().Peek(), PageBreaks: d.breaksSignal().Peek(), Replace: d.replaceSignal().Peek(), Label: i18n.T("sheet.parity.subtotalLabel")}
		for i, selected := range d.columns {
			if selected.Peek() && left+i != group {
				op.Columns = append(op.Columns, left+i)
			}
		}
		return apply(op)
	})
}
