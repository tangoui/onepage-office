package shell

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfAdvanced struct {
	certificate                                            pdfCertView
	compare                                                pdfCompareView
	headerOpen, privacyOpen, verifyOpen, editing, editOpen bool
	signatures                                             []*model.SignatureValidationResult
	verifyErr                                              string
	editPage                                               int
	editPoint                                              engine.Point
	editForm                                               *ui.Signal[pdfAdvancedEditFormValues]
	privacyState                                           *ui.Signal[engine.PrivacyOptions]
	headerForm                                             *ui.Signal[pdfAdvancedHeaderFormValues]
}

type pdfAdvancedHeaderFormValues struct {
	header       engine.HeaderFooter
	headerStart  string
	headerNumber bool
}

type pdfAdvancedEditFormValues struct {
	edit      engine.TextEdit
	editSize  string
	editColor string
}

func (d *pdfAdvanced) headerSignal() *ui.Signal[engine.HeaderFooter] {
	return ui.Field(formSignal(&d.headerForm), func(v *pdfAdvancedHeaderFormValues) *engine.HeaderFooter { return &v.header })
}

func (d *pdfAdvanced) headerStartSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.headerForm), func(v *pdfAdvancedHeaderFormValues) *string { return &v.headerStart })
}

func (d *pdfAdvanced) headerNumberSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.headerForm), func(v *pdfAdvancedHeaderFormValues) *bool { return &v.headerNumber })
}

func (d *pdfAdvanced) privacySignal() *ui.Signal[engine.PrivacyOptions] {
	return formSignal(&d.privacyState)
}

func (d *pdfAdvanced) editSignal() *ui.Signal[engine.TextEdit] {
	return ui.Field(formSignal(&d.editForm), func(v *pdfAdvancedEditFormValues) *engine.TextEdit { return &v.edit })
}

func (d *pdfAdvanced) editSizeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.editForm), func(v *pdfAdvancedEditFormValues) *string { return &v.editSize })
}

func (d *pdfAdvanced) editColorSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.editForm), func(v *pdfAdvancedEditFormValues) *string { return &v.editColor })
}

var pdfNumberFormats = i18n.ByLocale(func() []ui.Option {
	return []ui.Option{
		{Label: i18n.T("pdf.advanced.noPageNumbers")}, {Value: "{n}", Label: "1, 2, 3"}, {Value: i18n.T("pdf.advanced.pageN"), Label: i18n.T("pdf.advanced.page1")},
		{Value: i18n.T("pdf.advanced.pageNOfN"), Label: i18n.T("pdf.advanced.page1Of3")}, {Value: "{n} / {N}", Label: "1 / 3"},
	}
})

func (s *Shell) registerPDFAdvanced(add func(command.Command)) {
	s.registerPDFCertificateAndCompare(add)
	enabled := s.pdfEditable
	add(command.Command{ID: "pd:et", Label: i18n.T("ribbon.toolbar.editText"), Enabled: enabled,
		Run: func(string) {
			v := s.activePDF()
			s.setPDFTool(v, "select")
			v.advanced.editing = !v.advanced.editing
		}, Checked: func() bool { return enabled() && s.activePDF().advanced.editing }})
	add(command.Command{ID: "pd:hf", Label: i18n.T("ribbon.toolbar.headerFooter"), Enabled: enabled, Run: func(string) {
		s.openPDFHeaderFooter(s.activePDF(), false)
	}})
	add(command.Command{ID: "pd:hf:num", Label: i18n.T("ribbon.toolbar.pageNumber"), Enabled: enabled, Run: func(string) {
		s.openPDFHeaderFooter(s.activePDF(), true)
	}})
	add(command.Command{ID: "pd:priv", Label: i18n.T("ribbon.toolbar.removeHiddenInformation"), Enabled: enabled, Run: func(string) {
		d := &s.activePDF().advanced
		d.privacySignal().Set(engine.PrivacyOptions{Metadata: true, Hidden: true, Attachments: true, Actions: true})
		d.privacyOpen = true
	}})
	add(command.Command{ID: "pd:verify", Label: i18n.T("ribbon.toolbar.validateSignature"), Enabled: enabled, Run: func(string) {
		v := s.activePDF()
		d := &v.advanced
		d.verifyErr = ""
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			d.signatures, err = engine.VerifySignatures(context.Background(), doc, nil)
			return err
		})
		if err != nil {
			d.verifyErr = err.Error()
		}
		d.verifyOpen = true
	}})
}

func (s *Shell) openPDFHeaderFooter(v *pdfDocument, number bool) {
	d := &v.advanced
	if d.headerStartSignal().Peek() == "" {
		d.headerStartSignal().Set("1")
	}
	if number && d.headerSignal().Peek().Number == "" {
		ui.Field(d.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Number }).Set(i18n.T("pdf.advanced.pageNOfN"))
	}
	{
		var nextHeaderOpen bool
		var nextHeaderNumber bool
		nextHeaderOpen, nextHeaderNumber = true, number
		d.headerOpen = nextHeaderOpen
		d.headerNumberSignal().Set(nextHeaderNumber)
	}
}

func (s *Shell) openPDFAdvancedMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil {
		return false
	}
	number := title == i18n.T("ribbon.toolbar.pageNumber")
	if !number && title != i18n.T("ribbon.toolbar.headerFooter") {
		return false
	}
	add, update, remove := "pdf.dropdown.addHeaderFooter", "pdf.dropdown.updateHeaderFooter", "pdf.advanced.removeHeaderAndFooter"
	if number {
		add, update, remove = "pdf.dropdown.addPageNumber", "pdf.dropdown.updatePageNumber", "pdf.dropdown.deletePageNumber"
	}
	widget.OpenMenu(c, title, []widget.MenuItem{
		{Label: i18n.T(add), Icon: "header", Run: func() { s.openPDFHeaderFooter(v, number) }},
		{Label: i18n.T(update), Icon: "text", Run: func() { s.openPDFHeaderFooter(v, number) }},
		{Label: i18n.T(remove), Icon: "trash", Run: func() {
			if s.runPDFRewrite(v, i18n.T(remove), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				if number {
					return engine.WritePageNumbers(ctx, doc, "", 1)
				}
				return engine.WriteMarginText(ctx, doc, "", "")
			}) {
				if number {
					ui.Field(v.advanced.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Number }).Set("")
					v.advanced.headerStartSignal().Set("1")
				} else {
					ui.Field(v.advanced.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Header }).Set("")
					ui.Field(v.advanced.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Footer }).Set("")
				}
			}
		}},
	}, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) drawPDFAdvanced(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	if !d.headerOpen && !d.privacyOpen && !d.verifyOpen && !d.editOpen && !d.certificate.open && !d.compare.open {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		s.drawPDFHeaderFooterDialog(c, v)
		s.drawPDFPrivacyDialog(c, v)
		s.drawPDFSignatureVerification(c, v)
		s.drawPDFOriginalTextDialog(c, v)
		s.drawPDFCertificate(c, v)
		s.drawPDFCompare(c, v)
	})
}

func (s *Shell) pdfFormRow(c *ui.Context, title string, control func()) {
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink2).Layout(layout.W(94))
		control()
	}, layout.Middle())
}

func (s *Shell) drawPDFHeaderFooterDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.headerFooter"), Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if !d.headerNumberSignal().Peek() {
					s.pdfFormRow(c, i18n.T("pdf.advanced.headerText"), func() {
						ui.Input(c, ui.Field(d.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Header })).A11yLabel(i18n.T("pdf.advanced.headerText")).Placeholder(i18n.T("pdf.advanced.forExample2026BudgetReport")).Layout(layout.Grow(1), layout.H(30)).Changed()
					})
					s.pdfFormRow(c, i18n.T("pdf.advanced.footerText"), func() {
						ui.Input(c, ui.Field(d.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Footer })).A11yLabel(i18n.T("pdf.advanced.footerText")).Placeholder(i18n.T("pdf.advanced.forExampleInternalUseOnly")).Layout(layout.Grow(1), layout.H(30)).Changed()
					})
					return
				}
				s.pdfFormRow(c, i18n.T("ribbon.toolbar.format"), func() {
					ui.Select(c, ui.Field(d.headerSignal(), func(v *engine.HeaderFooter) *string { return &v.Number }), pdfNumberFormats()).A11yLabel(i18n.T("ribbon.toolbar.format")).Layout(layout.Grow(1), layout.H(30)).Changed()
				})
				s.pdfFormRow(c, i18n.T("pdf.advanced.startingPageNumber"), func() {
					ui.Input(c, d.headerStartSignal()).A11yLabel(i18n.T("pdf.advanced.startingPageNumber")).Layout(layout.Size(84, 30)).Changed()
				})
				s.pdfDialogNote(c, i18n.T("pdf.advanced.pageNumbersAppearOnTheRightSideOf"))
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			if !d.headerNumberSignal().Peek() {
				return s.runPDFRewrite(v, i18n.T("pdf.advanced.headerAndFooterUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.WriteMarginText(ctx, doc, d.headerSignal().Peek().Header, d.headerSignal().Peek().Footer)
				})
			}
			start, err := strconv.Atoi(strings.TrimSpace(d.headerStartSignal().Peek()))
			if err != nil || start < 0 {
				widget.Toast(i18n.T("pdf.advanced.enterAValidStartingPageNumber"))
				return false
			}
			ui.Field(d.headerSignal(), func(v *engine.HeaderFooter) *int { return &v.Start }).Set(start)
			return s.runPDFRewrite(v, i18n.T("pdf.advanced.headerAndFooterUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WritePageNumbers(ctx, doc, d.headerSignal().Peek().Number, start)
			})
		}}, &d.headerOpen)
}

func (s *Shell) drawPDFPrivacyDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.advanced.removeHiddenInformation"), Width: 440, Centered: true, OK: i18n.T("pdf.advanced.remove"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				s.pdfDialogNote(c, i18n.T("pdf.advanced.removeHiddenInformationBeforeSharingThisFile"))
				ui.Div(c, layout.H(8))
				ui.Checkbox(c, i18n.T("pdf.advanced.documentPropertiesAuthorCreationToolModificationDate"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.Metadata })).Changed()
				ui.Checkbox(c, i18n.T("pdf.advanced.annotationsAndComments"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.Annotations })).Changed()
				ui.Checkbox(c, i18n.T("pdf.advanced.hiddenTextAndLayers"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.Hidden })).Changed()
				ui.Checkbox(c, i18n.T("pdf.advanced.attachments"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.Attachments })).Changed()
				ui.Checkbox(c, i18n.T("pdf.advanced.scriptsAndFormActions"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.Actions })).Changed()
				ui.Checkbox(c, i18n.T("pdf.advanced.linksToExternalWebPages"), ui.Field(d.privacySignal(), func(v *engine.PrivacyOptions) *bool { return &v.ExternalLinks })).Changed()
			}, layout.Pad(16))
		}, OnOK: func() bool {
			return s.runPDFRewrite(v, i18n.T("pdf.advanced.hiddenInformationRemoved"), true, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.CleanPrivacy(ctx, doc, d.privacySignal().Peek())
			})
		}}, &d.privacyOpen)
}

func (s *Shell) drawPDFSignatureVerification(c *ui.Context, v *pdfDocument) {
	d, p := &v.advanced, s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.advanced.signaturesPanel"), Width: 440, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch {
				case d.verifyErr != "":
					ui.Text(c, i18n.T("pdf.advanced.couldnTValidateSignatures")+d.verifyErr).Size(13).Color(p.Err)
				case len(d.signatures) == 0:
					s.pdfDialogNote(c, i18n.T("pdf.advanced.thisFileHasNoDigitalSignaturesYet"))
				default:
					s.drawPDFSignatureEvidence(c, d.signatures)
				}
			}, layout.Pad(16), layout.Gap(8))
		}}, &d.verifyOpen)
}

func (s *Shell) drawPDFSignatureEvidence(c *ui.Context, signatures []*model.SignatureValidationResult) {
	p := s.palette()
	allValid := true
	for _, sig := range signatures {
		allValid = allValid && sig.Status == model.SignatureStatusValid && sig.DocModified == model.False
	}
	ui.Row(c, func() {
		icon, tone, title := "check", p.OK, fmt.Sprintf(i18n.T("pdf.advanced.signaturesAllValid"), len(signatures))
		if !allValid {
			icon, tone, title = "info", p.Warn, fmt.Sprintf(i18n.T("pdf.advanced.signaturesSomeWithIssues"), len(signatures))
		}
		ui.Row(c, func() { s.symbol(c, icon, 18, tone) }, layout.Size(36, 36), layout.Center(), layout.Middle()).Bg(p.Panel2).Radius(18)
		ui.Column(c, func() {
			label(c, title, 14, p.Ink).Strong()
			for _, sig := range signatures {
				if engine.IsElectronicSeal(sig) {
					authenticated := false
					for _, signer := range sig.Details.Signers {
						authenticated = authenticated || signer != nil && signer.Evidence.SignatureAuthenticated == model.True
					}
					tone, state := p.Warn, "sealUnverified"
					if authenticated && sig.DocModified == model.False {
						tone, state = p.OK, "sealVerified"
					}
					ui.Text(c, i18n.T("pdf.parity."+state)).Size(12).Color(tone)
				}
				if sig.DocModified == model.True {
					ui.Text(c, i18n.T("pdf.advanced.theDocumentWasModifiedAfterSigning")).Size(12).Color(p.Warn)
				} else if sig.DocModified == model.False {
					ui.Text(c, i18n.T("pdf.advanced.theDocumentHasRemainedUnchangedSinceSigning")).Size(12).Color(p.Ink3)
				}
				for _, signer := range sig.Details.Signers {
					if signer != nil && signer.Certificate != nil {
						ui.Text(c, i18n.T("pdf.advanced.signedBy")+signer.Certificate.Subject).Size(12).Color(p.Ink3)
					}
				}
				if when := sig.SigningTime(); when != "" {
					ui.Text(c, i18n.T("pdf.advanced.signedOn")+when).Size(12).Color(p.Ink3)
				}
				if sig.Reason != 0 {
					ui.Text(c, sig.Reason.String()).Size(12).Color(p.Warn)
				}
			}
		}, layout.Grow(1), layout.MinW(0), layout.Gap(4))
	}, layout.Gap(12))
}

func (s *Shell) runPDFRewrite(v *pdfDocument, success string, erase bool, rewrite func(context.Context, engine.Doc) ([]byte, error)) bool {
	if err := v.Session.Rewrite(context.Background(), erase, rewrite); err != nil {
		widget.Toast(err.Error())
		return false
	}
	s.applyPDFPageOp(v, nil)
	widget.Toast(success)
	return true
}

func (s *Shell) pdfDialogNote(c *ui.Context, value string) {
	p := s.palette()
	ui.Column(c, func() { ui.Text(c, value).Size(12).Color(p.Ink2) }, layout.Pad(10)).Bg(p.Panel2).Radius(6)
}

func (s *Shell) drawPDFOriginalTextBar(c *ui.Context, v *pdfDocument) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Row(c, func() {
			label(c, i18n.T("pdf.advanced.clickAnyParagraphToEditItTheFont"), 12, p.Panel)
			if ui.Button(c, i18n.T("pdf.advanced.done")).Clicked() {
				v.advanced.editing = false
				widget.Changed(c)
			}
		}, layout.PadVH(3, 8), layout.Gap(8), layout.Middle()).Bg(p.Ink).Radius(6)
	}, layout.H(39), layout.Middle(), layout.Center()).Bg(p.Desk)
}

func (s *Shell) openPDFOriginalText(v *pdfDocument, page int, point engine.Point) {
	d := &v.advanced
	if d.editOpen {
		return
	}
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		{
			var nextEdit engine.TextEdit
			var nextValue2 error
			nextEdit, nextValue2 = engine.OriginalTextAt(context.Background(), doc, page, point)
			d.editSignal().Set(nextEdit)
			err = nextValue2
		}
		return err
	}); err != nil {
		return
	}
	d.editPage, d.editPoint = page, point
	d.editSizeSignal().Set(strconv.FormatFloat(d.editSignal().Peek().FontSize, 'f', -1, 64))
	d.editColorSignal().Set(fmt.Sprintf("#%02X%02X%02X", d.editSignal().Peek().Color[0], d.editSignal().Peek().Color[1], d.editSignal().Peek().Color[2]))
	d.editOpen = true
}

func (s *Shell) drawPDFOriginalTextDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.editText"), Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.TextArea(c, ui.Field(d.editSignal(), func(v *engine.TextEdit) *string { return &v.Text })).A11yLabel(i18n.T("pdf.advanced.originalText")).Rows(4).Changed()
				s.pdfFormRow(c, i18n.T("ribbon.toolbar.fontSize"), func() {
					ui.Input(c, d.editSizeSignal()).A11yLabel(i18n.T("ribbon.toolbar.fontSize")).Layout(layout.W(84)).Changed()
				})
				s.pdfFormRow(c, i18n.T("word.appearance.color"), func() {
					ui.Input(c, d.editColorSignal()).A11yLabel(i18n.T("word.appearance.color")).Placeholder("#000000").Layout(layout.W(120)).Changed()
				})
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			size, err := strconv.ParseFloat(d.editSizeSignal().Peek(), 64)
			value := strings.TrimPrefix(strings.TrimSpace(d.editColorSignal().Peek()), "#")
			color, colorErr := strconv.ParseUint(value, 16, 24)
			if err != nil || size <= 0 || colorErr != nil || len(value) != 6 {
				widget.Toast(i18n.T("pdf.advanced.enterAValidFontSizeAndColor"))
				return false
			}
			{
				var nextFontSize float64
				var nextColor [3]uint8
				nextFontSize, nextColor = size, [3]uint8{uint8(color >> 16), uint8(color >> 8), uint8(color)}
				ui.Field(d.editSignal(), func(v *engine.TextEdit) *float64 { return &v.FontSize }).Set(nextFontSize)
				ui.Field(d.editSignal(), func(v *engine.TextEdit) *[3]uint8 { return &v.Color }).Set(nextColor)
			}
			var fallback bool
			ok := s.runPDFRewrite(v, i18n.T("pdf.advanced.textUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				var data []byte
				var err error
				data, fallback, err = engine.EditOriginalText(ctx, doc, d.editPage, d.editPoint, d.editSignal().Peek())
				return data, err
			})
			if ok && fallback {
				widget.Toast(i18n.T("pdf.advanced.aFallbackFontWasEmbeddedBecauseTheOriginal"))
			}
			return ok
		}}, &d.editOpen)
}
