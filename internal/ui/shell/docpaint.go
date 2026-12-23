package shell

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/spelling"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawWordPage(c *ui.Context, v *wordDocument, i int, page layout.Page, g wordPageGeometry, box *ui.Box, caret layout.Rect) {
	r := box.Rect()
	liveSpelling := v.editor != nil && !s.st.Settings().DisableLiveSpelling
	box.Paint(func(list *paint.List, r geom.Rect) {
		widget.Observe(c)
		formSignal(&v.viewportRevision).Get(c)
		formSignal(&v.selectionRevision).Get(c)
		s.measureDraw("word_page_paint", func() {
			list.Clip(r, geom.Rad(0))
			painter := wordPainter{list: list, view: v, ink: s.palette().PaperInk, scale: g.scale, showGrid: s.flags["docGrid"], liveSpelling: liveSpelling}
			painter.pageAppearance(page, r)
			painter.pageWatermark(page, r)
			painter.boxes(page.Header, r.X, r.Y)
			if len(page.Header) > 0 {
				header := page.Header[len(page.Header)-1].Bounds()
				if gap := header.Y + header.H + 2; gap < page.Margins.Top {
					y := r.Y + g.scale*float32(gap)
					list.Line(geom.Pt(r.X+float32(page.Margins.Left)*g.scale, y), geom.Pt(r.X+r.W-float32(page.Margins.Right)*g.scale, y), 1, wordColor("eef0f3", color.NRGBA{}))
				}
			}
			painter.pageBody(page, r, caret, s.accent())
			if v.wordViewFlags.noteSeparator && len(page.Footnotes) > 0 {
				first := painter.rect(page.Footnotes[0].Bounds(), r.X, r.Y)
				list.Line(geom.Pt(first.X, first.Y-4), geom.Pt(first.X+r.W*.29, first.Y-4), 1, wordColor("9ca3af", painter.ink))
			}
			painter.boxes(page.Footnotes, r.X, r.Y)
			painter.boxes(page.Footer, r.X, r.Y)
			list.Pop()
		})
	})
	if v.editor == nil || v.comparisonPreview {
		return
	}
	if widget.ModalOpen(c) {
		v.dragging, v.insert.drag = false, nil
		return
	}
	hit := box.Interact(input.CursorText)
	for _, event := range c.PointerEvents() {
		onPage := r.Contains(event.Pos)
		if page.BodyRotation() != 0 {
			x, y := page.BodyLogicalPoint(float64(event.Pos.X-r.X)/float64(g.scale), float64(event.Pos.Y-r.Y)/float64(g.scale))
			event.Pos = geom.Pt(r.X+float32(x)*g.scale, r.Y+float32(y)*g.scale)
		}
		if s.wordSmartArtPress(c, v, page, r, g, event) || s.wordPointerObject(c, v, i, page, r, g, event) {
			continue
		}
		switch event.Kind {
		case input.Press:
			if event.Button != input.ButtonLeft || !onPage || !hit.PressedNow || widget.MenuOpen(c) {
				continue
			}
			pos, ok := v.editor.HitTest(i, float64(event.Pos.X-r.X)/float64(g.scale), float64(event.Pos.Y-r.Y)/float64(g.scale))
			if !ok {
				continue
			}
			c.SetFocus(v.focus)

			switch {
			case event.Clicks >= 3:
				v.editor.SelectParagraph(pos)
			case event.Clicks == 2:
				v.editor.SelectWord(pos)
			default:
				v.editor.SetCaret(pos, event.Mods.Has(input.ModShift))
				v.dragging, v.dragPage = true, i
			}
			if event.Clicks >= 2 && v.editor.ApplyPainter() {
				s.wordChanged(v)
			}
			v.blinkStart = c.Now()
			widget.Changed(c)
		case input.Move, input.Release:
			if !v.dragging || !onPage && i != v.dragPage {
				continue
			}
			if event.Kind == input.Release {
				v.dragging = false
			}
			if pos, ok := v.editor.HitTest(i, float64(event.Pos.X-r.X)/float64(g.scale), float64(event.Pos.Y-r.Y)/float64(g.scale)); ok {
				v.editor.SetCaret(pos, true)
				if event.Kind == input.Release && v.editor.ApplyPainter() {
					s.wordChanged(v)
					widget.Changed(c)
				} else {
					formSignal(&v.selectionRevision).Notify()
				}
			}
		}
	}
}

type wordPainter struct {
	list         *paint.List
	view         *wordDocument
	ink          color.NRGBA
	scale        float32
	printing     bool
	showGrid     bool
	liveSpelling bool
	bodyRotation int
}

func (p wordPainter) pageBody(page layout.Page, r geom.Rect, caret layout.Rect, accent color.NRGBA) {
	p.bodyRotation = page.BodyRotation()
	if p.bodyRotation != 0 {
		x, y := page.BodyDisplayPoint(0, 0)
		p.list.Transform(geom.Translate(r.X+float32(x)*p.scale, r.Y+float32(y)*p.scale).
			Mul(geom.Rotate(float64(p.bodyRotation) * math.Pi / 2)).
			Mul(geom.Translate(-r.X, -r.Y)))
		defer p.list.Pop()
	}
	p.boxes(page.Body, r.X, r.Y)
	p.lineNumbers(page, r.X, r.Y)
	if caret.H > 0 {
		cr := p.rect(caret, r.X, r.Y)
		cr.W = max(cr.W, 1)
		p.list.Fill(cr, geom.Rad(0), accent)
	}
}

func (p wordPainter) rect(rect layout.Rect, x, y float32) geom.Rect {
	return geom.Rect{X: x + float32(rect.X)*p.scale, Y: y + float32(rect.Y)*p.scale, W: float32(rect.W) * p.scale, H: float32(rect.H) * p.scale}
}

func (p wordPainter) boxes(boxes []layout.Box, x, y float32) {
	for _, b := range boxes {
		if image, ok := b.(layout.ImageBox); ok && image.Wrap == "behind" {
			p.image(image, x, y)
		}
	}
	for _, b := range boxes {
		switch v := b.(type) {
		case layout.ParaBox:
			p.paragraph(v, x, y)
		case layout.TableBox:
			p.table(v, x, y)
		case layout.ImageBox:
			if v.Wrap != "behind" && v.Wrap != "front" {
				p.image(v, x, y)
			}
		case layout.TextBoxBox:
			r := p.rect(v.Frame, x, y)
			if v.TextBox != nil && v.TextBox.Geometry != "" {
				p.drawWordShape(r, v.TextBox.Geometry)
			} else {
				p.list.Fill(r, geom.Rad(0), wordColor("ffffff", p.ink))
				p.list.Stroke(r, geom.Rad(0), 1, wordColor("9ca3af", p.ink))
			}
			p.list.Clip(r, geom.Rad(0))
			p.boxes(v.Content, r.X, r.Y)
			p.list.Pop()
		}
	}
	for _, b := range boxes {
		if image, ok := b.(layout.ImageBox); ok && image.Wrap == "front" {
			p.image(image, x, y)
		}
	}
}

func (p wordPainter) paragraph(b layout.ParaBox, x, y float32) {
	frame := p.rect(b.Bounds(), x, y)
	if fill := wordColor(b.Shading, color.NRGBA{}); fill.A != 0 {
		p.list.Fill(frame, geom.Rad(0), fill)
	}
	for _, edge := range []struct {
		name string
		a, b geom.Point
	}{
		{"top", geom.Pt(frame.X, frame.Y), geom.Pt(frame.Right(), frame.Y)},
		{"left", geom.Pt(frame.X, frame.Y), geom.Pt(frame.X, frame.Bottom())},
		{"bottom", geom.Pt(frame.X, frame.Bottom()), geom.Pt(frame.Right(), frame.Bottom())},
		{"right", geom.Pt(frame.Right(), frame.Y), geom.Pt(frame.Right(), frame.Bottom())},
	} {
		rule := b.Borders[edge.name]
		if rule.Style != "" && rule.Style != "none" && rule.Style != "nil" {
			p.tableBorder(edge.a, edge.b, max(.5, float32(rule.SizeEighthPt)*p.scale/8), wordColor(rule.Color, p.ink), rule.Style)
		}
	}
	if b.TOC {
		p.list.Fill(frame, geom.Rad(0), wordColor("f8fafc", p.ink))
		p.list.Stroke(frame, geom.Rad(0), 1, wordColor("e5e7eb", p.ink))
	}
	starts := make([]int, len(b.Runs))
	for i := 1; i < len(b.Runs); i++ {
		starts[i] = starts[i-1] + utf8.RuneCountInString(b.Runs[i-1].Text)
	}
	var mistakes []spelling.Mistake
	if p.liveSpelling && len(b.Path) != 0 {
		mistakes = p.view.editor.SpellingAt(b.Path)
	}
	for _, line := range b.Lines {
		top := frame.Y + float32(line.Y)*p.scale
		p.selection(b, line, frame.X, top)
		if line.Label != nil {
			run := layout.Run{}
			if len(b.Runs) != 0 {
				run = b.Runs[0]
			}
			p.span(*line.Label, run, 0, line, frame.X, top)
		}
		for _, span := range line.Spans {
			run := b.Runs[span.Run]
			if run.Attachment != nil {
				p.attachmentBadge(run, span, frame.X, top, line)
			} else if run.WordArt != nil {
				p.paintWordArt(run, span, frame.X, top, line)
			} else if run.Equation != nil {
				p.drawEquation(run.Equation, frame.X+float32(span.X)*p.scale, top+float32(line.Ascent)*p.scale)
			} else if run.Object == nil {
				if b.TOC {
					x := frame.X + float32(span.X)*p.scale
					for _, glyph := range span.Glyphs {
						advance := float32(glyph.Advance) * p.scale
						if glyph.Rune == '\t' && advance > 6 {
							y := top + float32(line.Ascent)*p.scale
							for dot := x + 3; dot < x+advance-3; dot += 3 {
								p.list.Fill(geom.R(dot, y, 1, 1), geom.Rad(0), wordColor("94a3b8", p.ink))
							}
						}
						x += advance
					}
				}
				p.span(span, run, starts[span.Run], line, frame.X, top)
				if !p.printing && p.view != nil && p.view.wordViewFlags.editMarks {
					at := frame.X + float32(span.X)*p.scale
					for _, glyph := range span.Glyphs {
						advance := float32(glyph.Advance) * p.scale
						switch glyph.Rune {
						case ' ':
							p.paintEditMark("·", at+advance/3, top, line)
						case '\t':
							p.paintEditMark("→", at+advance/3, top, line)
						}
						at += advance
					}
				}
			}
		}
		p.spellingUnderline(b, line, frame.X, top, mistakes)
	}
	if !p.printing && p.view != nil && p.view.wordViewFlags.editMarks && len(b.Path) > 0 && len(b.Lines) > 0 {
		line := b.Lines[len(b.Lines)-1]
		p.paintEditMark("¶", frame.X+float32(line.X+line.Width)*p.scale, frame.Y+float32(line.Y)*p.scale, line)
	}
	for _, im := range b.Images {
		p.image(im, frame.X, frame.Y)
	}
}

func (p wordPainter) paintEditMark(mark string, x, y float32, line layout.Line) {
	font := layout.FontSpec{}
	style, _ := docTextStyle(font, 10*float64(p.scale), docScript([]rune(mark), font))
	shaped := text.Shape(mark, style, text.Options{NoWrap: true})
	if len(shaped.Lines) == 0 {
		return
	}
	glyphs := slices.Clone(shaped.Glyphs)
	for i := range glyphs {
		glyphs[i].Y -= shaped.Lines[0].Baseline
	}
	p.list.Glyphs(geom.Pt(x, y+float32(line.Ascent)*p.scale), glyphs, wordColor("74839A", p.ink))
}

func (p wordPainter) lineNumbers(page layout.Page, x, y float32) {
	font := layout.FontSpec{}
	style, _ := docTextStyle(font, 9*float64(p.scale), docScript([]rune{'0'}, font))
	for _, line := range page.LineNumbers {
		number := strconv.Itoa(line.Number)
		shaped := text.Shape(number, style, text.Options{NoWrap: true})
		if len(shaped.Lines) == 0 {
			continue
		}
		width, _, _ := shaped.Caret(len(number))
		glyphs := slices.Clone(shaped.Glyphs)
		for i := range glyphs {
			glyphs[i].Y -= shaped.Lines[0].Baseline
		}
		at := geom.Pt(x+float32(line.X)*p.scale-width, y+float32(line.Baseline)*p.scale)
		p.list.Glyphs(at, glyphs, p.ink)
	}
}

func (p wordPainter) spellingUnderline(box layout.ParaBox, line layout.Line, x, y float32, mistakes []spelling.Mistake) {
	for _, issue := range mistakes {
		start := max(line.Start, p.view.editor.DisplayOffset(box, issue.Start))
		end := min(line.End, p.view.editor.DisplayOffset(box, issue.End))
		if end <= start {
			continue
		}
		left := x + float32(linePosition(line, start))*p.scale
		right := x + float32(linePosition(line, end))*p.scale
		top := y + float32(line.Ascent+1)*p.scale
		paintSpellingWave(p.list, left, right, top, color.NRGBA{R: 220, G: 47, B: 55, A: 255})
	}
}

func paintSpellingWave(list *paint.List, left, right, top float32, ink color.NRGBA) {
	// Keep each segment as its own fill so the antialiasing at the tips
	// matches separate butt-capped strokes. Share their backing storage.
	count := int(math.Ceil(float64(right-left) / 2))
	paths := make([]paint.Path, count)
	segments := make([]paint.Seg, count*5)
	edge := geom.Pt(left, top)
	for i, dip := 0, float32(1); edge.X < right && i < count; i, dip = i+1, -dip {
		point := geom.Pt(min(edge.X+2, right), top+dip)
		dx, dy := point.X-edge.X, point.Y-edge.Y
		length := float32(math.Sqrt(float64(dx*dx + dy*dy)))
		if point.X == edge.X || point.Y == edge.Y {
			list.Line(edge, point, 1, ink)
		} else if length >= 1e-4 {
			nx, ny := -(dy/length)*.5, (dx/length)*.5
			a := edge.Add(geom.Pt(nx, ny))
			b := point.Add(geom.Pt(nx, ny))
			c := point.Sub(geom.Pt(nx, ny))
			d := edge.Sub(geom.Pt(nx, ny))
			paths[i].Segs = segments[i*5 : i*5 : (i+1)*5]
			paths[i].MoveTo(d.X, d.Y).LineTo(c.X, c.Y).LineTo(b.X, b.Y).LineTo(a.X, a.Y).Close()
			list.Path(&paths[i], ink)
		}
		if point.X <= edge.X {
			break
		}
		edge = point
	}
}

func (p wordPainter) selection(box layout.ParaBox, line layout.Line, x, y float32) {
	if p.printing || len(box.Path) == 0 || p.view == nil || p.view.editor == nil {
		return
	}
	for _, match := range p.view.review.matches {
		p.paintWordRange(box, line, x, y, match, color.NRGBA{R: 255, G: 196, B: 48, A: 85})
	}
	p.paintWordRange(box, line, x, y, p.view.speech.highlight, color.NRGBA{R: 57, G: 176, B: 113, A: 95})
	p.paintWordRange(box, line, x, y, p.view.editor.Selection, color.NRGBA{R: 93, G: 135, B: 255, A: 56})
}

func (p wordPainter) paintWordRange(box layout.ParaBox, line layout.Line, x, y float32, selected docview.Selection, fill color.NRGBA) {
	a, b := selected.Ordered()
	if docview.Compare(a, b) == 0 || slices.Compare(box.Path, a.Path) < 0 || slices.Compare(box.Path, b.Path) > 0 {
		return
	}
	start, end := line.Start, line.End
	if slices.Equal(box.Path, a.Path) {
		start = max(start, p.view.editor.DisplayOffset(box, a.Offset))
	}
	if slices.Equal(box.Path, b.Path) {
		end = min(end, p.view.editor.DisplayOffset(box, b.Offset))
	}
	if start < end {
		startX, endX := linePosition(line, start), linePosition(line, end)
		p.list.Fill(geom.Rect{X: x + float32(startX)*p.scale, Y: y, W: float32(endX-startX) * p.scale, H: float32(line.Height) * p.scale}, geom.Rad(0), fill)
	}
}

func linePosition(line layout.Line, offset int) float64 {
	for _, span := range line.Spans {
		if offset > span.End {
			continue
		}
		x := span.X
		for _, g := range span.Glyphs {
			if g.Cluster >= offset {
				break
			}
			x += g.Advance
		}
		return x
	}
	return line.X + line.Width
}

func (p wordPainter) span(span layout.Span, run layout.Run, runStart int, line layout.Line, x, y float32) {
	if len(span.Glyphs) == 0 {
		return
	}
	ink := wordColor(run.Color, p.ink)
	if run.RevisionKind != "" {
		ink = wordAuthorColor(run.RevisionAuthor)
	}
	x += float32(span.X) * p.scale
	w := float32(span.Width) * p.scale
	h := float32(line.Height) * p.scale
	baseline := y + float32(line.Ascent-span.Rise)*p.scale
	if !p.printing && len(run.CommentIDs) != 0 && p.view != nil && p.view.editor != nil {
		accent := color.NRGBA{R: 255, G: 184, A: 255}
		for _, comment := range p.view.editor.Document.Comments {
			if slices.Contains(run.CommentIDs, comment.ID) {
				accent = wordAuthorColor(comment.Author)
				break
			}
		}
		fill := accent
		fill.A = 46
		height := min(h, float32(span.SizePt*1.3)*p.scale)
		bottom := baseline + 2
		p.list.Fill(geom.Rect{X: x, Y: bottom - height, W: w, H: height}, geom.Rad(0), fill)
		p.list.Line(geom.Pt(x, bottom), geom.Pt(x+w, bottom), 1.5, accent)
	}
	if run.Highlight != "" && run.Highlight != "none" {
		if hColor, ok := wordHighlights[run.Highlight]; ok {
			p.list.Fill(geom.Rect{X: x, Y: y, W: w, H: h}, geom.Rad(0), wordColor(hColor, p.ink))
		}
	}
	if span.Typography != nil {
		p.drawWordTypography(span, run, x, baseline, ink)
	} else if p.bodyRotation != 0 && uprightWordSpan(span) {
		p.verticalGlyphs(span, run, x, baseline, ink)
	} else {
		drawWordGlyphs(p.list, span, run, runStart, x, baseline, p.scale, ink)
	}
	if run.Emphasis != "" && run.Emphasis != "none" {
		offset := float32(0)
		for _, glyph := range span.Glyphs {
			advance := float32(glyph.Advance) * p.scale
			if advance > 0 {
				y := baseline - float32(span.SizePt)*p.scale
				if run.Emphasis == "underDot" {
					y = baseline + 3*p.scale
				}
				p.list.Fill(geom.R(x+offset+advance/2-1, y, 2, 2), geom.Rad(1), ink)
			}
			offset += advance
		}
	}
	if run.Underline != "" && run.Underline != "none" || run.RevisionKind == "insert" {
		wordDrawUnderline(p.list, x, baseline+1, w, run.Underline, ink)
	}
	if run.Strike || run.RevisionKind == "delete" {
		strike := baseline - float32(span.SizePt/3)*p.scale
		p.list.Line(geom.Pt(x, strike), geom.Pt(x+w, strike), 1, ink)
	}
}

func uprightWordSpan(span layout.Span) bool {
	for _, glyph := range span.Glyphs {
		if unicode.In(glyph.Rune, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

func (p wordPainter) verticalGlyphs(span layout.Span, run layout.Run, x, baseline float32, ink color.NRGBA) {
	for _, glyph := range span.Glyphs {
		advance := float32(glyph.Advance) * p.scale
		if advance <= 0 {
			continue
		}
		if glyph.Rune != '\t' && glyph.Rune != ' ' {
			size := span.SizePt * float64(p.scale)
			style, _ := docTextStyle(run.Font, size, docScript([]rune{glyph.Rune}, run.Font))
			shaped := text.Shape(string(glyph.Rune), style, text.Options{NoWrap: true})
			if len(shaped.Lines) != 0 {
				center := geom.Pt(x+advance/2, baseline-float32(size)*.42)
				if unicode.In(glyph.Rune, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
					p.list.Transform(geom.RotateAround(-float64(p.bodyRotation)*math.Pi/2, center))
					p.list.Glyphs(geom.Pt(center.X-shaped.Width/2, center.Y+float32(size)*.42-shaped.Lines[0].Baseline), shaped.Glyphs, ink)
					p.list.Pop()
				} else {
					p.list.Glyphs(geom.Pt(x, baseline-shaped.Lines[0].Baseline), shaped.Glyphs, ink)
				}
			}
		}
		x += advance
	}
}
func wordDrawUnderline(list *paint.List, x, y, width float32, kind string, ink color.NRGBA) {
	switch kind {
	case "dotted", "dash":
		length := float32(1)
		if kind == "dash" {
			length = 3
		}
		for off := float32(0); off < width; off += length + 2 {
			list.Line(geom.Pt(x+off, y), geom.Pt(x+min(width, off+length), y), 1, ink)
		}
	case "wave":
		path := paint.NewPath().MoveTo(x, y)
		for off := float32(0); off < width; off += 4 {
			path.QuadTo(x+off+1, y-1.5, x+min(width, off+2), y)
			if off+2 < width {
				path.QuadTo(x+off+3, y+1.5, x+min(width, off+4), y)
			}
		}
		list.StrokePath(path, paint.StrokeStyle{Width: 1}, ink)
	default:
		stroke := float32(1)
		if kind == "thick" {
			stroke = 2
		}
		list.Line(geom.Pt(x, y), geom.Pt(x+width, y), stroke, ink)
		if kind == "double" {
			list.Line(geom.Pt(x, y+2), geom.Pt(x+width, y+2), 1, ink)
		}
	}
}

func drawWordGlyphs(list *paint.List, span layout.Span, run layout.Run, runStart int, x, baseline, scale float32, ink color.NRGBA) {
	runes := []rune(run.Text)
	if span.Run < 0 {
		runes = nil
		for _, g := range span.Glyphs {
			runes = append(runes, g.Rune)
		}
	} else {
		runes = runes[span.Start-runStart : span.End-runStart]
	}
	if len(runes) == 0 {
		return
	}
	for i := 0; i < len(runes); {
		if runes[i] == '\t' {
			x += wordAdvance(span.Glyphs, span.Start+i, span.Start+i+1) * scale
			i++
			continue
		}
		end := docRunEnd(runes, i)
		small := run.SmallCaps && unicode.IsLower(runes[i])
		if run.SmallCaps {
			for j := i + 1; j < end; j++ {
				if !unicode.IsMark(runes[j]) && unicode.IsLower(runes[j]) != small {
					end = j
					break
				}
			}
		}
		chunk := runes[i:end]
		value, size := string(chunk), span.SizePt*float64(scale)
		if small {
			value, size = strings.ToUpper(value), size*.8
		}
		style, _ := docTextStyle(run.Font, size, docScript(chunk, run.Font))
		shaped := text.Shape(value, style, text.Options{NoWrap: true})
		glyphs := slices.Clone(shaped.Glyphs)
		base := span.Start + i
		for j := range glyphs {
			glyphs[j].Y -= shaped.Lines[0].Baseline
			at := int(shaped.GlyphCluster[j])
			if at < 0 {
				continue
			}
			natural, _, _ := shaped.Caret(at)
			glyphs[j].X += wordAdvance(span.Glyphs, base, base+at)*scale - natural
		}
		list.Glyphs(geom.Pt(x, baseline), glyphs, ink)
		x += wordAdvance(span.Glyphs, base, span.Start+end) * scale
		i = end
	}
}

func wordAdvance(glyphs []layout.Glyph, from, to int) float32 {
	if from >= to {
		return 0
	}
	var width float64
	for _, g := range glyphs {
		if g.Cluster >= to {
			break
		}
		if g.Cluster >= from {
			width += g.Advance
		}
	}
	return float32(width)
}

func (p wordPainter) table(table layout.TableBox, x, y float32) {
	r := p.rect(table.Frame, x, y)
	for _, c := range table.Cells {
		cell := p.rect(c.Bounds, r.X, r.Y)
		fill := wordColor(c.Cell.Shading, color.NRGBA{})
		if fill.A != 0 {
			p.list.Fill(cell, geom.Rad(0), fill)
		}
		p.list.Clip(cell, geom.Rad(0))
		p.boxes(c.Content, cell.X, cell.Y)
		p.list.Pop()
	}
	for _, edge := range table.Edges {
		rule := edge.Border
		a := geom.Pt(r.X+float32(edge.X1)*p.scale, r.Y+float32(edge.Y1)*p.scale)
		b := geom.Pt(r.X+float32(edge.X2)*p.scale, r.Y+float32(edge.Y2)*p.scale)
		if edge.Guide {
			if !p.printing && (p.view == nil || p.view.wordViewFlags.tableGuides) {
				p.list.Line(a, b, 1, wordColor("c9cdd4", p.ink))
			}
			continue
		}
		stroke := max(.5, float32(max(4, rule.SizeEighthPt))*p.scale/8)
		p.tableBorder(a, b, stroke, wordColor(rule.Color, p.ink), rule.Style)
	}
}

func (p wordPainter) tableBorder(a, b geom.Point, width float32, ink color.NRGBA, style string) {
	var dash []float32
	switch style {
	case "dotted":
		dash = []float32{width, width}
	case "dashed", "dashSmallGap":
		dash = []float32{3 * width, width}
	case "dotDash", "dashDotStroked":
		dash = []float32{3 * width, width, width, width}
	case "dotDotDash":
		dash = []float32{3 * width, width, width, width, width, width}
	case "double", "triple":
		count := 2
		if style == "triple" {
			count = 3
		}
		stroke := width / float32(2*count-1)
		for i := range count {
			d := float32(2*i-count+1) * stroke
			offset := geom.Pt(d, 0)
			if a.Y == b.Y {
				offset = geom.Pt(0, d)
			}
			p.list.Line(a.Add(offset), b.Add(offset), stroke, ink)
		}
		return
	default:
		p.list.Line(a, b, width, ink)
		return
	}
	path := paint.NewPath().MoveTo(a.X, a.Y).LineTo(b.X, b.Y)
	p.list.StrokePath(path, paint.StrokeStyle{Width: width, Dash: dash}, ink)
}

func (p wordPainter) image(b layout.ImageBox, x, y float32) {
	if p.view == nil || p.view.editor == nil || b.Image == nil {
		return
	}
	if art := b.Image.SmartArt; art != nil {
		slidepaint.PaintSmartArt(p.list, art, p.rect(b.Frame, x, y), b.Image.WidthEMU, b.Image.HeightEMU, p.view.editor.Document.SmartArtTheme())
		return
	}
	if p.view.imageCache == nil {
		p.view.imageCache = map[*docx.Image]image.Image{}
	}
	im, ok := p.view.imageCache[b.Image]
	if !ok {
		data := p.view.editor.Document.ImageData(b.Image)
		im, _, _ = image.Decode(bytes.NewReader(data))
		if crop, ok := im.(interface {
			SubImage(image.Rectangle) image.Image
		}); ok && b.Image.Crop != [4]int{} {
			if bounds := wordCropBounds(im.Bounds(), b.Image.Crop); !bounds.Empty() {
				im = crop.SubImage(bounds)
			}
		}
		p.view.imageCache[b.Image] = im
	}
	if im != nil {
		r := p.rect(b.Frame, x, y)
		p.list.DrawImage(im, r, geom.Rad(0))
		if b.Image.Border {
			p.list.Stroke(r, geom.Rad(0), 1.5, wordColor("334155", p.ink))
		}
		if !p.printing && p.view.insert.image == b.Image {
			accent := wordColor("5d87ff", p.ink)
			p.list.Stroke(r, geom.Rad(0), 1.5, accent)
			p.list.Fill(geom.R(r.X+r.W-5, r.Y+r.H-5, 10, 10), geom.Rad(5), accent)
		}
	}
}

var wordHighlights = map[string]string{
	"yellow": "ffff00", "green": "00ff00", "cyan": "00ffff", "magenta": "ff00ff", "blue": "0000ff",
	"red": "ff0000", "darkBlue": "000080", "darkCyan": "008080", "darkGreen": "008000", "darkMagenta": "800080",
	"darkRed": "800000", "darkYellow": "808000", "darkGray": "808080", "lightGray": "c0c0c0", "black": "000000",
}

func wordColor(hex string, fallback color.NRGBA) color.NRGBA {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(hex, 16, 24)
	if err != nil {
		return fallback
	}
	return color.NRGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255}
}

func wordAuthorColor(author string) color.NRGBA {
	switch author {
	case i18n.T("docview.me"), "OnePage Office":
		return wordColor("5d87ff", color.NRGBA{})
	case i18n.T("word.paint.message15"):
		return wordColor("2b6cf0", color.NRGBA{})
	case i18n.T("word.paint.message22"):
		return wordColor("e8590c", color.NRGBA{})
	default:
		return wordColor("8b5cf6", color.NRGBA{})
	}
}

type wordRulerDrag struct {
	active    bool
	handle    docview.IndentHandle
	x         float32
	showUntil time.Time
}

func (s *Shell) drawWordRuler(c *ui.Context, v *wordDocument, width, zoom float32) {
	formSignal(&v.pageRevision).Get(c)
	p := s.palette()
	pw := float32(640) * zoom
	left, right := pw*.11, pw*.89
	if pages := v.pages(); len(pages) > 0 {
		page := pages[min(v.page, len(pages)-1)]
		pw = float32(page.Size.W) * zoom
		left = float32(page.Margins.Left) * zoom
		right = pw - float32(page.Margins.Right)*zoom
	}
	var props docx.ParaProps
	if v.editor != nil {
		props = v.editor.CurrentParagraph()
	}
	bodyLeft := left + float32(props.IndentLeftTwips)*zoom/20
	handles := [3]float32{
		bodyLeft, bodyLeft + float32(props.IndentFirstTwips)*zoom/20,
		right - float32(props.IndentRightTwips)*zoom/20,
	}
	ui.Row(c, func() {
		box := ui.Div(c, uilayout.Size(min(width, pw), 21))
		box.Paint(func(l *paint.List, r geom.Rect) {
			l.Fill(geom.Rect{X: r.X, Y: r.Y, W: left, H: r.H}, geom.Rad(0), p.Panel2)
			l.Fill(geom.Rect{X: r.X + right, Y: r.Y, W: max(0, r.W-right), H: r.H}, geom.Rad(0), p.Panel2)
			for i := 0; i <= 42; i++ {
				x := r.X + float32(i)*r.W/42
				h := float32(5)
				ink := p.Ink4
				if i%2 == 0 {
					h, ink = 10, p.Ink3
				}
				l.Line(geom.Pt(x, r.Y+r.H-h), geom.Pt(x, r.Y+r.H), 1, ink)
			}
			for i, x := range handles {
				if v.ruler.active && v.ruler.handle == docview.IndentHandle(i) {
					x = v.ruler.x
				}
				x += r.X
				y, tip := r.Y+r.H, r.Y+r.H-7
				if i == int(docview.FirstIndent) {
					y, tip = r.Y, r.Y+7
				}
				l.Path(paint.NewPath().MoveTo(x-5, y).LineTo(x+5, y).LineTo(x, tip).Close(), s.accent())
			}
		})
		if v.editor == nil {
			return
		}
		r := box.Rect()
		box.Interact(input.CursorResizeEW)
		for _, event := range c.PointerEvents() {
			at := event.Pos.X - r.X
			switch event.Kind {
			case input.Press:
				if !r.Contains(event.Pos) || event.Button != input.ButtonLeft {
					continue
				}
				for i, x := range handles {
					first := i == int(docview.FirstIndent)
					upperHalf := event.Pos.Y < r.Y+r.H/2
					if first == upperHalf && at >= x-8 && at <= x+8 {
						v.ruler = wordRulerDrag{active: true, handle: docview.IndentHandle(i), x: at}
						break
					}
				}
			case input.Move, input.Release:
				if !v.ruler.active {
					continue
				}
				v.ruler.x = max(0, min(pw, at))
				if event.Kind == input.Release {
					v.editor.SetRulerIndent(v.ruler.handle, wordIndentValue(v.ruler.handle, v.ruler.x, left, right, bodyLeft, zoom))
					v.ruler.active = false
					s.wordChanged(v)
				}
			}
			if v.ruler.active || event.Kind == input.Release {
				widget.Changed(c)
			}
		}
		for i, title := range []string{i18n.T("word.paint.leftIndent"), i18n.T("word.commands.firstLineIndent"), i18n.T("word.paint.rightIndent")} {
			markerY := float32(11)
			if i == int(docview.FirstIndent) {
				markerY = 0
			}
			x := max(0, (width-pw)/2) + handles[i] - 6
			marker := ui.Div(c, uilayout.Abs(x, markerY, uilayout.Unset, uilayout.Unset), uilayout.Size(12, 11))
			hit := buttonHit(c, marker, title, false, p.AccentSoft)
			for _, key := range c.KeysFor(hit.ID) {
				if !key.Down || key.Key != input.KeyRight && key.Key != input.KeyLeft {
					continue
				}
				delta := float32(1)
				if key.Mods.Has(input.ModShift) {
					delta = 8
				}
				if key.Key == input.KeyLeft {
					delta = -delta
				}
				handle := docview.IndentHandle(i)
				moved := max(0, min(pw, handles[i]+delta))
				v.editor.SetRulerIndent(handle, wordIndentValue(handle, moved, left, right, bodyLeft, zoom))
				v.ruler = wordRulerDrag{handle: handle, x: moved, showUntil: c.Now().Add(2 * time.Second)}
				s.wordChanged(v)
				widget.Changed(c)
			}
		}
		if v.ruler.active || c.Now().Before(v.ruler.showUntil) {
			text := fmt.Sprintf(i18n.T("word.paint.pt"), wordIndentValue(v.ruler.handle, v.ruler.x, left, right, bodyLeft, zoom))
			label(c, text, 11, p.Ink2).Layout(uilayout.Abs(max(0, (width-pw)/2+v.ruler.x-15), 8, uilayout.Unset, uilayout.Unset))
			if !v.ruler.active {
				c.WakeAt(v.ruler.showUntil)
			}
		}
	}, uilayout.H(22), uilayout.Center(), uilayout.Shrink(0)).Bg(p.Panel)
}

func wordIndentValue(h docview.IndentHandle, x, left, right, bodyLeft, zoom float32) float64 {
	switch h {
	case docview.FirstIndent:
		return float64(x-bodyLeft) / float64(zoom)
	case docview.RightIndent:
		return float64(right-x) / float64(zoom)
	default:
		return float64(x-left) / float64(zoom)
	}
}
