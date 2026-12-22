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
	first, last  *ui.Signal[string]
}

func (s *Shell) openXLSPrintSettings(x *xlsDocument, title string) {
	ws, _ := x.current()
	settings := ws.PrintSettings()
	d := xlsPrintSettingsDialog{open: true, doc: x, sheet: ws.Name(), title: title, locked: x.book.StructureLocked()}
	switch title {
	case i18n.T("ribbon.toolbar.printTitles"):
		d.first = ui.NewSignal(settings.TitleRows.Format(true))
		d.last = ui.NewSignal(settings.TitleColumns.Format(false))
	case i18n.T("ribbon.toolbar.headerFooter"):
		d.first, d.last = ui.NewSignal(settings.Header), ui.NewSignal(settings.Footer)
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
					wordTextSignal(c, i18n.T("sheet.print.repeatRows"), formSignal(&d.first))
					wordTextSignal(c, i18n.T("sheet.print.repeatColumns"), formSignal(&d.last))
				case captions:
					wordTextSignal(c, i18n.T("sheet.print.header"), formSignal(&d.first))
					wordTextSignal(c, i18n.T("sheet.print.footer"), formSignal(&d.last))
				default:
					name := i18n.T("shell.protection.passwordToOpen")
					ui.Input(c, formSignal(&d.first)).Password().A11yLabel(name).Placeholder(name).Layout(layout.Self(layout.AlignStretch)).Changed()
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			var op sheet.Op
			switch {
			case titles:
				rows, err := sheet.ParsePrintTracks(formSignal(&d.first).Peek(), true)
				if err != nil {
					xlsToast(err)
					return false
				}
				cols, err := sheet.ParsePrintTracks(formSignal(&d.last).Peek(), false)
				if err != nil {
					xlsToast(err)
					return false
				}
				op = sheet.SetPrintTitles{Sheet: d.sheet, Rows: rows, Columns: cols}
			case captions:
				op = sheet.SetPrintHeaderFooter{Sheet: d.sheet, Header: xlsPrintCaption(formSignal(&d.first).Peek()), Footer: xlsPrintCaption(formSignal(&d.last).Peek())}
			default:
				op = sheet.ProtectWorkbook{Password: formSignal(&d.first).Peek(), Enable: !d.locked}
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
