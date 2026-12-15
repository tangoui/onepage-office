package layout

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
)

type Size struct{ W, H float64 }
type Margins struct{ Top, Right, Bottom, Left float64 }

type Box interface {
	Bounds() Rect
}

type TextBoxBox struct {
	Frame   Rect
	Path    []int
	Content []Box
	TextBox *docx.TextBox
}

func (b TextBoxBox) Bounds() Rect { return b.Frame }

type Heading struct {
	Text  string
	Level int
	Page  int // One-based page number.
	Path  []int
}

type NoteLocation struct {
	ID      int
	Endnote bool
	Frame   Rect
}

type Page struct {
	Size          Size
	Margins       Margins
	Columns       int
	Section       int
	Header        []Box
	Footer        []Box
	Body          []Box
	Footnotes     []Box
	NoteLocations []NoteLocation
	LineNumbers   []LineNumber
	TextDirection string
	sectionStart  bool
	notes         []noteKey
	noteHeight    float64
}

type Options struct {
	DefaultFont   FontSpec
	DefaultSizePt float64
	Revisions     RevisionView
	// OnPage, when supplied, receives the first completed flow of body pages.
	// Header/footer fields, notes and generated TOCs are finalized in Pages.
	OnPage func(page int, body Page)
}

type DocLayout struct {
	Pages            []Page
	Headings         []Heading
	figures          []figureEntry
	indexEntries     []indexEntry
	paginationPasses uint64

	doc     *docx.Document
	sh      Shaper
	options Options
	wordContext
	cache         map[paraKey]paragraphMaterial
	checkpoints   []checkpoint
	toc           bool
	themePart     string
	noteNumbering [2]docx.NoteNumbering
}

type paraKey struct {
	p     *docx.Paragraph
	width float64
	label string
}

type checkpoint struct {
	pages, body, notes, section, column int
	y, noteHeight                       float64
}

type paginator struct {
	*DocLayout
	section, column int
	y               float64
	fields          fieldContext
	floats          []ImageBox
}

func LayoutDoc(d *docx.Document, sh Shaper, opt Options) *DocLayout {
	l := &DocLayout{doc: d, sh: sh, options: opt, cache: map[paraKey]paragraphMaterial{}}
	l.scan()
	l.paginate(0, fieldContext{})
	l.options.OnPage = nil
	l.wordContext.options.OnPage = nil
	l.resolveFields()
	l.numberBodyLines()
	return l
}

// PaginationPasses reports how many full or incremental pagination passes
// this layout has performed, including any passes used to resolve fields.
func (l *DocLayout) PaginationPasses() uint64 { return l.paginationPasses }

// Relayout updates layout after editing body blocks in place. After insertion
// or deletion, changed contains the first affected body index. It returns
// zero-based indices of pages to repaint, including removed pages.
func (l *DocLayout) Relayout(changed []int) []int {
	return l.relayout(changed, false)
}

// RelayoutParagraphText updates an existing body paragraph after changing its
// inline text. The caller must keep the block sequence and section properties.
func (l *DocLayout) RelayoutParagraphText(index int) []int {
	return l.relayout([]int{index}, true)
}

func (l *DocLayout) relayout(changed []int, textOnly bool) []int {
	if len(changed) == 0 {
		return nil
	}
	start := max(0, min(slices.Min(changed), len(l.doc.Body)))
	start = min(start, len(l.checkpoints))
	oldCount := len(l.Pages)
	for start > 0 {
		previous, ok := l.doc.Body[start-1].(*docx.Paragraph)
		if !ok {
			break
		}
		props, _ := l.styles(previous)
		if !props.KeepNext {
			break
		}
		start--
	}
	oldNotes := l.notes
	previousNumbering := l.noteNumbering
	previousTheme := l.themePart
	l.scan()
	themeChanged := previousTheme != l.themePart
	numberingChanged := previousNumbering != l.noteNumbering
	if l.toc || themeChanged || numberingChanged || !maps.Equal(oldNotes, l.notes) {
		start = 0
	}
	invalid := map[*docx.Paragraph]bool{}
	for _, i := range changed {
		if i >= 0 && i < len(l.doc.Body) {
			walkParagraphs([]docx.Block{l.doc.Body[i]}, nil, func(p *docx.Paragraph, _ []int) {
				invalid[p] = true
			})
		}
	}
	for k := range l.cache {
		if invalid[k.p] || l.labels[k.p] != k.label {
			delete(l.cache, k)
		}
	}
	if themeChanged || numberingChanged || !maps.Equal(oldNotes, l.notes) {
		clear(l.cache)
	}
	first := 0
	if start > 0 && start < len(l.checkpoints) {
		first = l.checkpoints[start].pages - 1
	}
	if textOnly && !l.toc && len(l.doc.Headers) == 0 && len(l.doc.Footers) == 0 &&
		len(oldNotes) == 0 && len(l.notes) == 0 && len(l.doc.Sections) <= 1 &&
		len(l.doc.Body) == len(l.checkpoints) && changed[0]+1 < len(l.doc.Body) {
		l.paginateToBreak(start, changed[0]+1)
	} else {
		l.paginate(start, fieldContext{})
	}
	l.resolveFields()
	l.numberBodyLines()
	if oldCount != len(l.Pages) {
		// A total-page field can change on an earlier page.
		for i := 0; i < first; i++ {
			if len(l.Pages[i].Header)+len(l.Pages[i].Footer) > 0 {
				first = i
				break
			}
		}
	}
	dirty := make([]int, 0, max(oldCount, len(l.Pages))-first)
	for i := first; i < max(oldCount, len(l.Pages)); i++ {
		dirty = append(dirty, i)
	}
	return dirty
}

func pathPlus(path []int, values ...int) []int {
	return append(slices.Clone(path), values...)
}

func walkParagraphs(blocks []docx.Block, parent []int, visit func(*docx.Paragraph, []int)) {
	for i, b := range blocks {
		path := pathPlus(parent, i)
		switch v := b.(type) {
		case *docx.Paragraph:
			visit(v, path)
		case *docx.SDT:
			walkParagraphs(v.Blocks, path, visit)
		case *docx.Table:
			for r, row := range v.Rows {
				for c, cell := range row.Cells {
					walkParagraphs(cell.Blocks, pathPlus(path, r, c), visit)
				}
			}
		}
	}
}

func (l *DocLayout) scan() {
	l.noteNumbering = [2]docx.NoteNumbering{l.doc.NoteNumbering(false), l.doc.NoteNumbering(true)}
	l.themePart = l.doc.ThemePart()
	l.wordContext = wordContext{
		doc: l.doc, options: l.options, labels: map[*docx.Paragraph]string{}, notes: map[noteKey]int{},
	}
	l.Headings = nil
	l.figures = nil
	l.indexEntries = nil
	l.toc = false
	var list ListCounter
	var foot, end int
	walkParagraphs(l.doc.Body, nil, func(p *docx.Paragraph, path []int) {
		props, _ := l.styles(p)
		if props.NumID != 0 {
			l.labels[p] = list.Next(l.doc.Numbering, props.NumID, props.NumLevel)
		}
		if level := headingLevel(props); level != 0 && p.Text() != "" {
			l.Headings = append(l.Headings, Heading{Text: p.Text(), Level: level, Path: path})
		}
		offset := 0
		walkVisibleInlines(p.Inlines, l.options.Revisions, func(inline docx.Inline) {
			switch v := inline.(type) {
			case *docx.Run:
				offset += utf8.RuneCountInString(v.VisibleText())
			case *docx.Equation:
				offset += utf8.RuneCountInString(v.Text)
			case *docx.TextBox, *docx.Image, *docx.Attachment, *docx.WordArt:
				offset++
			case *docx.FootnoteRef:
				offset++
				key := noteKey{v.ID, v.Endnote}
				if l.notes[key] == 0 {
					if v.Endnote {
						end++
						l.notes[key] = end
					} else {
						foot++
						l.notes[key] = foot
					}
				}
			case *docx.Field:
				parts := fieldWords(v.Instruction)
				l.toc = l.toc || len(parts) > 0 && (parts[0] == "TOC" || parts[0] == "INDEX")
				if len(parts) > 1 && parts[0] == "SEQ" {
					l.figures = append(l.figures, figureEntry{label: strings.Trim(parts[1], "\""), text: p.Text(), path: path})
				}
				if term := docx.IndexEntry(v.Instruction); term != "" {
					l.indexEntries = append(l.indexEntries, indexEntry{text: term, path: path, offset: offset})
				}
			}
		})
	})
}

func walkVisibleInlines(inlines []docx.Inline, mode RevisionView, visit func(docx.Inline)) {
	for _, inline := range inlines {
		visit(inline)
		switch v := inline.(type) {
		case *docx.Hyperlink:
			walkVisibleInlines(v.Inlines, mode, visit)
		case *docx.Field:
			walkVisibleInlines(v.Inlines, mode, visit)
		case *docx.Ins:
			if mode != Original {
				walkVisibleInlines(v.Inlines, mode, visit)
			}
		case *docx.Del:
			if mode != Final {
				walkVisibleInlines(v.Inlines, mode, visit)
			}
		}
	}
}

func (l *DocLayout) resolveFields() {
	var headings []Heading
	var figures []figureEntry
	var entries []indexEntry
	for pass := range 4 {
		if l.toc && (pass == 0 ||
			!slices.EqualFunc(headings, l.Headings, func(a, b Heading) bool { return a.Page == b.Page }) ||
			!slices.EqualFunc(figures, l.figures, func(a, b figureEntry) bool { return a.page == b.page }) ||
			!slices.EqualFunc(entries, l.indexEntries, func(a, b indexEntry) bool { return a.page == b.page })) {
			headings = slices.Clone(l.Headings)
			figures = slices.Clone(l.figures)
			entries = slices.Clone(l.indexEntries)
		} else if l.decoratePages() {
			return
		}
		l.paginate(0, fieldContext{headings: headings, figures: figures, indexEntries: entries, pages: len(l.Pages)})
	}
	l.decoratePages()
}

func (l *DocLayout) paginate(start int, fields fieldContext) {
	l.paginateFlow(start, fields, nil)
}

type previousFlow struct {
	start       int
	pages       []Page
	checkpoints []checkpoint
}

func (l *DocLayout) paginateToBreak(start, reuseFrom int) {
	old := &previousFlow{reuseFrom, slices.Clone(l.Pages), slices.Clone(l.checkpoints)}
	l.paginateFlow(start, fieldContext{}, old)
}

func (l *DocLayout) paginateFlow(start int, fields fieldContext, old *previousFlow) {
	l.paginationPasses++
	p := paginator{DocLayout: l, fields: fields}
	if start > 0 && start < len(l.checkpoints) {
		c := l.checkpoints[start]
		l.Pages = l.Pages[:c.pages]
		page := p.page()
		page.Body, page.notes = page.Body[:c.body], page.notes[:c.notes]
		page.NoteLocations = nil
		page.noteHeight = c.noteHeight
		p.section, p.column, p.y = c.section, c.column, c.y
		p.restoreFloats()
		l.checkpoints = l.checkpoints[:start]
	} else {
		start = 0
		l.Pages = nil
		l.checkpoints = l.checkpoints[:0]
		p.newPage()
	}
	for i := start; i < len(l.doc.Body); i++ {
		page := p.page()
		l.checkpoints = append(l.checkpoints, checkpoint{
			pages: len(l.Pages), body: len(page.Body), notes: len(page.notes), section: p.section,
			column: p.column, y: p.y, noteHeight: page.noteHeight,
		})
		if old != nil && i >= old.start {
			before := old.checkpoints[i]
			if before.pages == len(l.Pages) && before.pages < len(old.pages) &&
				before.y > old.pages[before.pages-1].Margins.Top && p.y > page.Margins.Top {
				if para, ok := l.doc.Body[i].(*docx.Paragraph); ok {
					if props, _ := l.styles(para); props.PageBreakBefore {
						l.Pages = append(l.Pages, old.pages[before.pages:]...)
						l.checkpoints = append(l.checkpoints, old.checkpoints[i+1:]...)
						break
					}
				}
			}
		}
		p.advanceSection(i)
		p.block(l.doc.Body[i], []int{i}, l.doc.Body[i+1:])
	}
	l.collectHeadingPages()
	p.addEndnotes()
	if l.options.OnPage != nil && start == 0 && len(fields.headings) == 0 {
		l.options.OnPage(len(l.Pages)-1, *p.page())
	}
}

func (p *paginator) sectionProps() docx.Section {
	if p.section < len(p.doc.Sections) {
		return p.doc.Sections[p.section]
	}
	return docx.Section{Margins: [4]int{1440, 1440, 1440, 1440}}
}

func (p *paginator) advanceSection(block int) {
	old := p.section
	for p.section+1 < len(p.doc.Sections) {
		end := p.doc.Sections[p.section].EndBlock
		if end == 0 || end > block {
			break
		}
		p.section++
	}
	if p.section == old {
		return
	}
	s := p.sectionProps()
	switch s.BreakType {
	case "continuous":
		size, margins, cols := sectionGeometry(s)
		_, previousMargins, _ := sectionGeometry(p.doc.Sections[p.page().Section])
		if size == p.page().Size && margins == previousMargins && cols == p.page().Columns && s.TextDirection == p.page().TextDirection {
			return
		}
	case "oddPage":
		if len(p.Pages)%2 != 0 {
			p.newPage()
		}
	case "evenPage":
		if len(p.Pages)%2 == 0 {
			p.newPage()
		}
	}
	p.newPage()
}

func sectionGeometry(s docx.Section) (Size, Margins, int) {
	w, h := pt(s.PageWTwips), pt(s.PageHTwips)
	if w <= 0 || h <= 0 {
		w, h = 595.3, 841.9
	}
	if s.Landscape && w < h {
		w, h = h, w
	}
	m := s.Margins
	return Size{w, h}, Margins{pt(m[0]), pt(m[1]), pt(m[2]), pt(m[3])}, min(45, max(1, s.Cols))
}

func (p *paginator) newPage() {
	first := len(p.Pages) == 0 || p.page().Section != p.section
	section := p.sectionProps()
	size, margins, columns := sectionGeometry(section)
	if len(p.Pages) != 0 && p.options.OnPage != nil && len(p.fields.headings) == 0 && len(p.checkpoints) > 0 {
		p.options.OnPage(len(p.Pages)-1, *p.page())
	}
	page := Page{Size: size, Margins: margins, Columns: columns, Section: p.section, sectionStart: first, TextDirection: section.TextDirection}
	page.Margins, page.Header, page.Footer = p.pageBands(page, len(p.Pages)+1, p.fields.pages)
	p.Pages = append(p.Pages, page)
	p.y, p.column = page.Margins.Top, 0
	p.floats = nil
}

func (p *paginator) page() *Page { return &p.Pages[len(p.Pages)-1] }

func (p *paginator) columnGeometry() (x, width float64) {
	page := p.page()
	gap := pt(p.sectionProps().ColumnGapTwips)
	if gap <= 0 {
		gap = 24
	}
	body := page.bodyFlowSize().W
	if page.Columns > 1 {
		gap = min(gap, body/float64(page.Columns))
	}
	width = max(1, (body-gap*float64(page.Columns-1))/float64(page.Columns))
	return page.Margins.Left + float64(p.column)*(width+gap), width
}

func (p *paginator) advance(kind string) {
	if kind != "page" && p.column+1 < p.page().Columns {
		p.column++
		p.y = p.page().Margins.Top
		p.floats = nil
		return
	}
	p.newPage()
}

func (p *paginator) room() float64 {
	page := p.page()
	return page.Margins.Top + page.bodyFlowSize().H - p.y
}

func (p *paginator) block(b docx.Block, path []int, tail []docx.Block) {
	switch v := b.(type) {
	case *docx.Paragraph:
		p.placeParagraph(v, path, tail)
	case *docx.Table:
		p.placeTable(v, path)
	case *docx.SDT:
		for i, child := range v.Blocks {
			p.block(child, pathPlus(path, i), v.Blocks[i+1:])
		}
	}
}

func (p *paginator) material(para *docx.Paragraph, width float64, useFloats bool) paragraphMaterial {
	key := paraKey{para, width, p.labels[para]}
	var exclusions []ImageBox
	if useFloats {
		exclusions = slices.Clone(p.floats)
		for i := range exclusions {
			exclusions[i].Frame.Y -= p.y
		}
		exclusions = slices.DeleteFunc(exclusions, func(image ImageBox) bool {
			return image.Frame.Y+image.Frame.H+4 <= 0
		})
	}
	if m, ok := p.cache[key]; ok && len(exclusions) == 0 {
		return m
	}
	fields := p.fields
	fields.page = len(p.Pages)
	fields.grid = p.sectionProps().Grid
	m := p.paragraph(para, width, p.sh, fields, exclusions)
	dynamic := m.toc
	for _, inline := range para.Inlines {
		if field, ok := inline.(*docx.Field); ok {
			words := fieldWords(field.Instruction)
			dynamic = dynamic || len(words) > 0 && (words[0] == "PAGE" || words[0] == "NUMPAGES")
		}
	}
	if !dynamic && len(exclusions) == 0 {
		p.cache[key] = m
	}
	return m
}

func (p *paginator) restoreFloats() {
	x, width := p.columnGeometry()
	for _, b := range p.page().Body {
		if image, ok := b.(ImageBox); ok && image.Frame.X >= x && image.Frame.X < x+width {
			image.Frame.X -= x
			p.floats = append(p.floats, image)
		} else if cap, ok := b.(ParaBox); ok && cap.DropCap && cap.X >= x && cap.X < x+width {
			p.floats = append(p.floats, capExclusion(cap, x))
		}
	}
}

func fieldText(page, pages int) fieldContext { return fieldContext{page: page, pages: pages} }

func (l *DocLayout) decoratePages() bool {
	stable := true
	for i := range l.Pages {
		p := &l.Pages[i]
		fields := fieldText(i+1, len(l.Pages))
		margins, header, footer := l.pageBands(*p, i+1, len(l.Pages))
		stable = stable && margins == p.Margins
		p.Header, p.Footer = header, footer
		width := max(1, p.Size.W-p.Margins.Left-p.Margins.Right)
		p.Footnotes = nil
		p.NoteLocations = slices.DeleteFunc(p.NoteLocations, func(note NoteLocation) bool { return !note.Endnote })
		y := p.Size.H - p.Margins.Bottom - p.noteHeight
		for _, key := range p.notes {
			items, h := l.noteStack(key, width, fields)
			p.NoteLocations = append(p.NoteLocations, NoteLocation{ID: key.id, Frame: Rect{X: p.Margins.Left, Y: y, W: width, H: h}})
			p.Footnotes = append(p.Footnotes, moveBoxes(items, p.Margins.Left, y)...)
			y += h
		}
	}
	return stable
}

func (l *DocLayout) pageBands(p Page, number, total int) (Margins, []Box, []Box) {
	if p.Section >= len(l.doc.Sections) {
		return p.Margins, nil, nil
	}
	section := l.doc.Sections[p.Section]
	_, margins, _ := sectionGeometry(section)
	kind := "default"
	if p.sectionStart && section.TitlePg {
		kind = "first"
	} else if number%2 == 0 && l.doc.Settings.EvenAndOddHeaders {
		kind = "even"
	}
	width := max(1, p.Size.W-margins.Left-margins.Right)
	geometry := anchorGeometry{
		page:   Rect{W: p.Size.W, H: p.Size.H},
		margin: Rect{X: margins.Left, Y: margins.Top, W: width, H: max(0, p.Size.H-margins.Top-margins.Bottom)},
	}
	fields := fieldText(number, total)
	var header, footer []Box
	if blocks := l.reference(p.Section, kind, true); len(blocks) != 0 {
		y := pt(section.HeaderTwips)
		fields.anchor = &geometry
		boxes, height := l.stack(blocks, nil, width, fields.shift(margins.Left, y))
		_, bottom := bandExtent(boxes, height, true)
		header = moveBoxes(boxes, margins.Left, y)
		margins.Top = max(margins.Top, y+bottom)
	}
	if blocks := l.reference(p.Section, kind, false); len(blocks) != 0 {
		fields.anchor = nil
		boxes, height := l.stack(blocks, nil, width, fields)
		_, bottom := bandExtent(boxes, height, false)
		y := p.Size.H - pt(section.FooterTwips) - bottom
		fields.anchor = &geometry
		boxes, height = l.stack(blocks, nil, width, fields.shift(margins.Left, y))
		top, _ := bandExtent(boxes, height, true)
		footer = moveBoxes(boxes, margins.Left, y)
		margins.Bottom = max(margins.Bottom, p.Size.H-y-top)
	}
	return margins, header, footer
}

func bandExtent(boxes []Box, height float64, includeAbsolute bool) (top, bottom float64) {
	bottom = height
	for _, box := range boxes {
		r := box.Bounds()
		switch b := box.(type) {
		case ImageBox:
			if !includeAbsolute {
				switch b.Image.AnchorY.RelativeTo {
				case "page", "margin", "topMargin", "bottomMargin", "insideMargin", "outsideMargin":
					continue
				}
			}
		case ParaBox:
			for _, image := range b.Images {
				top = min(top, r.Y+image.Frame.Y)
				bottom = max(bottom, r.Y+image.Frame.Y+image.Frame.H)
			}
		}
		top = min(top, r.Y)
		bottom = max(bottom, r.Y+r.H)
	}
	return
}

func (l *DocLayout) reference(section int, kind string, header bool) []docx.Block {
	for i := section; i >= 0 && i < len(l.doc.Sections); i-- {
		section := l.doc.Sections[i]
		if header {
			if id := section.HeaderRefs[kind]; id != "" {
				return l.doc.Headers[id]
			}
		} else if id := section.FooterRefs[kind]; id != "" {
			return l.doc.Footers[id]
		}
	}
	if kind == "even" {
		return l.reference(section, "default", header)
	}
	return nil
}

func (l *DocLayout) collectHeadingPages() {
	index := map[string]int{}
	figures := map[string]int{}
	entries := map[string][]int{}
	for i, h := range l.Headings {
		index[pathKey(h.Path)] = i
		l.Headings[i].Page = 0
	}
	for i, entry := range l.figures {
		figures[pathKey(entry.path)] = i
		l.figures[i].page = 0
	}
	for i, entry := range l.indexEntries {
		key := pathKey(entry.path)
		entries[key] = append(entries[key], i)
		l.indexEntries[i].page = 0
	}
	var collect func([]Box, int)
	collect = func(boxes []Box, page int) {
		for _, b := range boxes {
			switch x := b.(type) {
			case ParaBox:
				key := pathKey(x.Path)
				if i, found := index[key]; found && l.Headings[i].Page == 0 {
					l.Headings[i].Page = page
				}
				if i, found := figures[key]; found && l.figures[i].page == 0 {
					l.figures[i].page = page
				}
				for _, i := range entries[key] {
					entry := &l.indexEntries[i]
					if len(x.Lines) > 0 && x.Lines[0].Start <= entry.offset && x.Lines[len(x.Lines)-1].End >= entry.offset {
						entry.page = page
					}
				}
			case TableBox:
				for _, cell := range x.Cells {
					collect(cell.Content, page)
				}
			}
		}
	}
	if len(index)+len(figures)+len(entries) != 0 {
		for i, p := range l.Pages {
			collect(p.Body, i+1)
		}
	}
}

func pathKey(path []int) string {
	var b []byte
	for _, i := range path {
		b = strconv.AppendInt(b, int64(i), 10)
		b = append(b, '/')
	}
	return string(b)
}
