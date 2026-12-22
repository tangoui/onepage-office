package shell

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfCertView struct {
	open        bool
	seal        bool
	sealImage   []byte
	preview     image.Image
	fields      []engine.PDFFieldWidget
	path        *ui.Signal[string]
	identities  []engine.SigningIdentity
	loading     bool
	err         string
	chosenState *ui.Signal[string]
	signForm    *ui.Signal[pdfCertViewSignFormValues]
}

type pdfCertViewSignFormValues struct {
	source   string
	password string
	field    string
	visible  bool
}

func (d *pdfCertView) sourceSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.signForm), func(v *pdfCertViewSignFormValues) *string { return &v.source })
}

func (d *pdfCertView) passwordSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.signForm), func(v *pdfCertViewSignFormValues) *string { return &v.password })
}

func (d *pdfCertView) fieldSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.signForm), func(v *pdfCertViewSignFormValues) *string { return &v.field })
}

func (d *pdfCertView) visibleSignal() *ui.Signal[bool] {
	return ui.Field(formSignal(&d.signForm), func(v *pdfCertViewSignFormValues) *bool { return &v.visible })
}

func (d *pdfCertView) chosenSignal() *ui.Signal[string] {
	return formSignal(&d.chosenState)
}

type pdfCompareView struct {
	open, busy  bool
	path        *ui.Signal[string]
	err         string
	page, count int
	result      engine.PDFPageComparison
}

func (s *Shell) bindPDFCertificatePicker(app *tango.App, surface *tango.Surface) {
	s.pdf.pickCertificate = func() ([]string, error) {
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("pdf.m6.certificate"),
			Filters: []dialog.FileFilter{{Name: "PKCS #12", Patterns: []string{"*.pfx", "*.p12"}}}})
	}
}

func (s *Shell) registerPDFCertificateAndCompare(add func(command.Command)) {
	add(command.Command{ID: "pd:sign-cert", Label: i18n.T("pdf.m6.sign"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		d := &v.advanced.certificate
		if !d.loading {
			*d = pdfCertView{signForm: ui.NewSignal(pdfCertViewSignFormValues{visible: true, source: "file"})}
			_ = v.Session.WithDoc(func(doc engine.Doc) error {
				fields, err := engine.PDFFields(context.Background(), doc, v.Current)
				for _, field := range fields {
					if field.UnsignedSignature {
						d.fields = append(d.fields, field)
					}
				}
				return err
			})
		}
		d.open = true
	}})
	add(command.Command{ID: "pd:sign-seal", Label: i18n.T("pdf.parity.seal"), Enabled: s.pdfEditable, Run: func(string) {
		s.activePDF().advanced.certificate = pdfCertView{open: true, seal: true, signForm: ui.NewSignal(pdfCertViewSignFormValues{visible: true, source: "file"})}
	}})
	add(command.Command{ID: "pd:compare", Label: i18n.T("pdf.m6.compare"), Enabled: s.pdfEditable, Run: func(string) {
		d := &s.activePDF().advanced.compare
		if !d.busy {
			*d = pdfCompareView{open: true}
		}
	}})
}

func (s *Shell) drawPDFCertificate(c *ui.Context, v *pdfDocument) {
	d := &v.advanced.certificate
	title, apply := i18n.T("pdf.m6.sign"), i18n.T("pdf.m6.applySign")
	if d.seal {
		title, apply = i18n.T("pdf.parity.seal"), i18n.T("pdf.parity.applySeal")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 510, Centered: true, OK: apply,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if d.seal {
					if ui.Button(c, i18n.T("pdf.parity.sealImage")).Disabled(s.pdf.pickImage == nil).Clicked() {
						raw, err := s.pdf.pickImage()
						if err != nil {
							s.pdfDialogError(err)
						} else if len(raw) != 0 {
							d.sealImage = raw
							d.preview = nil
						}
					}
					if len(d.sealImage) != 0 {
						cfg, _, err := image.DecodeConfig(bytes.NewReader(d.sealImage))
						if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 16_000_000/cfg.Height && len(d.sealImage) <= 16<<20 {
							ui.Image(c, d.previewSeal()).Width(74).Height(74)
						}
					}
				}
				if !d.seal && (runtime.GOOS == "darwin" || runtime.GOOS == "windows") {
					s.m6PDFFormRow(c, i18n.T("pdf.m6.certificateSource"), func() {
						if ui.Select(c, d.sourceSignal(), []ui.Option{
							{Value: "file", Label: i18n.T("pdf.m6.certificate")},
							{Value: "store", Label: i18n.T("pdf.m6.systemStore")},
						}).A11yLabel(i18n.T("pdf.m6.certificateSource")).Layout(layout.Grow(1)).Changed() && d.sourceSignal().Peek() == "store" {
							s.loadPDFSigningIdentities(d)
						}
					})
				}
				if d.sourceSignal().Peek() == "store" {
					s.drawSystemIdentities(c, d)
				} else {
					s.pdfPathRow(c, i18n.T("pdf.m6.certificate"), formSignal(&d.path), s.pdf.pickCertificate)
					s.m6PDFFormRow(c, i18n.T("pdf.m6.password"), func() {
						ui.Input(c, d.passwordSignal()).Password().A11yLabel(i18n.T("pdf.m6.password")).Layout(layout.Grow(1)).Changed()
					})
				}
				if len(d.fields) != 0 {
					options := []ui.Option{{Value: "", Label: i18n.T("pdf.parity.newSignature")}}
					for _, field := range d.fields {
						options = append(options, ui.Option{Value: strconv.Itoa(field.ID), Label: field.Name})
					}
					s.m6PDFFormRow(c, i18n.T("pdf.parity.fieldSignature"), func() {
						ui.Select(c, d.fieldSignal(), options).A11yLabel(i18n.T("pdf.parity.fieldSignature")).Layout(layout.Grow(1)).Changed()
					})
				}
				if !d.seal && d.fieldSignal().Peek() == "" {
					ui.Checkbox(c, i18n.T("pdf.m6.visibleStamp"), d.visibleSignal()).Changed()
				}
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			if d.seal && len(d.sealImage) == 0 {
				widget.Toast(i18n.T("pdf.parity.sealImage"))
				return false
			}
			identity, err := d.signingIdentity()
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			d.passwordSignal().Set("")
			fieldID, _ := strconv.Atoi(d.fieldSignal().Peek())
			return s.runPDFRewrite(v, i18n.T("pdf.m6.signed"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.SignPDF(ctx, doc, identity, engine.SignatureOptions{Page: v.Current, Visible: d.visibleSignal().Peek(), SealImage: d.sealImage, FieldID: fieldID})
			})
		},
	}, &d.open)
	if !d.open {
		d.passwordSignal().Set("")
		d.sealImage, d.preview = nil, nil
	}
}

func (d *pdfCertView) previewSeal() image.Image {
	if d.preview == nil {
		d.preview, _, _ = image.Decode(bytes.NewReader(d.sealImage))
	}
	return d.preview
}

func (d *pdfCertView) signingIdentity() (engine.SigningIdentity, error) {
	if d.sourceSignal().Peek() == "store" {
		index, err := strconv.Atoi(d.chosenSignal().Peek())
		if err != nil || index < 0 || index >= len(d.identities) {
			return engine.SigningIdentity{}, i18n.Error("pdf.m6.chooseIdentity")
		}
		return d.identities[index], nil
	}
	info, err := os.Stat(formSignal(&d.path).Peek())
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return engine.SigningIdentity{}, i18n.Error("pdf.m6.certificateError")
	}
	data, err := os.ReadFile(formSignal(&d.path).Peek())
	if err != nil {
		return engine.SigningIdentity{}, i18n.Error("pdf.m6.certificateError")
	}
	defer clear(data)
	identity, err := engine.DecodeSigningIdentity(data, d.passwordSignal().Peek())
	if err != nil {
		return engine.SigningIdentity{}, i18n.Error("pdf.m6.certificateError")
	}
	return identity, nil
}

func (s *Shell) loadPDFSigningIdentities(d *pdfCertView) {
	if d.loading || len(d.identities) != 0 {
		return
	}
	d.loading, d.err = true, ""
	post := s.pdf.post
	work := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		identities, err := engine.SystemSigningIdentities(ctx)
		apply := func() {
			d.loading, d.identities = false, identities
			if err != nil {
				d.err = fmt.Sprintf(i18n.T("pdf.m6.systemError"), err.Error())
			} else if len(identities) != 0 {
				d.chosenSignal().Set("0")
			}
		}
		if post == nil {
			apply()
		} else {
			post(apply)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) drawSystemIdentities(c *ui.Context, d *pdfCertView) {
	switch {
	case d.loading:
		s.pdfDialogNote(c, i18n.T("pdf.m6.loadingIdentities"))
	case d.err != "":
		s.pdfDialogNote(c, d.err)
	case len(d.identities) == 0:
		s.pdfDialogNote(c, i18n.T("pdf.m6.noIdentities"))
	default:
		items := make([]ui.Option, 0, len(d.identities))
		for i, identity := range d.identities {
			cert := identity.Certificate
			name := cert.Subject.CommonName
			if name == "" {
				name = cert.Subject.String()
			}
			items = append(items, ui.Option{
				Value: strconv.Itoa(i), Label: fmt.Sprintf(i18n.T("pdf.m6.identityLabel"), name, cert.SerialNumber.Text(16)),
			})
		}
		s.m6PDFFormRow(c, i18n.T("pdf.m6.systemIdentity"), func() {
			ui.Select(c, d.chosenSignal(), items).A11yLabel(i18n.T("pdf.m6.systemIdentity")).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		})
	}
}

func (s *Shell) m6PDFFormRow(c *ui.Context, title string, control func()) {
	ui.Row(c, func() {
		label(c, title, 13, s.palette().Ink2).Layout(layout.W(150))
		control()
	}, layout.Middle())
}

func (s *Shell) pdfPathRow(c *ui.Context, title string, path *ui.Signal[string], choose func() ([]string, error)) {
	s.m6PDFFormRow(c, title, func() {
		ui.Input(c, path).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		if choose != nil && ui.Button(c, i18n.T("word.compare.browse")).Clicked() {
			files, err := choose()
			if err != nil {
				s.pdfDialogError(err)
			} else if len(files) > 0 {
				path.Set(files[0])
			}
		}
	})
}

func (s *Shell) drawPDFCompare(c *ui.Context, v *pdfDocument) {
	d, p := &v.advanced.compare, s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.m6.compare"), Width: 835, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				var choose func() ([]string, error)
				if s.opener != nil {
					choose = func() ([]string, error) { return s.opener(kind.PDF) }
				}
				s.pdfPathRow(c, i18n.T("pdf.m6.otherPDF"), formSignal(&d.path), choose)
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("ribbon.toolbar.compare")).Disabled(d.busy || formSignal(&d.path).Peek() == "").Clicked() {
						s.loadPDFComparison(v, 0)
					}
					if d.count > 0 {
						if ui.Button(c, i18n.T("pdf.m6.previous")).Disabled(d.busy || d.page == 0).Clicked() {
							s.loadPDFComparison(v, d.page-1)
						}
						label(c, fmt.Sprintf(i18n.T("pdf.m6.page"), d.page+1, d.count), 13, p.Ink2)
						if ui.Button(c, i18n.T("pdf.m6.next")).Disabled(d.busy || d.page+1 >= d.count).Clicked() {
							s.loadPDFComparison(v, d.page+1)
						}
					}
				}, layout.Gap(8), layout.Middle())
				switch {
				case d.busy:
					s.pdfDialogNote(c, i18n.T("pdf.m6.comparing"))
				case d.err != "":
					s.pdfDialogNote(c, fmt.Sprintf(i18n.T("pdf.m6.compareError"), d.err))
				case d.count > 0:
					s.drawPDFComparisonResult(c, d.result)
				}
			}, layout.Pad(16), layout.Gap(10))
		},
	}, &d.open)
}

func (s *Shell) loadPDFComparison(v *pdfDocument, page int) {
	d := &v.advanced.compare
	d.busy, d.err = true, ""
	path := filepath.Clean(formSignal(&d.path).Peek())
	work := func() {
		ctx := context.Background()
		var result engine.PDFPageComparison
		var count int
		eng, err := sharedPDFEngine()
		if err == nil {
			var other engine.Doc
			other, err = eng.Open(ctx, path, "")
			if err == nil {
				defer other.Close()
				err = v.Session.WithDoc(func(doc engine.Doc) error {
					count = max(doc.PageCount(), other.PageCount())
					result, err = engine.ComparePDFPage(ctx, doc, other, page)
					return err
				})
			}
		}
		apply := func() {
			d.busy = false
			if err != nil {
				d.err = err.Error()
				return
			}
			d.page, d.count, d.result = page, count, result
		}
		if s.pdf.post != nil {
			s.pdf.post(apply)
		} else {
			apply()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
}

func (s *Shell) drawPDFComparisonResult(c *ui.Context, result engine.PDFPageComparison) {
	p := s.palette()
	ui.Scroll(c, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				s.drawPDFComparisonSide(c, i18n.T("pdf.m6.currentPDF"), result.LeftImage, result.LeftText, result.RightText, false)
				s.drawPDFComparisonSide(c, i18n.T("pdf.m6.otherPDF"), result.RightImage, result.RightText, result.LeftText, true)
			}, layout.Gap(12))
			if result.ChangedPixels > 0 {
				label(c, fmt.Sprintf(i18n.T("pdf.m6.changedPixels"), result.ChangedPixels), 13, p.Ink2)
				s.drawPDFComparisonImage(c, result.Difference, 200, i18n.T("pdf.m6.imageDiff"))
			}
			if result.LeftText == result.RightText {
				label(c, i18n.T("pdf.m6.textMatches"), 13, p.Ink2)
			}
		}, layout.Gap(10))
	}, layout.H(410))
}

func (s *Shell) drawPDFComparisonSide(c *ui.Context, name string, img *image.RGBA, text, other string, added bool) {
	p := s.palette()
	ui.Column(c, func() {
		label(c, name, 13, p.Ink).Strong()
		if img == nil {
			s.pdfDialogNote(c, i18n.T("pdf.m6.missingPage"))
			return
		}
		s.drawPDFComparisonImage(c, img, 280, name)
		remaining := make(map[string]int)
		for line := range strings.SplitSeq(other, "\n") {
			remaining[line]++
		}
		for value := range strings.SplitSeq(text, "\n") {
			line := ui.Paragraph(c, value).Size(12).Color(p.Ink2)
			if remaining[value] > 0 {
				remaining[value]--
			} else if added {
				line.Color(p.OK).Underline()
			} else {
				line.Color(p.Err).Delete()
			}
		}
	}, layout.Grow(1), layout.MinW(0), layout.Gap(8))
}

func (s *Shell) drawPDFComparisonImage(c *ui.Context, img *image.RGBA, height float32, name string) {
	ui.Div(c, layout.H(height)).Bg(s.palette().Desk).
		Semantics(a11y.RoleImage, name).Paint(func(l *paint.List, r geom.Rect) {
		b := img.Bounds()
		scale := min(r.W/float32(b.Dx()), r.H/float32(b.Dy()))
		w, h := float32(b.Dx())*scale, float32(b.Dy())*scale
		l.DrawImage(img, geom.R(r.X+(r.W-w)/2, r.Y+(r.H-h)/2, w, h), geom.Rad(0))
	})
}
