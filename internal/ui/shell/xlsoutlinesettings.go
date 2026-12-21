package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsOutlineSettings struct {
	name string
	form *ui.Signal[xlsOutlineSettingsFormValues]
}

type xlsOutlineSettingsFormValues struct {
	open    bool
	summary sheet.OutlineSummary
}

func (d *xlsOutlineSettings) openSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.form), func(v *xlsOutlineSettingsFormValues) *bool { return &v.open })
}

func (d *xlsOutlineSettings) summarySignal() *ui.Signal[sheet.OutlineSummary] {
	return ui.Field(formSignal(&d.form), func(v *xlsOutlineSettingsFormValues) *sheet.OutlineSummary { return &v.summary })
}

func (s *Shell) drawXLSOutlineSettings(c *ui.Context, x *xlsDocument) {
	d := &x.outlineSettings
	if !d.openSignal().Get(c) {
		return
	}
	xlsAdvancedModal(c, d.openSignal(), i18n.T("sheet.dropdown.outlineSettings"), 390, func() {
		ui.Column(c, func() {
			ui.Checkbox(c, i18n.T("sheet.parity.subtotalBelow"), ui.Field(d.summarySignal(), func(v *sheet.OutlineSummary) *bool { return &v.Below })).Changed()
			ui.Checkbox(c, i18n.T("sheet.dropdown.summaryRight"), ui.Field(d.summarySignal(), func(v *sheet.OutlineSummary) *bool { return &v.Right })).Changed()
		}, layout.Pad(16), layout.Gap(8))
	}, func() error {
		return x.mutate(sheet.SetOutlineSummary{Sheet: d.name, Summary: d.summarySignal().Peek()})
	})
}
