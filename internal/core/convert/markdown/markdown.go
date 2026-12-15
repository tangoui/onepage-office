// Package markdown converts local OnePage Office document formats to Markdown.
package markdown

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/sheet"
)

type Options struct {
	IncludeAnnots, PageMarkers bool
	PlainTables, OmitImages    bool
}

var pdfEngine = sync.OnceValues(func() (engine.Engine, error) { return engine.New(engine.Options{Instances: 1}) })

func Convert(ctx context.Context, path string, opt Options) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	k, _ := kind.FromPath(path)
	switch k {
	case kind.PDF:
		e, err := pdfEngine()
		if err != nil {
			return "", err
		}
		d, err := e.Open(ctx, path, "")
		if err != nil {
			return "", err
		}
		defer d.Close()
		return PDF(ctx, d, opt)
	case kind.XLS:
		return workbook(ctx, path, opt)
	case kind.DOC:
		return word(ctx, path, opt)
	case kind.PPT:
		return presentation(ctx, path, opt)
	default:
		return "", errors.New("暂不支持此格式")
	}
}

func PDF(ctx context.Context, doc engine.Doc, opt Options) (string, error) {
	var out strings.Builder
	for i := range doc.PageCount() {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		page, err := doc.Text(ctx, i)
		if err != nil {
			return "", err
		}
		if opt.PageMarkers {
			fmt.Fprintf(&out, "<!-- 第 %d 页 -->\n\n", i+1)
		}
		_, y := doc.PageSize(i)
		writePDFText(&out, page, doc.PageRotation(i), y)
		if opt.IncludeAnnots {
			items, err := doc.Annotations(ctx, i)
			if err != nil {
				return "", err
			}
			for _, a := range items {
				value := strings.TrimSpace(strings.Join([]string{a.Contents, a.Comment}, "\n"))
				if value == "" {
					continue
				}
				author := strings.TrimSpace(a.Author)
				if author != "" {
					author = " · " + author
				}
				quote(&out, "批注"+author+"："+value)
			}
		}
	}
	return finish(&out), ctx.Err()
}

type pdfLine struct {
	text               string
	start, end, height float64
}

func writePDFText(out *strings.Builder, page engine.PageText, rotation int, height float64) {
	var lines []pdfLine
	for first := 0; first < len(page.Runes); {
		end := first
		for end < len(page.Runes) && page.Runes[end] != '\n' {
			end++
		}
		value := strings.TrimSpace(string(page.Runes[first:end]))
		if value != "" {
			line := pdfLine{text: value, start: math.Inf(1), end: math.Inf(-1)}
			for _, r := range page.Boxes[first:min(end, len(page.Boxes))] {
				if r.Max.X <= r.Min.X || r.Max.Y <= r.Min.Y {
					continue
				}
				a, b := r.Min.Y, r.Max.Y
				if rotation == 90 || rotation == 270 {
					a, b = r.Min.X, r.Max.X
				}
				line.start = min(line.start, a)
				line.end = max(line.end, b)
			}
			if !math.IsInf(line.start, 0) {
				line.height = line.end - line.start
			}
			lines = append(lines, line)
		}
		first = end + 1
	}
	var sizes []float64
	for _, line := range lines {
		if line.height > 0 {
			sizes = append(sizes, line.height)
		}
	}
	slices.Sort(sizes)
	var normal float64
	if len(sizes) > 0 {
		normal = sizes[len(sizes)/2]
	}
	for i, line := range lines {
		ratio := line.height / max(1, normal)
		if ratio > 1.55 && i == 0 && line.start < height*.3 {
			out.WriteString("# ")
		} else if ratio > 1.28 {
			out.WriteString("## ")
		}
		out.WriteString(escape(line.text))
		if i+1 == len(lines) {
			out.WriteString("\n\n")
			break
		}
		next := lines[i+1]
		gap := next.start - line.end
		if ratio > 1.28 || next.height > 1.28*normal || math.IsInf(gap, 0) || gap > normal*.9 || gap < -normal/2 {
			out.WriteString("\n\n")
		} else {
			left, right := []rune(line.text), []rune(next.text)
			if !unicode.Is(unicode.Han, left[len(left)-1]) || !unicode.Is(unicode.Han, right[0]) {
				out.WriteByte(' ')
			}
		}
	}
}

func workbook(ctx context.Context, path string, opt Options) (string, error) {
	w, err := sheet.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer w.Close()
	var out strings.Builder
	for _, s := range w.Sheets() {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprintf(&out, "## %s\n\n", escape(s.Name()))
		minRow, minCol, maxRow, maxCol := sheet.MaxRows, sheet.MaxCols, -1, -1
		s.Iter(sheet.Range{End: sheet.Ref{Row: sheet.MaxRows - 1, Col: sheet.MaxCols - 1}}, func(r, c int, _ sheet.Cell) bool {
			minRow, minCol, maxRow, maxCol = min(minRow, r), min(minCol, c), max(maxRow, r), max(maxCol, c)
			return ctx.Err() == nil
		})
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if maxRow < 0 {
			continue
		}
		if err := writeSheetRange(ctx, &out, s, minRow, minCol, maxRow, maxCol, opt); err != nil {
			return "", err
		}
	}
	return finish(&out), nil
}

// WorkbookRange converts a selected rectangle from one worksheet.
func WorkbookRange(ctx context.Context, path, worksheet string, region sheet.Range, opt Options) (string, error) {
	w, err := sheet.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer w.Close()
	ws := w.Sheet(worksheet)
	if ws == nil || !region.Start.Valid() || !region.End.Valid() {
		return "", errors.New("invalid worksheet selection")
	}
	top, left, bottom, right := region.Limits()
	var out strings.Builder
	fmt.Fprintf(&out, "## %s (%s:%s)\n\n", escape(ws.Name()), sheet.FormatRef(region.Start), sheet.FormatRef(region.End))
	if err := writeSheetRange(ctx, &out, ws, top, left, bottom, right, opt); err != nil {
		return "", err
	}
	return finish(&out), nil
}

func writeSheetRange(ctx context.Context, out *strings.Builder, s *sheet.Sheet, top, left, bottom, right int, opt Options) error {
	rows := bottom - top + 1
	for r := top; r < top+min(1000, rows); r++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		values := make([]string, right-left+1)
		for c := left; c <= right; c++ {
			values[c-left] = cellValue(s.Cell(r, c))
		}
		writeRow(out, values, opt.PlainTables)
		if r == top && !opt.PlainTables {
			writeDivider(out, len(values))
		}
	}
	out.WriteByte('\n')
	if rows > 1000 {
		fmt.Fprintf(out, "> 已截断 %d 行。\n\n", rows-1000)
	}
	return nil
}

func cellValue(c sheet.Cell) string {
	switch c.Value.Kind {
	case sheet.Number:
		return strconv.FormatFloat(c.Value.Num, 'g', -1, 64)
	case sheet.String, sheet.Error:
		return escape(c.Value.Str)
	case sheet.Bool:
		if c.Value.Bool {
			return "TRUE"
		}
		return "FALSE"
	default:
		if c.Formula != "" {
			return "=" + escape(c.Formula)
		}
		return ""
	}
}

func word(ctx context.Context, path string, opt Options) (string, error) {
	d, err := docx.Open(ctx, path)
	if err != nil {
		return "", err
	}
	return Word(ctx, d, opt)
}

// Word converts the current in-memory document, including unsaved edits.
func Word(ctx context.Context, d *docx.Document, opt Options) (string, error) {
	var out strings.Builder
	if err := writeWordBlocks(ctx, &out, d, d.Body, opt); err != nil {
		return "", err
	}
	if opt.IncludeAnnots {
		for _, comment := range d.Comments {
			quote(&out, comment.Author+"："+comment.Text)
		}
	}
	return finish(&out), nil
}

// WordSections converts body blocks and groups their Markdown at headings or
// explicit page breaks. Each section is rendered with the same converter as Word.
func WordSections(ctx context.Context, d *docx.Document, opt Options) ([]string, error) {
	var sections []string
	var out strings.Builder
	flush := func() {
		if source := strings.TrimSpace(out.String()); source != "" {
			sections = append(sections, source)
		}
		out.Reset()
	}
	for i, block := range d.Body {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p, ok := block.(*docx.Paragraph); ok {
			if p.Props.PageBreakBefore || wordHeadingRank(p) > 0 {
				flush()
			}
			for j, inlines := range wordPageFragments(p.Inlines) {
				if j > 0 {
					flush()
				}
				writeWordParagraph(&out, d, p, inlines, opt)
			}
		} else if err := writeWordBlocks(ctx, &out, d, d.Body[i:i+1], opt); err != nil {
			return nil, err
		}
	}
	flush()
	return sections, nil
}

// The Markdown renderer already unwraps fields, hyperlinks and insertions.
func wordPageFragments(inlines []docx.Inline) [][]docx.Inline {
	fragments := [][]docx.Inline{nil}
	add := func(inline docx.Inline) {
		i := len(fragments) - 1
		fragments[i] = append(fragments[i], inline)
	}
	var walk func([]docx.Inline)
	walk = func(items []docx.Inline) {
		for _, item := range items {
			switch v := item.(type) {
			case *docx.Run:
				if len(v.BreakTypes) == 0 {
					add(v)
					continue
				}
				text := []rune(v.VisibleText())
				start := 0
				for offset, r := range text {
					if r != '\n' || v.BreakTypes[offset] != "page" {
						continue
					}
					if offset > start {
						add(docx.RunSlice(v, start, offset, false))
					}
					fragments = append(fragments, nil)
					start = offset + 1
				}
				if start == 0 {
					add(v)
				} else if start < len(text) {
					add(docx.RunSlice(v, start, len(text), false))
				}
			case *docx.Ins:
				walk(v.Inlines)
			case *docx.Hyperlink:
				walk(v.Inlines)
			case *docx.Field:
				walk(v.Inlines)
			default:
				add(item)
			}
		}
	}
	walk(inlines)
	return fragments
}

func wordHeadingRank(p *docx.Paragraph) int {
	style := strings.ToLower(p.Props.StyleID)
	if style == "title" {
		return 1
	}
	if level, ok := strings.CutPrefix(style, "heading"); ok {
		rank, _ := strconv.Atoi(level)
		return rank
	}
	return 0
}

func writeWordBlocks(ctx context.Context, out *strings.Builder, d *docx.Document, blocks []docx.Block, opt Options) error {
	for _, b := range blocks {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch b := b.(type) {
		case *docx.Paragraph:
			writeWordParagraph(out, d, b, b.Inlines, opt)
		case *docx.Table:
			var rows [][]string
			for _, row := range b.Rows {
				var fields []string
				for _, cell := range row.Cells {
					var text strings.Builder
					if err := writeWordBlocks(ctx, &text, d, cell.Blocks, opt); err != nil {
						return err
					}
					fields = append(fields, strings.TrimSpace(text.String()))
					for j := 1; j < cell.GridSpan; j++ {
						fields = append(fields, "")
					}
				}
				rows = append(rows, fields)
			}
			writeTable(out, rows, opt.PlainTables)
		case *docx.SDT:
			if err := writeWordBlocks(ctx, out, d, b.Blocks, opt); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeWordParagraph(out *strings.Builder, d *docx.Document, b *docx.Paragraph, inlines []docx.Inline, opt Options) {
	text := strings.TrimSpace(wordInlines(inlines, opt))
	if text == "" {
		return
	}
	if rank := wordHeadingRank(b); rank > 0 {
		fmt.Fprintf(out, "%s %s\n\n", strings.Repeat("#", min(rank, 6)), text)
	} else if b.Props.NumID > 0 {
		prefix := "- "
		if n := d.Numbering.Level(b.Props.NumID, b.Props.NumLevel); n.Format != "bullet" && n.Format != "" {
			prefix = "1. "
		}
		fmt.Fprintf(out, "%s%s%s\n", strings.Repeat("  ", min(8, max(0, b.Props.NumLevel))), prefix, text)
	} else {
		fmt.Fprintln(out, text+"\n")
	}
}

func wordInlines(items []docx.Inline, opt Options) string {
	var out strings.Builder
	for _, it := range items {
		switch it := it.(type) {
		case *docx.Run:
			if it.Tab {
				out.WriteByte(' ')
			}
			if it.Break {
				out.WriteString("  \n")
			}
			if it.Text == "" {
				continue
			}
			text := escape(it.Text)
			marker := ""
			if it.Props.Bold {
				marker = "**"
			}
			if it.Props.Italic {
				marker += "*"
			}
			if marker != "" && strings.TrimSpace(text) != "" {
				clean := strings.TrimSpace(text)
				at := strings.Index(text, clean)
				text = text[:at] + marker + clean + marker + text[at+len(clean):]
			}
			out.WriteString(text)
		case *docx.Image:
			if !opt.OmitImages {
				out.WriteString("![图片](" + it.RelID + ")")
			}
		case *docx.Hyperlink:
			out.WriteString(wordInlines(it.Inlines, opt))
		case *docx.Field:
			out.WriteString(wordInlines(it.Inlines, opt))
		case *docx.Ins:
			out.WriteString(wordInlines(it.Inlines, opt))
		}
	}
	return out.String()
}

func presentation(ctx context.Context, path string, opt Options) (string, error) {
	p, err := pptx.Open(ctx, path)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for i, slide := range p.Slides {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprintf(&out, "## 幻灯片 %d\n\n", i+1)
		writeShapes(&out, slide.Shapes, opt)
		if slide.Notes != "" {
			quote(&out, slide.Notes)
		}
	}
	return finish(&out), nil
}

func writeShapes(out *strings.Builder, shapes []pptx.Shape, opt Options) {
	for _, shape := range shapes {
		switch shape := shape.(type) {
		case *pptx.SpShape:
			if s := strings.TrimSpace(shape.Text.PlainText()); s != "" {
				out.WriteString(escape(s) + "\n\n")
			}
		case *pptx.Group:
			writeShapes(out, shape.Shapes, opt)
		case *pptx.Pic:
			if !opt.OmitImages {
				out.WriteString("![图片](" + shape.RelID + ")\n\n")
			}
		case *pptx.GraphicFrame:
			if shape.Table != nil {
				var rows [][]string
				for _, row := range shape.Table.Rows {
					var cells []string
					for _, cell := range row.Cells {
						cells = append(cells, escape(cell.Text.PlainText()))
					}
					rows = append(rows, cells)
				}
				writeTable(out, rows, opt.PlainTables)
			} else if shape.RelID != "" && !opt.OmitImages {
				out.WriteString("[图表：" + escape(shape.Name) + "]\n\n")
			}
		}
	}
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `<`, `&lt;`, `>`, `&gt;`, ` `+"`", " "+"\\`").Replace(s)
}
func quote(out *strings.Builder, s string) {
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		fmt.Fprintf(out, "> %s\n", escape(line))
	}
	out.WriteByte('\n')
}
func finish(out *strings.Builder) string {
	str := strings.TrimSpace(out.String())
	if str == "" {
		return ""
	}
	return str + "\n"
}
func writeDivider(out *strings.Builder, n int) {
	out.WriteByte('|')
	out.WriteString(strings.Repeat(" --- |", n))
	out.WriteByte('\n')
}
func writeRow(out *strings.Builder, row []string, plain bool) {
	if plain {
		fmt.Fprintln(out, strings.Join(row, "\t"))
		return
	}
	out.WriteString("| ")
	for i, cell := range row {
		if i > 0 {
			out.WriteString(" | ")
		}
		out.WriteString(strings.NewReplacer("|", `\|`, "\r", "", "\n", "<br>").Replace(cell))
	}
	out.WriteString(" |\n")
}
func writeTable(out *strings.Builder, rows [][]string, plain bool) {
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	for i, row := range rows {
		writeRow(out, append(row, make([]string, cols-len(row))...), plain)
		if i == 0 && !plain {
			writeDivider(out, cols)
		}
	}
	out.WriteByte('\n')
}
