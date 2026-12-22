package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordCodeMenu(c *ui.Context, gallery bool) []widget.MenuItem {
	v := s.activeDocument()
	var items []widget.MenuItem
	for _, choice := range []struct {
		key string
		qr  bool
	}{{"doc.dropdown.barcode", false}, {"doc.dropdown.qrCode", true}} {
		items = append(items, widget.MenuItem{Label: i18n.T(choice.key), Run: func() {
			v.insert.barcodeOpen, v.insert.barcodeQR, v.insert.barcodeText = true, choice.qr, ""
			widget.Changed(c)
		}})
	}
	if gallery {
		items = append(items, widget.MenuItem{Label: i18n.T("doc.dropdown.chemicalEquation"), Run: func() {
			s.wordInsertCommand("d:eq")
			v.insert.equationInput = "2H_2 + O_2 → 2H_2O"
			widget.Changed(c)
		}})
	}
	return items
}

func (s *Shell) drawWordBarcode(c *ui.Context, v *wordDocument) {
	state := &v.insert
	if !state.barcodeOpen {
		return
	}
	title := "doc.dropdown.barcode"
	if state.barcodeQR {
		title = "doc.dropdown.qrCode"
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T(title), Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextValue(c, i18n.T("doc.dropdown.barcodeContent"), func() string { return state.barcodeText }, func(next string) { state.barcodeText = next })
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			data, err := docx.BarcodePNG(state.barcodeText, state.barcodeQR)
			if err != nil {
				widget.Toast(i18n.T("doc.dropdown.invalidCode"))
				return false
			}
			return s.insertWordImageData(v, data, false)
		}}, &state.barcodeOpen)
}
