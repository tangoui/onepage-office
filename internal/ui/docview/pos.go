// Package docview maintains the selection, editing history and viewport model
// of an editable Word document.
package docview

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/go-text/typesetting/segmenter"

	"onepage-office/internal/core/ooxml/docx"
)

type Pos struct {
	Path   []int
	Offset int
}

func Compare(a, b Pos) int {
	if c := slices.Compare(a.Path, b.Path); c != 0 {
		return c
	}
	if a.Offset < b.Offset {
		return -1
	}
	if a.Offset > b.Offset {
		return 1
	}
	return 0
}

type Selection struct {
	Anchor, Focus Pos
}

func (s Selection) Ordered() (Pos, Pos) {
	if Compare(s.Anchor, s.Focus) > 0 {
		return s.Focus, s.Anchor
	}
	return s.Anchor, s.Focus
}
func (s Selection) Empty() bool { return Compare(s.Anchor, s.Focus) == 0 }

type Movement uint8

const (
	Left Movement = iota
	Right
	Up
	Down
	WordLeft
	WordRight
	ParaStart
	ParaEnd
	LineStart
	LineEnd
	DocStart
	DocEnd
	PageUp
	PageDown
)

type paragraphRef struct {
	pos Pos
	p   *docx.Paragraph
}

func paragraphs(blocks []docx.Block, parent []int, result *[]paragraphRef) {
	for i, b := range blocks {
		path := append(slices.Clone(parent), i)
		switch node := b.(type) {
		case *docx.Paragraph:
			*result = append(*result, paragraphRef{Pos{Path: path}, node})
		case *docx.SDT:
			paragraphs(node.Blocks, path, result)
		case *docx.Table:
			for r, row := range node.Rows {
				for c, cell := range row.Cells {
					paragraphs(cell.Blocks, append(slices.Clone(path), r, c), result)
				}
			}
		}
	}
}

func (e *Editor) Paragraph(pos Pos) *docx.Paragraph {
	i := e.positionIndex(pos)
	if i < len(e.paragraphs) && slices.Equal(e.paragraphs[i].pos.Path, pos.Path) {
		return e.paragraphs[i].p
	}
	return nil
}

func (e *Editor) positionIndex(pos Pos) int {
	return sort.Search(len(e.paragraphs), func(i int) bool {
		return slices.Compare(e.paragraphs[i].pos.Path, pos.Path) >= 0
	})
}

func (e *Editor) clamped(pos Pos) Pos {
	if len(e.paragraphs) == 0 {
		return Pos{}
	}
	i := min(len(e.paragraphs)-1, e.positionIndex(pos))
	return Pos{Path: e.paragraphs[i].pos.Path, Offset: min(max(0, pos.Offset), len(visible(e.paragraphs[i].p)))}
}

func (e *Editor) SetCaret(pos Pos, extend bool) {
	e.pendingStyle = nil
	e.groupTime = timeZero
	e.cancelComposition()
	e.setCaret(pos, extend)
	e.verticalMove = false
}

func (e *Editor) setCaret(pos Pos, extend bool) {
	pos = e.clamped(pos)
	e.Selection.Focus = pos
	if !extend {
		e.Selection.Anchor = pos
	}
}

func (e *Editor) SelectWord(pos Pos) {
	pos = e.clamped(pos)
	run := visible(e.Paragraph(pos))
	var seg segmenter.Segmenter
	seg.Init(run)
	it := seg.WordIterator()
	for it.Next() {
		word := it.Word()
		end := word.Offset + len(word.Text)
		if pos.Offset < end || pos.Offset == end && end == len(run) {
			e.SetCaret(Pos{pos.Path, word.Offset}, false)
			e.SetCaret(Pos{pos.Path, end}, true)
			return
		}
	}
	e.SetCaret(pos, false)
}

func (e *Editor) SelectParagraph(pos Pos) {
	pos = e.clamped(pos)
	e.SetCaret(Pos{pos.Path, 0}, false)
	e.SetCaret(Pos{pos.Path, len(visible(e.Paragraph(pos)))}, true)
}

func (e *Editor) SelectAll() {
	if n := len(e.paragraphs); n != 0 {
		e.SetCaret(e.paragraphs[0].pos, false)
		last := e.paragraphs[n-1]
		e.SetCaret(Pos{last.pos.Path, len(visible(last.p))}, true)
	}
}

func (e *Editor) SelectedText() string {
	return e.TextInRange(e.Selection)
}

// TextInRange returns the visible text within a valid editor range.
func (e *Editor) TextInRange(selection Selection) string {
	start, end := selection.Ordered()
	if Compare(start, end) == 0 {
		return ""
	}
	var out strings.Builder
	first, last := e.positionIndex(start), e.positionIndex(end)
	for i := first; i <= last && i < len(e.paragraphs); i++ {
		text := visible(e.paragraphs[i].p)
		if i != first {
			out.WriteByte('\n')
		} else {
			text = text[min(start.Offset, len(text)):]
		}
		if i == last {
			n := end.Offset
			if slices.Equal(start.Path, end.Path) {
				n -= start.Offset
			}
			text = text[:min(n, len(text))]
		}
		out.WriteString(string(text))
	}
	return out.String()
}

func (e *Editor) Move(move Movement, extend bool) {
	if len(e.paragraphs) == 0 {
		return
	}
	if !extend && !e.Selection.Empty() && (move == Left || move == Right) {
		a, b := e.Selection.Ordered()
		if move == Left {
			e.SetCaret(a, false)
		} else {
			e.SetCaret(b, false)
		}
		return
	}
	e.groupTime = timeZero
	e.cancelComposition()
	pos := e.clamped(e.Selection.Focus)
	vertical := move == Up || move == Down || move == PageUp || move == PageDown
	if vertical {
		e.setCaret(e.moveVisual(pos, move), extend)
		e.verticalMove = true
		return
	}
	e.verticalMove = false
	switch move {
	case DocStart:
		pos = e.paragraphs[0].pos
	case DocEnd:
		last := e.paragraphs[len(e.paragraphs)-1]
		pos = Pos{last.pos.Path, len(visible(last.p))}
	case ParaStart:
		if pos.Offset == 0 {
			pos = e.adjacentParagraph(pos, -1, false)
		} else {
			pos.Offset = 0
		}
	case ParaEnd:
		n := len(visible(e.Paragraph(pos)))
		if pos.Offset == n {
			pos = e.adjacentParagraph(pos, 1, true)
		} else {
			pos.Offset = n
		}
	case LineStart, LineEnd:
		_, _, line, ok := e.VisualCaret(pos)
		if ok {
			if move == LineStart {
				pos.Offset = line.Start
			} else {
				pos.Offset = line.End
			}
		}
	case Left, Right, WordLeft, WordRight:
		pos = e.moveHorizontal(pos, move)
	}
	e.SetCaret(pos, extend)
}

func (e *Editor) adjacentParagraph(pos Pos, dir int, end bool) Pos {
	i := e.positionIndex(pos) + dir
	if i < 0 || i >= len(e.paragraphs) {
		return pos
	}
	ref := e.paragraphs[i]
	pos = ref.pos
	if end {
		pos.Offset = len(visible(ref.p))
	}
	return pos
}

func (e *Editor) moveHorizontal(pos Pos, move Movement) Pos {
	text := visible(e.Paragraph(pos))
	left := move == Left || move == WordLeft
	if left && pos.Offset == 0 {
		return e.adjacentParagraph(pos, -1, true)
	}
	if !left && pos.Offset == len(text) {
		return e.adjacentParagraph(pos, 1, false)
	}
	var seg segmenter.Segmenter
	seg.Init(text)
	if move == Left || move == Right {
		it := seg.GraphemeIterator()
		for it.Next() {
			g := it.Grapheme()
			end := g.Offset + len(g.Text)
			if left && pos.Offset <= end {
				pos.Offset = g.Offset
				break
			}
			if !left && pos.Offset < end {
				pos.Offset = end
				break
			}
		}
		return pos
	}
	candidate := 0
	it := seg.WordIterator()
	for it.Next() {
		word := it.Word()
		if len(word.Text) == 0 || unicode.IsSpace(word.Text[0]) {
			continue
		}
		if word.Offset >= pos.Offset && left {
			break
		}
		if word.Offset > pos.Offset && !left {
			pos.Offset = word.Offset
			return pos
		}
		candidate = word.Offset
	}
	if left {
		pos.Offset = candidate
	} else {
		pos.Offset = len(text)
	}
	return pos
}
