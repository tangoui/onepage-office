package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsOutlineSettings struct {
	open    bool
	name    string
	summary sheet.OutlineSummary
}

func (s *Shell) drawXLSOutlineSettings(c *ui.Context, x *xlsDocument) {
	d := &x.outlineSettings
	if !d.open {
		return
	}
	xlsAdvancedModal(c, &d.open, i18n.T("sheet.dropdown.outlineSettings"), 390, func() {
		ui.Column(c, func() {
			bindField(c, &d.summary.Below, func(signal *ui.Signal[bool]) *ui.CheckboxW {
				// TODO(signals-field)
				return ui.Checkbox(c, i18n.T("sheet.parity.subtotalBelow"), signal)
			})
			bindField(c, &d.summary.Right, func(signal *ui.Signal[bool]) *ui.CheckboxW {
				// TODO(signals-field)
				return ui.Checkbox(c, i18n.T("sheet.dropdown.summaryRight"), signal)
			})
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		return x.mutate(sheet.SetOutlineSummary{Sheet: d.name, Summary: d.summary})
	})
}
