package docview

import (
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

// Revision identifies the current editable content, including history travel.
func (e *Editor) Revision() uint64 { return e.version }

// ApplyTextAt writes plain text at the captured range as one undo step.
// Changes elsewhere in the editor invalidate the range via its revision.
func (e *Editor) ApplyTextAt(revision uint64, target Selection, value string) bool {
	if !e.CanWriteTextAt(revision) || value == "" {
		return false
	}
	start, end := target.Ordered()
	if Compare(e.clamped(start), start) != 0 || Compare(e.clamped(end), end) != 0 {
		return false
	}
	e.SetCaret(target.Anchor, false)
	e.SetCaret(target.Focus, true)
	if target.Empty() {
		e.Paste(value)
	} else {
		// styleAt uses the run to the left of a boundary for ordinary typing.
		// An explicit range uses the run containing its first selected character.
		font := styleAt(e.Paragraph(start).Inlines, start.Offset+1)
		e.PasteWithFont(value, font)
	}
	return revision != e.Revision()
}

// SelectionContext returns the paragraphs immediately before and after the
// current selection. It excludes the selected paragraphs themselves.
func (e *Editor) SelectionContext() string {
	start, end := e.Selection.Ordered()
	var context []string
	for _, index := range []int{e.positionIndex(start) - 1, e.positionIndex(end) + 1} {
		if index >= 0 && index < len(e.paragraphs) {
			context = append(context, string(visible(e.paragraphs[index].p)))
		}
	}
	return strings.Join(context, "\n\n")
}

// TextBefore returns up to count visible characters before pos, including
// paragraph separators. It starts at the caret and visits only needed blocks.
func (e *Editor) TextBefore(pos Pos, count int) string {
	pos = e.clamped(pos)
	var paragraphs []string
	for index := e.positionIndex(pos); count > 0 && index >= 0; index-- {
		text := visible(e.paragraphs[index].p)
		if slices.Equal(pos.Path, e.paragraphs[index].pos.Path) {
			text = text[:pos.Offset]
		}
		take := min(count, len(text))
		paragraphs = append(paragraphs, string(text[len(text)-take:]))
		count -= take + 1
	}
	slices.Reverse(paragraphs)
	return strings.Join(paragraphs, "\n")
}

// BodyRange returns the first and last editable positions in the document.
func (e *Editor) BodyRange() Selection {
	first, last := e.paragraphs[0], e.paragraphs[len(e.paragraphs)-1]
	return Selection{Anchor: first.pos, Focus: Pos{last.pos.Path, len(visible(last.p))}}
}

// CanWriteTextAt reports whether the captured revision can still be edited.
func (e *Editor) CanWriteTextAt(revision uint64) bool {
	return revision == e.Revision() && !e.Document.Settings.ReadOnly
}

// EndOfParagraph returns the insertion position after the paragraph text.
func (e *Editor) EndOfParagraph(pos Pos) Pos {
	pos = e.clamped(pos)
	pos.Offset = len(visible(e.Paragraph(pos)))
	return pos
}

// InsertTextAtStart adds a plain paragraph before the first body block as one
// undo step, including when the document begins with a table.
func (e *Editor) InsertTextAtStart(revision uint64, text string) bool {
	if text == "" || !e.CanWriteTextAt(revision) {
		return false
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	p := &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text}}}
	pos := Pos{Path: []int{0}, Offset: len([]rune(text))}
	e.apply([]action{e.replaceBlocks(0, 0, []docx.Block{p})}, Selection{pos, pos}, timeZero)
	return true
}
