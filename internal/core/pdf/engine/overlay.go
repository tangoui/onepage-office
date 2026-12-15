package engine

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

type TextOverlay struct {
	Text   string
	Bounds Rect
}

// AddTextLayer appends invisible, searchable runs in displayed PDF coordinates.
func AddTextLayer(ctx context.Context, doc Doc, pages map[int][]TextOverlay) ([]byte, error) {
	var content strings.Builder
	for p, lines := range pages {
		if p < 0 || p >= doc.PageCount() {
			return nil, ErrPage
		}
		for _, line := range lines {
			content.WriteString(cleanOverlayText(line.Text))
		}
	}
	return withEditableCopy(ctx, doc, func(d *pdfDoc) error {
		if content.Len() == 0 {
			return nil
		}
		font, err := d.loadFallbackFont(content.String())
		if err != nil {
			return err
		}
		defer d.worker.FPDFFont_Close(&requests.FPDFFont_Close{Font: font})
		for i := range d.count {
			if err := ctx.Err(); err != nil {
				return err
			}
			lines := pages[i]
			if len(lines) == 0 {
				continue
			}
			g, err := d.geometry(i)
			if err != nil {
				return err
			}
			p := d.page(i)
			for _, line := range lines {
				if err := ctx.Err(); err != nil {
					return err
				}
				if value := cleanOverlayText(line.Text); value != "" {
					if err := d.appendTextRun(p, g, font, value, line.Bounds, enums.FPDF_TEXTRENDERMODE_INVISIBLE); err != nil {
						return err
					}
				}
			}
			if _, err := d.worker.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: p}); err != nil {
				return err
			}
		}
		return nil
	})
}

func cleanOverlayText(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFFFC' }), " ")
}

func (d *pdfDoc) appendTextRun(page requests.Page, g pageGeometry, font references.FPDF_FONT, value string, bounds Rect, mode enums.FPDF_TEXT_RENDERMODE) error {
	if bounds.empty() {
		return errors.New("pdf: invalid text overlay bounds")
	}
	height := bounds.Max.Y - bounds.Min.Y
	text, err := d.worker.FPDFPageObj_CreateTextObj(&requests.FPDFPageObj_CreateTextObj{Document: d.ref, Font: font, FontSize: float32(height)})
	if err != nil {
		return err
	}
	obj := text.PageObject
	inserted := false
	defer func() {
		if !inserted {
			d.worker.FPDFPageObj_Destroy(&requests.FPDFPageObj_Destroy{PageObject: obj})
		}
	}()
	if _, err := d.worker.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: obj, Text: value}); err != nil {
		return err
	}
	b, err := d.worker.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: obj})
	if err != nil {
		return err
	}
	w := (bounds.Max.X - bounds.Min.X) / max(1, float64(b.Right-b.Left))
	if mode == enums.FPDF_TEXTRENDERMODE_FILL {
		w = min(1, w)
	}
	x, y := bounds.Min.X, bounds.Max.Y-height*.18
	base, u, v := g.toPDF(Point{x, y}), g.toPDF(Point{x + w, y}), g.toPDF(Point{x, y - 1})
	if _, err := d.worker.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{
		PageObject: obj, Transform: structs.FPDF_FS_MATRIX{A: float32(u.X - base.X), B: float32(u.Y - base.Y),
			C: float32(v.X - base.X), D: float32(v.Y - base.Y), E: float32(base.X), F: float32(base.Y)},
	}); err != nil {
		return err
	}
	if _, err := d.worker.FPDFTextObj_SetTextRenderMode(&requests.FPDFTextObj_SetTextRenderMode{
		PageObject: obj, TextRenderMode: mode,
	}); err != nil {
		return err
	}
	_, err = d.worker.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: obj})
	inserted = err == nil
	return err
}

// OpenDerived opens a written document with the credentials of its source.
func OpenDerived(ctx context.Context, source Doc, data []byte) (Doc, error) {
	d, ok := source.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: PDFium source required")
	}
	return d.engine.OpenBytes(ctx, data, d.password)
}

// CopyDocument opens an independent copy of the working PDF for long jobs.
func CopyDocument(ctx context.Context, source Doc) (Doc, error) {
	open, err := SnapshotDocument(source)
	if err != nil {
		return nil, err
	}
	return open(ctx, nil)
}

// SnapshotDocument captures the current PDF source and credentials. The
// returned opener is independent of the source document's lifetime.
func SnapshotDocument(source Doc) (func(context.Context, Engine) (Doc, error), error) {
	d, ok := source.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: PDFium source required")
	}
	e, data, password := d.engine, d.source, d.password
	return func(ctx context.Context, target Engine) (Doc, error) {
		if target == nil {
			target = e
		}
		return target.OpenBytes(ctx, data, password)
	}, nil
}
