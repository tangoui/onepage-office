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
	header                                                 engine.HeaderFooter
	headerStart                                            string
	headerNumber                                           bool
	privacy                                                engine.PrivacyOptions
	signatures                                             []*model.SignatureValidationResult
	verifyErr                                              string
	edit                                                   engine.TextEdit
	editSize, editColor                                    string
	editPage                                               int
	editPoint                                              engine.Point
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
		d.privacy = engine.PrivacyOptions{Metadata: true, Hidden: true, Attachments: true, Actions: true}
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
	if d.headerStart == "" {
		d.headerStart = "1"
	}
	if number && d.header.Number == "" {
		d.header.Number = i18n.T("pdf.advanced.pageNOfN")
	}
	d.headerOpen, d.headerNumber = true, number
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
					v.advanced.header.Number, v.advanced.headerStart = "", "1"
				} else {
					v.advanced.header.Header, v.advanced.header.Footer = "", ""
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
				if !d.headerNumber {
					s.pdfFormRow(c, i18n.T("pdf.advanced.headerText"), func() {
						bindField(c, &d.header.Header, func(signal *ui.Signal[string]) *ui.InputW {
							// TODO(signals-field)
							return ui.Input(c, signal).A11yLabel(i18n.T("pdf.advanced.headerText")).Placeholder(i18n.T("pdf.advanced.forExample2026BudgetReport")).Layout(layout.Grow(1), layout.H(30))
						})
					})
					s.pdfFormRow(c, i18n.T("pdf.advanced.footerText"), func() {
						bindField(c, &d.header.Footer, func(signal *ui.Signal[string]) *ui.InputW {
							// TODO(signals-field)
							return ui.Input(c, signal).A11yLabel(i18n.T("pdf.advanced.footerText")).Placeholder(i18n.T("pdf.advanced.forExampleInternalUseOnly")).Layout(layout.Grow(1), layout.H(30))
						})
					})
					return
				}
				s.pdfFormRow(c, i18n.T("ribbon.toolbar.format"), func() {
					bindField(c, &d.header.Number, func(signal *ui.Signal[string]) *ui.SelectW {
						// TODO(signals-field)
						return ui.Select(c, signal, pdfNumberFormats()).A11yLabel(i18n.T("ribbon.toolbar.format")).Layout(layout.Grow(1), layout.H(30))
					})
				})
				s.pdfFormRow(c, i18n.T("pdf.advanced.startingPageNumber"), func() {
					bindField(c, &d.headerStart, func(signal *ui.Signal[string]) *ui.InputW {
						// TODO(signals-field)
						return ui.Input(c, signal).A11yLabel(i18n.T("pdf.advanced.startingPageNumber")).Layout(layout.Size(84, 30))
					})
				})
				s.pdfDialogNote(c, i18n.T("pdf.advanced.pageNumbersAppearOnTheRightSideOf"))
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			if !d.headerNumber {
				return s.runPDFRewrite(v, i18n.T("pdf.advanced.headerAndFooterUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.WriteMarginText(ctx, doc, d.header.Header, d.header.Footer)
				})
			}
			start, err := strconv.Atoi(strings.TrimSpace(d.headerStart))
			if err != nil || start < 0 {
				widget.Toast(i18n.T("pdf.advanced.enterAValidStartingPageNumber"))
				return false
			}
			d.header.Start = start
			return s.runPDFRewrite(v, i18n.T("pdf.advanced.headerAndFooterUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.WritePageNumbers(ctx, doc, d.header.Number, start)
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
				bindField(c, &d.privacy.Metadata, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.documentPropertiesAuthorCreationToolModificationDate"), signal)
				})
				bindField(c, &d.privacy.Annotations, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.annotationsAndComments"), signal)
				})
				bindField(c, &d.privacy.Hidden, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.hiddenTextAndLayers"), signal)
				})
				bindField(c, &d.privacy.Attachments, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.attachments"), signal)
				})
				bindField(c, &d.privacy.Actions, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.scriptsAndFormActions"), signal)
				})
				bindField(c, &d.privacy.ExternalLinks, func(signal *ui.Signal[bool]) *ui.CheckboxW {
					// TODO(signals-field)
					return ui.Checkbox(c, i18n.T("pdf.advanced.linksToExternalWebPages"), signal)
				})
			}, layout.Pad(16))
		}, OnOK: func() bool {
			return s.runPDFRewrite(v, i18n.T("pdf.advanced.hiddenInformationRemoved"), true, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.CleanPrivacy(ctx, doc, d.privacy)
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
		d.edit, err = engine.OriginalTextAt(context.Background(), doc, page, point)
		return err
	}); err != nil {
		return
	}
	d.editPage, d.editPoint = page, point
	d.editSize = strconv.FormatFloat(d.edit.FontSize, 'f', -1, 64)
	d.editColor = fmt.Sprintf("#%02X%02X%02X", d.edit.Color[0], d.edit.Color[1], d.edit.Color[2])
	d.editOpen = true
}

func (s *Shell) drawPDFOriginalTextDialog(c *ui.Context, v *pdfDocument) {
	d := &v.advanced
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.editText"), Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				bindField(c, &d.edit.Text, func(signal *ui.Signal[string]) *ui.TextAreaW {
					// TODO(signals-field)
					return ui.TextArea(c, signal).A11yLabel(i18n.T("pdf.advanced.originalText")).Rows(4)
				})
				s.pdfFormRow(c, i18n.T("ribbon.toolbar.fontSize"), func() {
					bindField(c, &d.editSize, func(signal *ui.Signal[string]) *ui.InputW {
						// TODO(signals-field)
						return ui.Input(c, signal).A11yLabel(i18n.T("ribbon.toolbar.fontSize")).Layout(layout.W(84))
					})
				})
				s.pdfFormRow(c, i18n.T("word.appearance.color"), func() {
					bindField(c, &d.editColor, func(signal *ui.Signal[string]) *ui.InputW {
						// TODO(signals-field)
						return ui.Input(c, signal).A11yLabel(i18n.T("word.appearance.color")).Placeholder("#000000").Layout(layout.W(120))
					})
				})
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			size, err := strconv.ParseFloat(d.editSize, 64)
			value := strings.TrimPrefix(strings.TrimSpace(d.editColor), "#")
			color, colorErr := strconv.ParseUint(value, 16, 24)
			if err != nil || size <= 0 || colorErr != nil || len(value) != 6 {
				widget.Toast(i18n.T("pdf.advanced.enterAValidFontSizeAndColor"))
				return false
			}
			d.edit.FontSize, d.edit.Color = size, [3]uint8{uint8(color >> 16), uint8(color >> 8), uint8(color)}
			var fallback bool
			ok := s.runPDFRewrite(v, i18n.T("pdf.advanced.textUpdated"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				var data []byte
				var err error
				data, fallback, err = engine.EditOriginalText(ctx, doc, d.editPage, d.editPoint, d.edit)
				return data, err
			})
			if ok && fallback {
				widget.Toast(i18n.T("pdf.advanced.aFallbackFontWasEmbeddedBecauseTheOriginal"))
			}
			return ok
		}}, &d.editOpen)
}
