package engine

import (
	"context"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/requests"
)

// PageString extracts text without computing glyph positions.
func PageString(ctx context.Context, doc Doc, page int) (string, error) {
	d, ok := doc.(*pdfDoc)
	if !ok {
		text, err := doc.Text(ctx, page)
		return string(text.Runes), err
	}
	release, err := d.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	if err := d.validatePage(page); err != nil {
		return "", err
	}
	t, err := d.worker.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: d.page(page)})
	if err != nil {
		return "", err
	}
	defer d.worker.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage})
	count, err := d.worker.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: t.TextPage})
	if err != nil || count.Count == 0 {
		return "", err
	}
	text, err := d.worker.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: t.TextPage, Count: count.Count})
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(text.Text, "\r", ""), ctx.Err()
}

func (d *pdfDoc) Text(ctx context.Context, i int) (PageText, error) {
	release, err := d.acquire(ctx)
	if err != nil {
		return PageText{}, err
	}
	defer release()
	g, err := d.geometry(i)
	if err != nil {
		return PageText{}, err
	}
	t, err := d.worker.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: d.page(i)})
	if err != nil {
		return PageText{}, err
	}
	defer d.worker.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: t.TextPage})
	count, err := d.worker.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: t.TextPage})
	if err != nil {
		return PageText{}, err
	}
	out := PageText{rotation: g.rotation}
	for j := range count.Count {
		if err := ctx.Err(); err != nil {
			return PageText{}, err
		}
		result, err := d.worker.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: t.TextPage, Index: j})
		if err != nil {
			return PageText{}, err
		}
		r := rune(result.Unicode)
		if r == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		// PDFium generates CRLF between lines. Publish one newline and one box.
		if r == '\r' {
			continue
		}
		var box Rect
		if r != '\n' {
			if b, err := d.worker.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: t.TextPage, Index: j}); err == nil {
				box = normalizedRect(g.fromPDF(b.Left, b.Bottom), g.fromPDF(b.Right, b.Top))
			}
		}
		out.Runes = append(out.Runes, r)
		out.Boxes = append(out.Boxes, box)
	}
	return out, ctx.Err()
}

func normalizedRect(a, b Point) Rect {
	return Rect{Point{min(a.X, b.X), min(a.Y, b.Y)}, Point{max(a.X, b.X), max(a.Y, b.Y)}}
}

func (r Rect) empty() bool {
	return r.Max.X <= r.Min.X || r.Max.Y <= r.Min.Y
}

// RangeAt returns a half-open range covering the glyphs nearest the two points.
// If the page has no positioned glyphs, it returns (0, 0).
func (p PageText) RangeAt(a, b Point) (start, end int) {
	nearest := func(pnt Point) int {
		best, index := math.Inf(1), -1
		for i, box := range p.Boxes[:min(len(p.Boxes), len(p.Runes))] {
			if box.empty() {
				continue
			}
			dx := max(box.Min.X-pnt.X, pnt.X-box.Max.X, 0)
			dy := max(box.Min.Y-pnt.Y, pnt.Y-box.Max.Y, 0)
			dist := dx*dx + dy*dy
			if dist < best {
				best, index = dist, i
			}
		}
		return index
	}
	i, j := nearest(a), nearest(b)
	if i < 0 || j < 0 {
		return 0, 0
	}
	return min(i, j), max(i, j) + 1
}

// Rects returns the selection bounds grouped by line.
func (p PageText) Rects(start, end int) []Rect {
	var rects []Rect
	end = min(end, len(p.Runes), len(p.Boxes))
	newLine := true
	for i := max(0, start); i < end; i++ {
		if p.Runes[i] == '\n' {
			newLine = true
			continue
		}
		box := p.Boxes[i]
		if box.empty() {
			continue
		}
		if !newLine {
			last := &rects[len(rects)-1]
			if shareLine(*last, box, p.rotation) {
				last.Min = Point{min(last.Min.X, box.Min.X), min(last.Min.Y, box.Min.Y)}
				last.Max = Point{max(last.Max.X, box.Max.X), max(last.Max.Y, box.Max.Y)}
				continue
			}
		}
		rects = append(rects, box)
		newLine = false
	}
	return rects
}

func shareLine(a, b Rect, rotation int) bool {
	if rotation == 90 || rotation == 270 {
		return min(a.Max.X, b.Max.X) > max(a.Min.X, b.Min.X)
	}
	return min(a.Max.Y, b.Max.Y) > max(a.Min.Y, b.Min.Y)
}

func (d *pdfDoc) Search(ctx context.Context, q string, opt SearchOpt) ([]Hit, error) {
	return SearchPages(ctx, d.count, d.Text, q, opt)
}

// SearchPages matches Unicode text with the same options across page formats.
func SearchPages(ctx context.Context, count int, text func(context.Context, int) (PageText, error), q string, opt SearchOpt) ([]Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := []rune(q)
	if len(query) == 0 {
		return nil, nil
	}
	var results []Hit
	for page := range count {
		p, err := text(ctx, page)
		if err != nil {
			return nil, err
		}
		for i := 0; i+len(query) <= len(p.Runes); i++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			end := i + len(query)
			if !matches(p.Runes[i:end], query, opt.MatchCase) {
				continue
			}
			if opt.WholeWord && ((i > 0 && wordRune(p.Runes[i-1])) ||
				(end < len(p.Runes) && wordRune(p.Runes[end]))) {
				continue
			}
			results = append(results, Hit{Page: page, Start: i, End: end, Rects: p.Rects(i, end)})
		}
	}
	return results, ctx.Err()
}

func matches(text, query []rune, matchCase bool) bool {
	for i, a := range text {
		b := query[i]
		if a == b {
			continue
		}
		if matchCase {
			return false
		}
		fold := unicode.SimpleFold(a)
		for fold != a && fold != b {
			fold = unicode.SimpleFold(fold)
		}
		if fold != b {
			return false
		}
	}
	return true
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}
