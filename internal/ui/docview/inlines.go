package docview

import (
	"slices"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
)

func inlineSize(item docx.Inline) int {
	switch v := item.(type) {
	case *docx.Run:
		return utf8.RuneCountInString(v.VisibleText())
	case *docx.Equation:
		return utf8.RuneCountInString(v.Text)
	case *docx.Ins:
		return inlinesSize(v.Inlines)
	case *docx.Hyperlink:
		return inlinesSize(v.Inlines)
	case *docx.Field:
		return inlinesSize(v.Inlines)
	case *docx.Image, *docx.TextBox, *docx.FootnoteRef, *docx.Attachment, *docx.WordArt:
		return 1
	default:
		return 0
	}
}

func inlinesSize(inlines []docx.Inline) int {
	n := 0
	for _, item := range inlines {
		n += inlineSize(item)
	}
	return n
}

func splitInlines(inlines []docx.Inline, at int) (head, tail []docx.Inline) {
	head = make([]docx.Inline, 0, len(inlines))
	tail = make([]docx.Inline, 0, len(inlines))
	pos := 0
	for _, item := range inlines {
		n := inlineSize(item)
		switch {
		case n == 0 && keepLeft(item) && pos == at:
			head = append(head, item)
		case pos >= at:
			tail = append(tail, item)
		case pos+n <= at:
			head = append(head, item)
		default:
			if _, readOnly := item.(*docx.Equation); readOnly {
				if (at-pos)*2 >= n {
					head = append(head, item)
				} else {
					tail = append(tail, item)
				}
			} else {
				left, right := splitInline(item, at-pos, n)
				head = append(head, left)
				tail = append(tail, right)
			}
		}
		pos += n
	}
	return
}

func keepLeft(item docx.Inline) bool {
	if marker, ok := item.(*docx.CommentRange); ok {
		return marker.Kind != "start"
	}
	if field, ok := item.(*docx.Field); ok && field.Kind == "simple" {
		return docx.IndexEntry(field.Instruction) != ""
	}
	return false
}

func splitInline(item docx.Inline, at, n int) (docx.Inline, docx.Inline) {
	switch v := item.(type) {
	case *docx.Run:
		return docx.RunSlice(v, 0, at, true), docx.RunSlice(v, at, n, false)
	case *docx.Ins:
		left, right := *v, *v
		left.Inlines, right.Inlines = splitInlines(v.Inlines, at)
		return &left, &right
	case *docx.Hyperlink:
		left, right := *v, *v
		left.Inlines, right.Inlines = splitInlines(v.Inlines, at)
		return &left, &right
	case *docx.Field:
		left, right := *v, *v
		left.Inlines, right.Inlines = splitInlines(v.Inlines, at)
		return &left, &right
	default:
		panic("cannot split inline without text")
	}
}

func styleAt(inlines []docx.Inline, offset int) docx.RunProps {
	var style docx.RunProps
	for _, item := range inlines {
		size := inlineSize(item)
		switch v := item.(type) {
		case *docx.Run:
			style = v.Props
		case *docx.Ins:
			style = styleAt(v.Inlines, min(offset, size))
		case *docx.Hyperlink:
			style = styleAt(v.Inlines, min(offset, size))
		case *docx.Field:
			style = styleAt(v.Inlines, min(offset, size))
		}
		if size > 0 && offset <= size {
			return style
		}
		offset -= size
	}
	return style
}

func replaceInlineText(inlines []docx.Inline, start, end int, s string, style *docx.RunProps, underline string) []docx.Inline {
	pos := 0
	for i, item := range inlines {
		n := inlineSize(item)
		if run, ok := item.(*docx.Run); ok && pos <= start && end <= pos+n && style == nil && underline == "" {
			out := slices.Clone(inlines)
			out[i] = docx.ReplaceRunText(run, start-pos, end-pos, s)
			return out
		}
		pos += n
	}
	head, rest := splitInlines(inlines, start)
	removed, tail := splitInlines(rest, end-start)
	for _, item := range removed {
		if inlineSize(item) == 0 {
			head = append(head, item)
		}
	}
	if s != "" {
		p := styleAt(inlines, start)
		if style != nil {
			p = *style
		}
		if underline != "" {
			p.Underline = underline
		}
		head = append(head, &docx.Run{Text: s, Props: p})
	}
	return append(head, tail...)
}
