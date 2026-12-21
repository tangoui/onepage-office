package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawPDFRibbonSplit(c *ui.Context, it ribbon.Item) {
	p := s.palette()
	enabled, checked, stage := s.reg.State(it.Action)
	width, padding := s.ribbonBigWidth(c, it)
	ui.Column(c, func() {
		main := ui.Row(c, func() {
			s.symbol(c, it.Icon, 26, s.ribbonIconColor(it.IconColor, p.Ink2))
		}, layout.Size(width, 42), layout.Center(), layout.Middle()).Radius(5)
		if checked {
			main.Bg(p.KindSoft(s.ws.Active().Kind))
		}
		hit := buttonHit(c, main, it.Label, !enabled, p.Hover)
		s.controlTip(c, main, hit, it.Label, "", stage)
		if s.ribbonKeyControl(c, main, hit, enabled, false) && enabled {
			s.run(c, it.Action)
		}
		arrow := ui.Row(c, func() {
			label(c, fitLabel(c, it.Label, width-padding, 12), 12, p.Ink)
			chevron(c, p.Ink3)
		}, layout.Size(width, 30), layout.Center(), layout.Middle(), layout.Gap(2)).Radius(5)
		optionLabel := i18n.T("ribbon.label.options", "label", it.Label)
		if s.ribbonKeyControl(c, arrow, buttonHit(c, arrow, optionLabel, !enabled, p.Hover), enabled, false) && enabled {
			s.openRibbonDropdown(c, arrow.Rect(), it.Label, stage)
		}
	}, layout.Size(width, 72), layout.Shrink(0))
}

func (s *Shell) openPDFContentDropdown(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || !s.pdfEditable() {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("pdf.m6.sign"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.addDigitalSignature", "sign", "pd:sign-cert")}
	case i18n.T("pdf.parity.seal"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.seal", "stamp", "pd:sign-seal")}
	case i18n.T("ribbon.toolbar.signature"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.newSignature", "sign", "sign")}
	case i18n.T("pdf.parity.correction"):
		items = s.pdfCorrectionMenu(c, v)
	case i18n.T("pdf.dropdown.path"):
		items = s.pdfPathMenu(v)
	case i18n.T("ribbon.toolbar.addPicture"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.localImage", "image", "tool:img")}
	case i18n.T("pdf.parity.insertTable"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.parity.insertTable", "table", "pd:parity:insertTable")}
	case i18n.T("ribbon.toolbar.addLink"):
		items = []widget.MenuItem{
			{Label: i18n.T("pdf.dropdown.addOrEditLink"), Icon: "link", Run: func() {
				s.loadPDFAnnots(v)
				for _, a := range v.annotations {
					if a.ID == v.SelectedAnnot && a.Type == "link" {
						s.editPDFAnnot(v, a, "link")
						return
					}
				}
				v.advanced.editing = false
				s.setPDFTool(v, "link")
			}},
			{Label: i18n.T("pdf.dropdown.deleteLinks"), Icon: "trash", Run: func() {
				v.deleteLinksOpen = true
			}},
		}
	case i18n.T("pdf.parity.formFill"):
		items = []widget.MenuItem{
			{Label: i18n.T("pdf.dropdown.autoExpandForm"), Checked: v.formView.autoExpand, Run: func() {
				v.formView.autoExpand = !v.formView.autoExpand
			}},
		}
	case i18n.T("pdf.parity.addField"):
		items = s.pdfFormFieldMenu(v)
	case i18n.T("ribbon.toolbar.fontColor"):
		items = s.pdfFormColorMenu(v, "color")
	case i18n.T("pdf.parity.fieldBackground"):
		items = s.pdfFormColorMenu(v, "background")
	case i18n.T("ribbon.toolbar.border"):
		items = s.pdfFormColorMenu(v, "border")
	case i18n.T("pdf.dropdown.exitFormEditing"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.exitFormEditing", "close", "pd:form-exit")}
	case i18n.T("pdf.parity.importOutline"):
		items = s.pdfCatalogMenu(v)
	case i18n.T("pdf.parity.importPages"):
		items = s.pdfPageImportMenu(v)
	case i18n.T("ribbon.toolbar.deletePages"):
		items = []widget.MenuItem{
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.deletePages", "delpage", "pd:pg:del"),
			{Label: i18n.T("pdf.dropdown.deleteBlank"), Icon: "trash", Run: func() { s.confirmPDFDeleteBlank(v) }},
		}
	case i18n.T("pdf.dropdown.smartLayout"):
		items = s.pdfSmartLayoutMenu(c)
	case i18n.T("pdf.dropdown.receiptAssistant"):
		items = []widget.MenuItem{s.pdfRibbonMenuAction(c, "pdf.dropdown.receiptPrint", "print", "pd:parity:batchPrint")}
	case i18n.T("pdf.dropdown.processing"):
		items = []widget.MenuItem{
			s.pdfRibbonMenuAction(c, "pdf.dropdown.merge", "merge", "tools:merge"),
			s.pdfRibbonMenuAction(c, "pdf.dropdown.split", "split", "tools:split"),
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) drawPDFDeleteLinks(c *ui.Context, v *pdfDocument) {
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.dropdown.deleteLinks"), Width: 420, Centered: true, OK: i18n.T("ribbon.toolbar.delete"),
		Body: func(c *ui.Context, _ int) {
			ui.Paragraph(c, i18n.T("pdf.dropdown.deleteLinksConfirm")).Layout(layout.Pad(16))
		},
		OnOK: func() bool {
			return s.runPDFRewrite(v, i18n.T("pdf.dropdown.deleteLinks"), false, engine.DeletePDFLinks)
		},
	}, &v.deleteLinksOpen)
}

func (s *Shell) registerPDFContentDropdowns(add func(command.Command)) {
	add(command.Command{ID: "pd:processing", Label: i18n.T("pdf.dropdown.processing"), Enabled: s.pdfEditable, Run: func(string) {
		_ = s.reg.Run("tools:merge")
	}})
}
