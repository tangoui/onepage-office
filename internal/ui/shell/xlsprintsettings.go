package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

type xlsPrintSettingsDialog struct {
	open, locked bool
	doc          *xlsDocument
	sheet, title string
	first, last  string
}

func (s *Shell) openXLSPrintSettings(x *xlsDocument, title string) {
	ws, _ := x.current()
	settings := ws.PrintSettings()
	d := xlsPrintSettingsDialog{open: true, doc: x, sheet: ws.Name(), title: title, locked: x.book.StructureLocked()}
	switch title {
	case i18n.T("ribbon.toolbar.printTitles"):
		d.first = settings.TitleRows.Format(true)
		d.last = settings.TitleColumns.Format(false)
	case i18n.T("ribbon.toolbar.headerFooter"):
		d.first, d.last = settings.Header, settings.Footer
	}
	s.xlsSettings = d
}

func (s *Shell) drawXLSPrintSettings(c *ui.Context) {
	d := &s.xlsSettings
	if !d.open {
		return
	}
	titles := d.title == i18n.T("ribbon.toolbar.printTitles")
	captions := d.title == i18n.T("ribbon.toolbar.headerFooter")
	action := i18n.T("pdf.redact.apply")
	if d.locked && !titles && !captions {
		action = i18n.T("sheet.workbook.unlock")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: d.title, Width: 440, Centered: true, OK: action,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch {
				case titles:
					wordTextField(c, i18n.T("sheet.print.repeatRows"), &d.first)
					wordTextField(c, i18n.T("sheet.print.repeatColumns"), &d.last)
				case captions:
					wordTextField(c, i18n.T("sheet.print.header"), &d.first)
					wordTextField(c, i18n.T("sheet.print.footer"), &d.last)
				default:
					name := i18n.T("shell.protection.passwordToOpen")
					bindField(c, &d.first, func(signal *ui.Signal[string]) *ui.InputW {
						// TODO(signals-field)
						return ui.Input(c, signal).Password().A11yLabel(name).Placeholder(name).Layout(layout.Self(layout.AlignStretch))
					})
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			var op sheet.Op
			switch {
			case titles:
				rows, err := sheet.ParsePrintTracks(d.first, true)
				if err != nil {
					xlsToast(err)
					return false
				}
				cols, err := sheet.ParsePrintTracks(d.last, false)
				if err != nil {
					xlsToast(err)
					return false
				}
				op = sheet.SetPrintTitles{Sheet: d.sheet, Rows: rows, Columns: cols}
			case captions:
				op = sheet.SetPrintHeaderFooter{Sheet: d.sheet, Header: xlsPrintCaption(d.first), Footer: xlsPrintCaption(d.last)}
			default:
				op = sheet.ProtectWorkbook{Password: d.first, Enable: !d.locked}
			}
			if err := d.doc.mutate(op); err != nil {
				xlsToast(err)
				return false
			}
			if d.doc.printView.open {
				d.doc.refreshPrint()
			}
			return true
		},
	}, &d.open)
	if !d.open {
		*d = xlsPrintSettingsDialog{}
	}
}

func xlsPrintCaption(value string) string {
	if value == "" || strings.HasPrefix(value, "&L") || strings.HasPrefix(value, "&C") || strings.HasPrefix(value, "&R") {
		return value
	}
	return "&C" + strings.ReplaceAll(value, "&", "&&")
}
