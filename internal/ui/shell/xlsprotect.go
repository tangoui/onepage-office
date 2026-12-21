package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsProtection struct {
	open, protect bool
	name          string
	passwordState *ui.Signal[string]
}

func (d *xlsProtection) passwordSignal() *ui.Signal[string] {
	return formSignal(&d.passwordState)
}

func (x *xlsDocument) openProtection(name string) {
	ws := x.book.Sheet(name)
	if ws != nil {
		x.protection = xlsProtection{open: true, protect: !ws.Protected(), name: name}
	}
}

func (s *Shell) drawXLSProtection(c *ui.Context, x *xlsDocument) {
	d := &x.protection
	if !d.open {
		return
	}
	title := i18n.T("ribbon.toolbar.protectSheet")
	if !d.protect {
		title = i18n.T("sheet.protect.unprotectSheet")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 400, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, i18n.T("sheet.protect.password"), 13, s.palette().Ink2)
				ui.Input(c, d.passwordSignal()).A11yLabel(i18n.T("sheet.protect.password")).Password().Changed()
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool {
			err := x.mutate(sheet.ProtectSheet{Name: d.name, Password: d.passwordSignal().Peek(), Enable: d.protect})
			d.passwordSignal().Set("")
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}
