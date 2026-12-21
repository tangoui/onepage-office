package shell

import (
	"bytes"
	"context"
	"image"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfPictureOCR struct {
	open, busy bool
	err        string
	cancel     context.CancelFunc
	searchable bool
	page       int
	region     engine.Rect
	form       *ui.Signal[pdfPictureOCRFormValues]
}

type pdfPictureOCRFormValues struct {
	language string
	text     string
}

func (d *pdfPictureOCR) languageSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfPictureOCRFormValues) *string { return &v.language })
}

func (d *pdfPictureOCR) textSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfPictureOCRFormValues) *string { return &v.text })
}

func (s *Shell) registerPDFParityConversion(add func(command.Command)) {
	add(command.Command{ID: "pd:searchable", Label: i18n.T("pdf.parity.searchable"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		if !v.pictureOCR.busy {
			v.pictureOCR = pdfPictureOCR{open: true, searchable: true, form: ui.NewSignal(pdfPictureOCRFormValues{language: "chi_sim+eng"})}
		}
	}})
	add(command.Command{ID: "pd:picturetext", Label: i18n.T("pdf.parity.pictureText"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		if !v.pictureOCR.busy {
			v.pictureOCR = pdfPictureOCR{open: true, form: ui.NewSignal(pdfPictureOCRFormValues{language: "chi_sim+eng"})}
		}
	}})
	add(command.Command{ID: "pd:to-ofd", Label: i18n.T("pdf.parity.toOFD"), Enabled: s.pdfEditable, Run: func(string) {
		s.exportPDFAsOFD(s.activePDF())
	}})
	add(command.Command{ID: "pd:ofd-to-pdf", Label: i18n.T("pdf.parity.toPDF"), Enabled: func() bool {
		v := s.activePDF()
		return v != nil && v.fixed != nil
	}, Run: func(string) { s.exportOfficePDF() }})
}

func (s *Shell) drawPDFPictureOCR(c *ui.Context, v *pdfDocument) {
	d := &v.pictureOCR
	if !d.open {
		return
	}
	title, ok := i18n.T("pdf.parity.pictureText"), i18n.T("ribbon.toolbar.copy")
	if d.searchable {
		title, ok = i18n.T("pdf.parity.searchable"), i18n.T("pdf.toolpage.startRecognition")
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 500, Centered: true, OK: ok,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					ui.Select(c, d.languageSignal(), []ui.Option{
						{Value: "chi_sim+eng", Label: i18n.T("pdf.ocr.simplifiedChineseEnglish")},
						{Value: "chi_tra+eng", Label: i18n.T("pdf.ocr.traditionalChineseEnglish")},
						{Value: "eng", Label: i18n.T("pdf.ocr.englishOnly")},
					}).A11yLabel(i18n.T("pdf.parity.ocrLanguage")).Disabled(d.busy).Changed()
				}, layout.Middle(), layout.Gap(8))
				if !d.searchable {
					ui.Row(c, func() {
						if ui.Button(c, i18n.T("pdf.parity.ocrSelectRegion")).Disabled(d.busy).Clicked() {
							d.open = false
							v.advanced.editing = false
							s.setPDFTool(v, "ocrRegion")
							widget.Toast(i18n.T("pdf.parity.ocrSelectRegion"))
						}
						if d.region.Min != d.region.Max && ui.Button(c, i18n.T("pdf.toolpage.startRecognition")).Disabled(d.busy).Clicked() {
							s.runPDFRegionOCR(v, d)
						}
						if ui.Button(c, i18n.T("ribbon.toolbar.addPicture")).Disabled(d.busy || s.pdf.pickImage == nil).Clicked() {
							s.runPDFPictureOCR(d)
						}
					}, layout.Middle(), layout.Gap(8))
				}
				if d.busy {
					label(c, i18n.T("pdf.parity.recognizing"), 12, s.palette().Ink2)
				}
				if d.err != "" {
					label(c, d.err, 12, s.palette().Err)
				}
				if !d.searchable {
					ui.TextArea(c, d.textSignal()).ReadOnly().A11yLabel(i18n.T("pdf.parity.pictureText")).Layout(layout.H(170)).Changed()
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			if d.searchable && !d.busy {
				s.runPDFSearchable(v, d)
				return !d.busy && d.err == ""
			}
			if d.textSignal().Peek() != "" && !d.busy {
				c.Window().WriteClipboard(d.textSignal().Peek())
			}
			return false
		}}, &d.open)
	if !d.open && d.cancel != nil {
		d.cancel()
	}
}

func (s *Shell) runPDFPictureOCR(d *pdfPictureOCR) {
	raw, err := s.pdf.pickImage()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	s.startPDFOCR(d, func(ctx context.Context, language string, rec ocr.Recognizer) (string, error) {
		im, err := decodePDFPicture(raw)
		if err != nil {
			return "", err
		}
		return ocr.RecognizePicture(ctx, im, rec, language)
	})
}

func decodePDFPicture(raw []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24_000_000/cfg.Height {
		return nil, i18n.Error("pdf.parity.ocrPictureTooLarge")
	}
	im, _, err := image.Decode(bytes.NewReader(raw))
	return im, err
}

func (s *Shell) pdfOCRRecognizer(ctx context.Context, language string) (ocr.Recognizer, error) {
	if s.pdf.ocrRecognizer != nil {
		return s.pdf.ocrRecognizer(ctx, language)
	}
	models, err := pdfOCRModels()
	if err != nil {
		return nil, err
	}
	if err := models.Fetch(ctx, language, nil); err != nil {
		return nil, err
	}
	return ocr.Tesseract{Models: models}, nil
}

func (s *Shell) startPDFOCR(d *pdfPictureOCR, recognize func(context.Context, string, ocr.Recognizer) (string, error)) {
	s.runPDFOCRJob(d, func(ctx context.Context, language string) (func() error, error) {
		rec, err := s.pdfOCRRecognizer(ctx, language)
		if err != nil {
			return nil, err
		}
		value, err := recognize(ctx, language, rec)
		return func() error { d.textSignal().Set(value); return nil }, err
	})
}

func (s *Shell) runPDFOCRJob(d *pdfPictureOCR, run func(context.Context, string) (func() error, error)) {
	ctx, cancel := context.WithCancel(context.Background())
	{
		var nextCancel context.CancelFunc
		var nextBusy bool
		var nextText string
		var nextErr string
		nextCancel, nextBusy, nextText, nextErr = cancel, true, "", ""
		d.cancel = nextCancel
		d.busy = nextBusy
		d.textSignal().Set(nextText)
		d.err = nextErr
	}
	language := d.languageSignal().Peek()
	work := func() {
		apply, err := run(ctx, language)
		finish := func() {
			defer cancel()
			d.busy, d.cancel = false, nil
			if !d.open || ctx.Err() != nil {
				return
			}
			if err == nil {
				err = apply()
			}
			if err != nil {
				d.err = err.Error()
			}
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
}

func (s *Shell) runPDFRegionOCR(v *pdfDocument, d *pdfPictureOCR) {
	page, area := d.page, d.region
	s.startPDFOCR(d, func(ctx context.Context, language string, rec ocr.Recognizer) (string, error) {
		var im image.Image
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			im, err = ocr.RenderRegion(ctx, doc, page, area)
			return err
		})
		if err != nil {
			return "", err
		}
		return ocr.RecognizePicture(ctx, im, rec, language)
	})
}

func (s *Shell) runPDFSearchable(v *pdfDocument, d *pdfPictureOCR) {
	revision := v.Session.Rev()
	s.runPDFOCRJob(d, func(ctx context.Context, language string) (func() error, error) {
		rec, err := s.pdfOCRRecognizer(ctx, language)
		if err != nil {
			return nil, err
		}
		var copy engine.Doc
		err = v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			copy, err = engine.CopyDocument(ctx, doc)
			return err
		})
		if err != nil {
			return nil, err
		}
		defer copy.Close()
		data, err := ocr.RecognizePDF(ctx, copy, rec, ocr.Options{Language: language, SkipText: true})
		return func() error {
			if v.Session.Rev() != revision {
				return i18n.Error("pdf.parity.ocrDocumentChanged")
			}
			err := v.Session.Rewrite(ctx, false, func(context.Context, engine.Doc) ([]byte, error) { return data, nil })
			if err != nil {
				return err
			}
			s.applyPDFPageOp(v, nil)
			d.open = false
			widget.Toast(i18n.T("pdf.parity.searchable"))
			return nil
		}, err
	})
}

func (s *Shell) finishPDFOCRSelection(v *pdfDocument, g *pdfGesture) bool {
	if g.tool != "ocrRegion" {
		return false
	}
	r := pdfRect(g.start, g.end)
	w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
	r.Min.X, r.Min.Y = max(0, r.Min.X), max(0, r.Min.Y)
	r.Max.X, r.Max.Y = min(w, r.Max.X), min(h, r.Max.Y)
	if r.Max.X-r.Min.X >= 4 && r.Max.Y-r.Min.Y >= 4 {
		d := &v.pictureOCR
		{
			var nextOpen bool
			var nextPage int
			var nextRegion engine.Rect
			var nextText string
			var nextErr string
			nextOpen, nextPage, nextRegion, nextText, nextErr = true, g.page, r, "", ""
			d.open = nextOpen
			d.page = nextPage
			d.region = nextRegion
			d.textSignal().Set(nextText)
			d.err = nextErr
		}
		s.setPDFTool(v, "select")
		s.runPDFRegionOCR(v, d)
	}
	return true
}
