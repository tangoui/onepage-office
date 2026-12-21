package shell

import (
	"context"
	"fmt"
	"io"
	"onepage-office/internal/ui/widget"
	"os"
	"path/filepath"

	"github.com/tangoui/tango/service/paths"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/appinfo"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
)

func pdfOCRModels() (ocr.Models, error) {
	dir := os.Getenv("ONEPAGE_DATA_DIR")
	if dir == "" {
		var err error
		dir, err = paths.Data(appinfo.ID)
		if err != nil {
			return ocr.Models{}, err
		}
	}
	return ocr.NewModels(filepath.Join(dir, "ocr")), nil
}

func ocrPDFTool(ctx context.Context, job pdfToolJob) (pdfToolResult, error) {
	models, err := pdfOCRModels()
	if err != nil {
		return pdfToolResult{}, err
	}
	rec := ocr.Tesseract{Models: models}
	if err := rec.Models.Fetch(ctx, job.language, func(code string, received, total int64) {
		if job.progress != nil {
			if total > 0 {
				job.progress(fmt.Sprintf(i18n.T("pdf.ocr.downloadingOcrLanguagePack"), code, received*100/total))
			} else {
				job.progress(fmt.Sprintf(i18n.T("pdf.ocr.downloadingOcrLanguagePack2"), code, formatPDFBytes(received)))
			}
		}
	}); err != nil {
		return pdfToolResult{}, err
	}
	e, err := compiledPDFEngine()
	if err != nil {
		return pdfToolResult{}, err
	}
	f := job.files[0]
	doc, err := e.Open(ctx, f.path, f.password)
	if err != nil {
		return pdfToolResult{}, err
	}
	defer doc.Close()
	data, err := ocr.RecognizePDF(ctx, doc, rec, ocr.Options{
		Language: job.language, SkipText: true, Progress: func(page, total int) {
			if job.progress != nil {
				job.progress(fmt.Sprintf(i18n.T("pdf.ocr.recognizingPage"), page, total))
			}
		},
	})
	if err != nil {
		return pdfToolResult{}, err
	}
	if err := atomicfile.Write(ctx, job.out, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return pdfToolResult{}, err
	}
	return pdfToolResult{paths: []string{job.out}}, nil
}

func (s *Shell) drawPDFOCRLanguages(c *ui.Context, t *pdfToolView) {
	p := s.palette()
	ui.Row(c, func() {
		for _, model := range []struct{ code, name, note string }{
			{"chi_sim+eng", i18n.T("pdf.ocr.simplifiedChineseEnglish"), i18n.T("pdf.ocr.recognizeMixedChineseAndEnglishText")},
			{"chi_tra+eng", i18n.T("pdf.ocr.traditionalChineseEnglish"), i18n.T("pdf.ocr.forDocumentsFromHongKongAndTaiwan")},
			{"eng", i18n.T("pdf.ocr.englishOnly"), i18n.T("pdf.ocr.fastest")},
		} {
			card := ui.Column(c, func() {
				label(c, model.name, 13, p.Ink).Strong()
				ui.Text(c, model.note).Color(p.Ink3).Size(12)
			}, layout.Grow(1), layout.Basis(0), layout.Pad(12), layout.Gap(4)).Bg(p.Panel).Border(1, p.Line).Radius(7)
			if model.code == t.language {
				card.Border(1, p.PDF).A11yState(a11y.Selected)
			}
			if buttonHit(c, card, model.name, t.busy, p.Hover).Clicked {
				t.language = model.code
				widget.Changed(c)
			}
		}
	}, layout.PadVH(12, 14), layout.Gap(8))
}

func (s *Shell) scanPDFForConversion(ctx context.Context, doc engine.Doc, pages []int, progress func(string)) (engine.Doc, error) {
	if len(pages) == 0 {
		pages = make([]int, doc.PageCount())
		for i := range pages {
			pages[i] = i
		}
	}
	var scans []int
	for _, p := range pages {
		page, err := doc.Text(ctx, p)
		if err != nil {
			return nil, err
		}
		hasText := false
		for _, r := range page.Runes {
			if r > ' ' {
				hasText = true
				break
			}
		}
		if !hasText {
			scans = append(scans, p)
		}
	}
	if len(scans) == 0 {
		return nil, nil
	}
	models, err := pdfOCRModels()
	if err != nil {
		return nil, err
	}
	const language = "chi_sim+eng"
	if err := models.Fetch(ctx, language, func(code string, received, total int64) {
		if total > 0 {
			progress(fmt.Sprintf(i18n.T("pdf.ocr.downloadingOcrLanguagePack"), code, received*100/total))
		}
	}); err != nil {
		return nil, err
	}
	data, err := ocr.RecognizePDF(ctx, doc, ocr.Tesseract{Models: models}, ocr.Options{
		Language: language, Pages: scans,
		Progress: func(page, total int) { progress(fmt.Sprintf(i18n.T("pdf.ocr.recognizingScannedPage"), page, total)) },
	})
	if err != nil {
		return nil, err
	}
	return engine.OpenDerived(ctx, doc, data)
}
