package shell

import (
	"context"
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfRedactView struct {
	findOpen, applyOpen bool
	focus               bool
	count               int
	queryState          *ui.Signal[engine.RedactQuery]
}

func (d *pdfRedactView) querySignal() *ui.Signal[engine.RedactQuery] {
	return formSignal(&d.queryState)
}

func (s *Shell) registerPDFRedaction(add func(command.Command)) {
	enabled := s.pdfEditable
	add(command.Command{ID: "pd:redact", Label: i18n.T("ribbon.toolbar.redact"), Enabled: enabled, Run: func(string) {
		s.setPDFTool(s.activePDF(), "redact")
	}})
	add(command.Command{ID: "pd:rdfind", Label: i18n.T("pdf.redact.findAndMarkForRedaction"), Enabled: enabled, Run: func(string) {
		s.openPDFFindRedaction(s.activePDF())
	}})
	add(command.Command{ID: "pd:rdapply", Label: i18n.T("pdf.redact.applyAllRedactions"), Enabled: enabled, Run: func(string) {
		s.confirmPDFRedactions(s.activePDF())
	}})
}

func (s *Shell) openPDFRedactionMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || title != i18n.T("ribbon.toolbar.redact") {
		return false
	}
	widget.OpenMenu(c, title, []widget.MenuItem{
		{Label: i18n.T("pdf.dropdown.redactPage"), Icon: "crop", Run: func() {
			page := v.Current
			w, h := v.Sizes[page][0], v.Sizes[page][1]
			a := engine.Annot{Type: "redact", Rect: engine.Rect{Max: engine.Point{X: w, Y: h}}, Color: defaultPDFInk}
			s.addPDFAnnot(v, pdfAnnotation{page, a})
			s.confirmPDFRedactions(v)
		}},
		{Label: i18n.T("pdf.dropdown.redactProperties"), Icon: "trash", Run: func() {
			v.advanced.privacySignal().Set(engine.PrivacyOptions{Metadata: true})
			v.advanced.privacyOpen = true
		}},
		{Separator: true},
		{Label: i18n.T("pdf.redact.markArea"), Icon: "crop", Run: func() { s.setPDFTool(v, "redact") }},
		{Label: i18n.T("pdf.redact.findAndRedact"), Icon: "find", Run: func() { s.openPDFFindRedaction(v) }},
		{Separator: true},
		{Label: i18n.T("pdf.redact.applyAllRedactions"), Icon: "check", Disabled: len(s.pdfRedactionRegions(v)) == 0, Run: func() { s.confirmPDFRedactions(v) }},
	}, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) openPDFFindRedaction(v *pdfDocument) {
	v.redact.querySignal().Set(engine.RedactQuery{Phone: true})
	v.redact.findOpen, v.redact.focus = true, true
}

func (s *Shell) pdfRedactionRegions(v *pdfDocument) map[int][]engine.Rect {
	s.loadPDFAnnots(v)
	regions := make(map[int][]engine.Rect)
	for _, a := range v.annotations {
		if a.Type == "redact" {
			rects := a.QuadRects
			if len(rects) == 0 {
				rects = []engine.Rect{a.Rect}
			}
			regions[a.page] = append(regions[a.page], rects...)
		}
	}
	return regions
}

func (s *Shell) confirmPDFRedactions(v *pdfDocument) {
	v.redact.count = 0
	s.loadPDFAnnots(v)
	for _, a := range v.annotations {
		if a.Type == "redact" {
			v.redact.count++
		}
	}
	if v.redact.count == 0 {
		widget.Toast(i18n.T("pdf.redact.noMarkedAreasToRedact"))
		return
	}
	v.redact.applyOpen = true
}

func (s *Shell) drawPDFRedactionDialogs(c *ui.Context, v *pdfDocument) {
	if !v.redact.findOpen && !v.redact.applyOpen {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		s.drawPDFRedactionDialogContents(c, v)
	})
}

func (s *Shell) drawPDFRedactionDialogContents(c *ui.Context, v *pdfDocument) {
	d, p := &v.redact, s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.redact.findAndMarkForRedaction"), Width: 420, Centered: true, OK: i18n.T("pdf.redact.markAll"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, i18n.T("ribbon.toolbar.find"), 13, p.Ink2).Layout(layout.W(94))
					field := ui.Input(c, ui.Field(d.querySignal(), func(v *engine.RedactQuery) *string { return &v.Keyword })).A11yLabel(i18n.T("ribbon.toolbar.find")).Placeholder(i18n.T("pdf.redact.forExampleAPhoneNumberNationalIdNumber")).Layout(layout.Grow(1), layout.H(30))
					field.Changed()
					if box, ok := c.RectOf(field.ID()); d.focus && ok && box.W > 0 {
						field.Focus()
						d.focus = false
					}
				}, layout.Middle())
				ui.Column(c, func() {
					ui.Checkbox(c, i18n.T("pdf.redact.alsoMatchMobilePhoneNumbers11Digits"), ui.Field(d.querySignal(), func(v *engine.RedactQuery) *bool { return &v.Phone })).Changed()
					ui.Checkbox(c, i18n.T("pdf.redact.alsoMatchAmountsNumbersFollowedByFor10"), ui.Field(d.querySignal(), func(v *engine.RedactQuery) *bool { return &v.Amount })).Changed()
				})
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			return s.markPDFRedactionMatches(v, d.querySignal().Peek())
		}}, &d.findOpen)
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.redact.applyRedactions"), Width: 400, Centered: true, OK: i18n.T("pdf.redact.apply"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Text(c, fmt.Sprintf(i18n.T("pdf.redact.thisWillPermanentlyRemoveTheTextAndImages"), d.count)).Size(13.5).Color(p.Ink2).LineHeight(22)
			}, layout.Pad(16))
		}, OnOK: func() bool {
			if err := v.Session.ApplyRedactions(context.Background(), s.pdfRedactionRegions(v)); err != nil {
				widget.Toast(i18n.T("pdf.redact.couldnTApplyRedactions") + err.Error())
				return false
			}
			s.applyPDFPageOp(v, nil)
			s.loadPDFAnnots(v)
			widget.Toast(fmt.Sprintf(i18n.T("pdf.redact.appliedRedactions"), d.count))
			return true
		}}, &d.applyOpen)
}

func (s *Shell) markPDFRedactionMatches(v *pdfDocument, query engine.RedactQuery) bool {
	ctx := context.Background()
	var matches []engine.Hit
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		matches, err = engine.FindRedactions(ctx, doc.PageCount(), doc.Text, query)
		return err
	}); err != nil {
		widget.Toast(i18n.T("pdf.redact.couldnTSearchForRedactions") + err.Error())
		return false
	}
	if len(matches) == 0 {
		widget.Toast(i18n.T("pdf.redact.noMatchingContentFound"))
		return true
	}
	for _, hit := range matches {
		for _, r := range hit.Rects {
			a := engine.Annot{Type: "redact", Rect: r, Author: i18n.T("docview.me"), Color: defaultPDFInk, Width: 2, Opacity: 1}
			if _, err := v.Session.AddAnnot(ctx, hit.Page, a); err != nil {
				s.refreshPDFAnnots(v)
				widget.Toast(i18n.T("pdf.redact.couldnTMarkForRedaction") + err.Error())
				return false
			}
		}
	}
	s.refreshPDFAnnots(v)
	widget.Toast(fmt.Sprintf(i18n.T("pdf.redact.markedAreas"), len(matches)))
	return true
}

func (s *Shell) drawPDFRedactionProperties(c *ui.Context, v *pdfDocument, a pdfAnnotation, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		label(c, i18n.T("ribbon.toolbar.redact"), 11.5, p.Ink3)
		ui.Paragraph(c, i18n.T("pdf.redact.markedForRedactionApplyingWillRemoveTheUnderlying")).Size(12).Color(p.Ink2)
		if ui.Button(c, i18n.T("pdf.redact.applyAllRedactions")).Clicked() {
			s.confirmPDFRedactions(v)
		}
		ui.Row(c, func() {
			if ui.Button(c, i18n.T("ribbon.toolbar.delete")).Danger().Clicked() {
				s.deletePDFAnnot(v, a.ID)
			}
			ui.Div(c, layout.Grow(1))
			if ui.Button(c, i18n.T("pdf.advanced.done")).Clicked() {
				v.SelectedAnnot = ""
				widget.Changed(c)
			}
		}, layout.Gap(8), layout.Middle())
	}, layout.W(width), layout.Shrink(0), layout.PadVH(10, 12), layout.Gap(8)).Bg(p.Panel)
}
