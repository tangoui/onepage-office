package shell

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/pdf/perftrace"
	"onepage-office/internal/core/textformat"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

type wordDocument struct {
	fontsReplaced     atomic.Bool
	watermark         wordWatermark
	border            wordBorderDialog
	editor            *docview.Editor
	firstPage         *layout.Page
	pageGeometry      wordGeometryCache
	focus             ui.ID
	page, dragPage    int
	dragging          bool
	scrollX, scrollY  float32
	pageEdits         []*ui.Signal[struct{}]
	modelRevision     *ui.Signal[struct{}]
	wordCountRevision *ui.Signal[struct{}]
	viewportRevision  *ui.Signal[struct{}]
	pageRevision      *ui.Signal[struct{}]
	jump              bool
	jumpPage          int
	jumpOffset        float32
	blinkStart        time.Time
	origin            os.FileInfo
	textFormat        textformat.Format
	textEncoding      textformat.Encoding
	imageCache        map[*docx.Image]image.Image
	format            wordFormatDialog
	ruler             wordRulerDrag
	insert            wordInsertState
	smartArt          wordSmartArtEditor
	review            wordReviewState
	chinese           wordChineseState
	merge             wordMailMerge
	speech            wordSpeechState
	translation       wordTranslationState
	mode              wordViewMode
	folded            map[string]bool
	pageSetup         wordPageSettings
	pageExtras        wordPageExtras
	selectionOpen     bool
	zoomOpen          bool
	parityDialog      string
	wordViewFlags     wordViewFlags
	outlineOnRight    bool
	styleDialog       wordStyleDialog
	bookmark          wordBookmarkDialog
	cover             wordCoverDialog
	indexEntry        wordIndexDialog
	attachmentOpen    bool
	wordArt           wordArtDialog
	processDiagram    wordProcessDialog
	sideBySide        *wordSideBySide
	comparisonPreview bool
	scrollTarget      *float32
	print             pdfPrintView
}

func newWordDocument() *wordDocument {
	return newWordDocumentFor(docx.New())
}

func newWordDocumentFor(doc *docx.Document) *wordDocument {
	view := &wordDocument{review: wordReviewState{mode: layout.Markup}}
	view.wordViewFlags.tableGuides = true
	view.wordViewFlags.noteSeparator = true
	view.editor = docview.New(doc, docShaper{replaced: &view.fontsReplaced}, layout.Options{Revisions: layout.Markup})
	return view
}

func (s *Shell) activeDocument() *wordDocument {
	doc := s.ws.Active()
	if view := s.wordWindowViews[doc]; view != nil {
		return view
	}
	view, _ := doc.Payload.(*wordDocument)
	return view
}

func (s *Shell) openDocument(name string) {
	path, err := filepath.Abs(name)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	if tab := s.ws.FindPath(path); tab != nil && tab.Payload != nil {
		s.ws.Activate(tab.ID)
		s.addRecent(path)
		return
	}
	post := s.pdf.post
	if s.docOpen == nil {
		s.docOpen = make(map[string]bool)
	}
	if s.docOpen[path] {
		return
	}
	s.docOpen[path] = true
	complete := func(view *wordDocument, err error) {
		delete(s.docOpen, path)
		if err != nil {
			widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
			return
		}
		tab, err := s.ws.Open(path)
		if err != nil {
			widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
			return
		}
		tab.Payload = view
		s.addRecent(tab.Path)
	}
	work := func() {
		ctx := perftrace.WithObserver(context.Background(), s.frameObserve)
		parse := perftrace.Start(ctx, "word_parse")
		info, err := os.Stat(path)
		var d *docx.Document
		var format textformat.Format
		var encoding textformat.Encoding
		if err == nil {
			d, format, encoding, err = loadWordFile(ctx, path)
		}
		parse()
		if err != nil {
			if post != nil {
				post(func() { complete(nil, err) })
			} else {
				complete(nil, err)
			}
			return
		}
		view := &wordDocument{origin: info, textFormat: format, textEncoding: encoding, review: wordReviewState{mode: layout.Markup}}
		opt := layout.Options{Revisions: layout.Markup}
		if post != nil {
			firstPage := perftrace.Start(ctx, "word_first_page")
			opt.OnPage = func(i int, page layout.Page) {
				if i != 0 {
					return
				}
				firstPage()
				dispatched := perftrace.Start(ctx, "word_first_page_post")
				post(func() {
					dispatched()
					tab, err := s.ws.Open(path)
					if err == nil && tab.Payload == nil {
						view.firstPage = &page
						tab.Payload = view
					}
				})
			}
		}
		allPages := perftrace.Start(ctx, "word_full_layout")
		editor := docview.New(d, docShaper{replaced: &view.fontsReplaced}, opt)
		allPages()
		finish := func() {
			view.firstPage = nil
			view.editor = editor
			complete(view, nil)
		}
		if post != nil {
			post(finish)
		} else {
			finish()
		}
	}
	if post != nil {
		go work()
	} else {
		work()
	}
}

func (v *wordDocument) pages() []layout.Page {
	if v.editor != nil {
		return v.editor.VisibleLayout().Pages
	}
	if v.firstPage != nil {
		return []layout.Page{*v.firstPage}
	}
	return nil
}

func (s *Shell) drawWordDocument(c *ui.Context, tab *workspace.Doc, view *wordDocument) {
	formSignal(&view.modelRevision).Get(c)
	tab.ObserveZoom(c)
	p := s.palette()
	sidebar := s.aiSidebarWidth(c, tab)
	width := c.Size().W
	if sidebar > 0 {
		width -= sidebar + 1
	}
	left, right, _ := s.paperGeometry(width, tab.Kind)
	if view.editor != nil && view.wordViewFlags.taskPane {
		right = min(264, c.Size().W*.34)
	}
	height := c.Size().H - theme.TabBarHeight - theme.MenuBarHeight - theme.StatusBarHeight
	if !s.collapsed {
		height -= theme.RibbonHeight
	}
	if view.wordViewFlags.fullScreen {
		left, right, height, sidebar = 0, 0, c.Size().H-36, 0
		width = c.Size().W
	}
	if view.speech.open {
		s.drawWordSpeech(c, view)
		height -= 44
	}
	if view.sideBySide != nil && !view.wordViewFlags.fullScreen {
		s.drawWordSideBySide(c, tab, view, height)
	} else if view.review.sources.mode != 0 && !view.wordViewFlags.fullScreen {
		s.drawWordComparisonSources(c, tab, view, height)
	} else {
		ui.Row(c, func() {
			if left > 0 && !view.outlineOnRight {
				s.drawWordOutline(c, view, left)
				ui.Div(c, uilayout.W(1), uilayout.Shrink(0)).Bg(p.Line)
			}
			// Subtract the 1 px dividers too, or the pages end up a pixel wider
			// than the viewport and a horizontal scrollbar appears.
			width := width - left - right
			if left > 0 {
				width--
			}
			if right > 0 {
				width--
			}
			ui.Column(c, func() {
				if view.mode == wordOutline {
					s.drawWordOutlineMode(c, view)
					return
				}
				if s.flags["ruler"] && view.mode == wordPage {
					s.drawWordRuler(c, view, width, float32(tab.Zoom)/100)
				}
				s.drawWordPages(c, tab, view, width, height)
			}, uilayout.Grow(1), uilayout.MinW(0), uilayout.MinH(0)).Bg(p.Desk)
			if left > 0 && view.outlineOnRight {
				ui.Div(c, uilayout.W(1), uilayout.Shrink(0)).Bg(p.Line)
				s.drawWordOutline(c, view, left)
			}
			if right > 0 {
				ui.Div(c, uilayout.W(1), uilayout.Shrink(0)).Bg(p.Line)
				if view.wordViewFlags.taskPane && view.editor != nil {
					s.drawWordTaskPane(c, view, right)
				} else {
					s.drawWordComments(c, view, right)
				}
			}
			if sidebar > 0 {
				s.drawAISidebar(c, tab, sidebar)
			}
		}, uilayout.Grow(1), uilayout.MinH(0)).Bg(p.Panel)
	}
	if view.editor != nil {
		s.drawWordFormatDialogs(c, view)
		s.drawWordStyleDialog(c, view)
		s.drawWordBookmark(c, view)
		s.drawWordCover(c, view)
		s.drawWordIndexDialog(c, view)
		s.drawWordAttachments(c, view)
		s.drawWordArtDialog(c, view)
		s.drawWordProcessDialog(c, view)
		s.drawWordBorder(c, view)
		s.drawWordPageExtras(c, view)
		s.drawWordSelectionPane(c, view)
		s.drawWordWatermark(c, view)
		s.drawWordInsertDialogs(c, view)
		s.drawWordIconGallery(c, view)
		s.drawWordSmartArtEditor(c, view)
		s.drawWordReviewDialogs(c, view)
		s.drawWordParityDialog(c, view)
		s.drawWordChinese(c, view)
		s.drawWordMailMerge(c, view)
		s.drawWordTranslation(c, view)
		s.drawWordPageSettings(c, view)
		s.drawWordZoom(c, view)
	}
}

type wordPageGeometry struct {
	x, y, w, h, scale float32
}

type wordGeometryCache struct {
	positions                       []wordPageGeometry
	width, zoom, contentW, contentH float32
	twoPages                        bool
}

func (v *wordGeometryCache) get(pages []layout.Page, width, zoom float32, twoPages bool) ([]wordPageGeometry, float32, float32) {
	if len(v.positions) == len(pages) && v.width == width && v.zoom == zoom && v.twoPages == twoPages {
		same := true
		for i, page := range pages {
			pos := v.positions[i]
			if pos.w != float32(page.Size.W)*zoom || pos.h != float32(page.Size.H)*zoom {
				same = false
				break
			}
		}
		if same {
			return v.positions, v.contentW, v.contentH
		}
	}
	v.positions, v.contentW, v.contentH = wordPagePositions(pages, width, zoom, twoPages)
	v.width, v.zoom, v.twoPages = width, zoom, twoPages
	return v.positions, v.contentW, v.contentH
}

func wordPagePositions(pages []layout.Page, width, zoom float32, twoPages bool) ([]wordPageGeometry, float32, float32) {
	columns := 1
	if twoPages {
		columns = 2
	}
	positions := make([]wordPageGeometry, len(pages))
	for i, page := range pages {
		positions[i] = wordPageGeometry{w: float32(page.Size.W) * zoom, h: float32(page.Size.H) * zoom, scale: zoom}
	}
	const gap = 18
	rowWidth := func(row []wordPageGeometry) float32 {
		if len(row) == 2 {
			return row[0].w + gap + row[1].w
		}
		return row[0].w
	}
	w := width
	for i := 0; i < len(positions); i += columns {
		w = max(w, 40+rowWidth(positions[i:min(i+columns, len(positions))]))
	}
	y := float32(24)
	for i := 0; i < len(positions); i += columns {
		row := positions[i:min(i+columns, len(positions))]
		x, height := (w-rowWidth(row))/2, float32(0)
		for j := range row {
			row[j].x, row[j].y = x, y
			x += row[j].w + gap
			height = max(height, row[j].h)
		}
		y += height + gap
	}
	return positions, w, y + 22
}

type wordPageProps struct {
	shell    *Shell
	view     *wordDocument
	index    int
	geometry wordPageGeometry
	caret    layout.Rect
	body     *layout.Box
}

func drawPageRegion(c *ui.Context, props wordPageProps) {
	s, v, i, g, caret := props.shell, props.view, props.index, props.geometry, props.caret
	if wordPageSignals {
		widget.Observe(c)
		formSignal(&v.viewportRevision).Get(c)
		formSignal(&v.modelRevision).Get(c)
		for len(v.pageEdits) <= i {
			v.pageEdits = append(v.pageEdits, nil)
		}
		formSignal(&v.pageEdits[i]).Get(c)
	}
	page := v.pages()[i]
	box := ui.StackBox(c, func() {
		if c.A11yEnabled() {
			drawAccessibleWordBoxes(c, page.Header, g.scale)
			drawAccessibleWordBoxes(c, page.Body, g.scale)
			drawAccessibleWordBoxes(c, page.Footnotes, g.scale)
			drawAccessibleWordBoxes(c, page.Footer, g.scale)
		}
	}, uilayout.Abs(g.x, g.y, uilayout.Unset, uilayout.Unset), uilayout.Size(g.w, g.h))
	if c.A11yEnabled() {
		box.Semantics(a11y.RoleGroup, "")
	}
	paper := s.palette().Paper
	if v.wordViewFlags.eyeProtection {
		paper = wordColor("DFECD9", paper)
	}
	if v.mode == wordWeb || paper.A != 255 {
		box.Bg(paper)
		if v.mode != wordWeb {
			box.Shadow(paperShadow())
		}
	} else {
		box.Paint(func(l *paint.List, r geom.Rect) {
			paintExposedPaperShadow(l, r, c.Size(), c.PixelScale(), 0, paperShadow())
			l.Fill(r, geom.Rad(0), paper)
		})
	}
	s.drawWordPage(c, v, i, page, g, box, caret)
	if !v.comparisonPreview {
		s.drawWordNoteLinks(c, v, page, g, i)
		s.drawWordInlineHeader(c, v, i, page, g)
	}
}

func (s *Shell) drawWordPages(c *ui.Context, tab *workspace.Doc, v *wordDocument, width, height float32) {
	formSignal(&v.viewportRevision).Get(c)
	tab.ObserveZoom(c)

	if s.flags["ruler"] && v.mode == wordPage && v.sideBySide == nil {
		height -= 22
	}
	if v.mode == wordWeb && v.editor != nil {
		v.editor.SetWebWidth(float64(min(960, width-40)) * 100 / float64(tab.Zoom))
	}
	pages := v.pages()
	twoPages := v.wordViewFlags.twoPages && v.mode == wordPage
	positions, w, h := v.pageGeometry.get(pages, width, float32(tab.Zoom)/100, twoPages)
	caretPage := -1
	var visibleCaret layout.Rect
	if v.editor != nil && v.focus != 0 && c.Focused() == v.focus {
		elapsed := max(time.Duration(0), c.Now().Sub(v.blinkStart))
		if elapsed%time.Second < time.Second/2 {
			if page, caret, _, ok := v.editor.VisualCaret(v.editor.DisplayCaret()); ok {
				caretPage, visibleCaret = page, caret
			}
		}
		c.WakeAt(c.Now().Add(time.Second/2 - elapsed%(time.Second/2)))
	}
	lo := sort.Search(len(positions), func(i int) bool {
		page := positions[i]
		if other := i ^ 1; twoPages && other < len(positions) {
			return page.y+max(page.h, positions[other].h) >= v.scrollY
		}
		return page.y+page.h >= v.scrollY
	})
	hi := sort.Search(len(positions), func(i int) bool { return positions[i].y > v.scrollY+height })
	page := min(lo, max(0, len(positions)-1))
	if page != v.page {
		v.page = page
		formSignal(&v.pageRevision).Notify()
	}
	ui.Key(c, tab.ID, func() {
		scroll := ui.Scroll(c, func() {
			stack := ui.StackBox(c, func() {
				for i := max(0, lo-1); i < min(len(pages), hi+1); i++ {
					ui.Key(c, i, func() {
						var caret layout.Rect
						if i == caretPage {
							caret = visibleCaret
						}
						props := wordPageProps{shell: s, view: v, index: i, geometry: positions[i], caret: caret}
						if wordPageSignals {
							// Pagination reuses the body slice beyond a stable page break.
							if body := pages[i].Body; len(body) > 0 {
								props.body = &body[0]
							}
							ui.Comp(c, drawPageRegion, props)
						} else {
							drawPageRegion(c, props)
						}
					})
				}
			}, uilayout.Size(w, h), uilayout.Shrink(0))
			if !v.comparisonPreview {
				stack.Semantics(a11y.RoleTextbox, i18n.T("word.documentEditingArea")).A11yState(a11y.Multiline)
				if stack.Focusable(input.CursorText).FocusVisible() {
					stack.Border(2, popupFocusColor(c))
				}
				v.focus = stack.ID()
			}
		}, uilayout.Grow(1), uilayout.MinW(0), uilayout.MinH(0)).Both()
		if v.editor != nil && !v.comparisonPreview && s.aiEnabled() && !v.editor.Selection.Empty() && !widget.ModalOpen(c) {
			if point, ok := c.ContextMenuFor(scroll.ID()); ok {
				s.openWordAIContext(c, point)
			}
		}
		if v.editor != nil && !v.comparisonPreview && c.Focused() == v.focus && !v.smartArt.editor.open {
			s.measureDraw("word_edit", func() { s.editDocumentInput(c, tab, v) })
			if page, caret, _, ok := v.editor.VisualCaret(v.editor.DisplayCaret()); ok && page < len(positions) {
				g := positions[page]
				caret = pages[page].BodyDisplayRect(caret)
				if v.jump && v.jumpPage < 0 {
					top := g.y + float32(caret.Y)*g.scale
					if top < v.scrollY || top+float32(caret.H)*g.scale > v.scrollY+height {
						scroll.ScrollTo(float64(v.scrollX), float64(max(0, top-height/3)))
					}
					v.jump = false
				}
				r := scroll.Rect()
				caretRect := geom.Rect{
					X: r.X + g.x - v.scrollX + float32(caret.X)*g.scale,
					Y: r.Y + g.y - v.scrollY + float32(caret.Y)*g.scale,
					W: 1, H: float32(caret.H) * g.scale,
				}
				c.WantTextInput(caretRect)
			}
		}
		if s.aiEnabled() && v.editor != nil && !v.comparisonPreview && !v.editor.Selection.Empty() {
			if page, caret, _, ok := v.editor.VisualCaret(v.editor.Selection.Focus); ok && page < len(positions) {
				g, r := positions[page], scroll.Rect()
				caret = pages[page].BodyDisplayRect(caret)
				s.drawWordAISelection(c, v, r, geom.Rect{
					X: r.X + g.x - v.scrollX + float32(caret.X)*g.scale,
					Y: r.Y + g.y - v.scrollY + float32(caret.Y)*g.scale,
					W: 1, H: float32(caret.H) * g.scale,
				})
			}
		}
		if v.jump && v.jumpPage >= 0 && v.jumpPage < len(positions) {
			g := positions[v.jumpPage]
			scroll.ScrollTo(float64(v.scrollX), float64(max(0, g.y-24+v.jumpOffset*g.scale)))
			v.jump = false
			v.jumpOffset = 0
		}
		following := v.scrollTarget != nil
		if following {
			target := max(0, min(*v.scrollTarget, h-scroll.Rect().H))
			scroll.ScrollTo(float64(v.scrollX), float64(target))
			v.scrollTarget = nil
		}
		x, y := scroll.Offset()
		if v.scrollX != float32(x) || v.scrollY != float32(y) {
			if v.sideBySide != nil && !following && v.scrollY != float32(y) {
				v.sideBySide.follow(v, float32(y))
			}
			v.scrollX, v.scrollY = float32(x), float32(y)
			formSignal(&v.viewportRevision).Notify()
		}
	})
}

func (s *Shell) editDocumentInput(c *ui.Context, tab *workspace.Doc, v *wordDocument) {
	e := v.editor
	prefs := s.st.Settings()
	comp, cursor := c.CompositionFor(v.focus)
	e.SetComposition(comp, cursor)
	for _, event := range c.EventsFor(v.focus) {
		local := false
		switch event := event.(type) {
		case input.TextInput:
			// Keep compatibility invalidation for selection, first dirty transition,
			// formatting changes, automatic lists and multi-view edits.
			plain := tab.Dirty && comp == "" && e.Selection.Empty() && len(e.Selection.Focus.Path) == 1 &&
				!strings.ContainsAny(event.Text, " \r\n\t") && !e.Document.Settings.TrackChanges &&
				v.mode == wordPage && v.sideBySide == nil && !v.speech.open && tab.ViewCount() < 2
			font, pages, words := e.CurrentFont(), len(e.Layout.Pages), e.StatusWords()
			e.TypeWithOptions(event.Text, c.Now(), !prefs.DisableChineseQuotes, !prefs.DisableAutoLists)
			local = plain && e.Dirty() && font == e.CurrentFont() && pages == len(e.Layout.Pages)
			if local && words != e.StatusWords() {
				formSignal(&v.wordCountRevision).Notify()
			}
		case input.KeyEvent:
			if !event.Down || comp != "" {
				continue
			}
			if !s.documentKey(c, v, event) {
				continue
			}
		default:
			continue
		}
		v.speech.stop()
		tab.Dirty = e.Dirty()
		s.refreshOtherWordWindows(tab)
		v.blinkStart = c.Now()
		v.jump, v.jumpPage = true, -1
		if local {
			if wordPageSignals && len(e.Document.Headers) == 0 && len(e.Document.Footers) == 0 {
				if page, _, _, ok := e.VisualCaret(e.DisplayCaret()); ok && page >= 0 && page < len(v.pageEdits) && v.pageEdits[page] != nil {
					v.pageEdits[page].Notify()
					continue
				}
			}
			formSignal(&v.modelRevision).Notify()
		} else {
			widget.Changed(c)
		}
	}
}

func (s *Shell) documentKey(c *ui.Context, v *wordDocument, key input.KeyEvent) bool {
	e := v.editor
	shift := key.Mods.Has(input.ModShift)
	command := key.Mods.Shortcut()
	alt := key.Mods.Has(input.ModAlt)
	move := docview.Left
	switch key.Key {
	case input.KeyLeft:
		if command || alt {
			move = docview.WordLeft
		}
	case input.KeyRight:
		move = docview.Right
		if command || alt {
			move = docview.WordRight
		}
	case input.KeyUp:
		move = docview.Up
		if command || alt {
			move = docview.ParaStart
		}
	case input.KeyDown:
		move = docview.Down
		if command || alt {
			move = docview.ParaEnd
		}
	case input.KeyHome:
		move = docview.LineStart
		if command {
			move = docview.DocStart
		}
	case input.KeyEnd:
		move = docview.LineEnd
		if command {
			move = docview.DocEnd
		}
	case input.KeyPageUp:
		move = docview.PageUp
	case input.KeyPageDown:
		move = docview.PageDown
	case input.KeyEscape:
		e.CancelPainter()
		return true
	case input.KeyBackspace, input.KeyDelete:
		e.Delete(key.Key == input.KeyBackspace)
		return true
	case input.KeyEnter:
		e.Enter(shift)
		return true
	case input.KeyTab:
		if !command {
			e.Tab(shift)
			return true
		}
		return false
	case input.KeyA, input.KeyC, input.KeyX, input.KeyV:
		if !command {
			return false
		}
		switch key.Key {
		case input.KeyA:
			e.SelectAll()
		case input.KeyC, input.KeyX:
			if s := e.SelectedText(); s != "" {
				c.Window().WriteClipboard(s)
				if key.Key == input.KeyX {
					e.Delete(false)
				}
			}
		case input.KeyV:
			e.Paste(c.Window().ReadClipboard())
		}
		return true
	default:
		return false
	}
	e.Move(move, shift)
	return true
}

func (s *Shell) drawWordOutline(c *ui.Context, v *wordDocument, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() { label(c, i18n.T("word.navigation"), 11.5, p.Ink3) }, uilayout.H(40), uilayout.Middle(), uilayout.Pad(12))
		if v.editor == nil {
			return
		}
		ui.Scroll(c, func() {
			for _, h := range v.editor.Layout.Headings {
				if h.Level > 3 {
					continue
				}
				row := ui.Row(c, func() {
					info := strings.ReplaceAll(h.Text, "\u3000", "   ")
					label(c, info, 12.5, p.Ink2)
				}, uilayout.H(30), uilayout.PadSE(0, 8+max(float32(0), float32(h.Level-1))*14, 8)).
					Radius(4)
				if buttonHit(c, row, h.Text, false, p.Hover).Clicked {
					v.jump, v.jumpPage = true, h.Page-1
					widget.Changed(c)
				}
			}
		}, uilayout.Grow(1), uilayout.Padding(geom.Insets{Left: 6, Right: 6}))
	}, uilayout.W(width), uilayout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) drawWordComments(c *ui.Context, v *wordDocument, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		count := 0
		if v.editor != nil {
			count = len(v.editor.Document.Comments)
		}
		ui.Row(c, func() {
			label(c, i18n.T("ribbon.toolbar.comment"), 11.5, p.Ink3)
			ui.Div(c, uilayout.Grow(1))
			summary := fmt.Sprint(count)
			if v.editor != nil {
				if n := len(v.editor.Document.Revisions()); n > 0 {
					summary += fmt.Sprintf(i18n.T("word.revisions"), n)
				}
			}
			label(c, summary, 11.5, p.Ink3)
		}, uilayout.H(40), uilayout.Middle(), uilayout.Pad(12))
		if v.editor != nil {
			s.drawWordCommentCards(c, v)
		}
	}, uilayout.W(width), uilayout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) canTravelDocument(redo bool) bool {
	if x := s.activeXLS(); x != nil {
		if x.book == nil || x.calculating {
			return false
		}
		if redo {
			return x.book.CanRedo()
		}
		return x.book.CanUndo()
	}
	return s.activePDF() != nil || s.wordReady() || s.activePPT() != nil
}

func (s *Shell) travelDocument(redo bool) {
	if s.xlsReady() {
		s.activeXLS().travel(redo)
		return
	}
	if p := s.activePPT(); p != nil {
		if p.travel(redo) {
			p.changed(s.ws.Active())
		}
		return
	}
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		s.travelPDF(s.activePDF(), redo)
		return
	}
	if redo {
		v.editor.Redo()
	} else {
		v.editor.Undo()
	}
	s.ws.Active().Dirty = v.editor.Dirty()
	v.jump, v.jumpPage = true, -1
}

func wordStatus(tab *workspace.Doc, v *wordDocument) (left, right []string) {
	pages := i18n.T("word.calculating")
	if v.editor != nil {
		pages = fmt.Sprint(len(v.editor.Layout.Pages))
	}
	saved := i18n.T("word.saved")
	if tab.Dirty {
		saved = i18n.T("word.unsaved")
	}
	return []string{fmt.Sprintf(i18n.T("word.page"), v.page+1, pages)}, []string{saved}
}
