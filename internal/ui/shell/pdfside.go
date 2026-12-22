package shell

import (
	"context"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

type pdfAnnotation struct {
	page int
	engine.Annot
}

var pdfAnnotLabels = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"redact":    i18n.T("ribbon.toolbar.redact"),
		"highlight": i18n.T("ribbon.toolbar.highlight2"), "underline": i18n.T("ribbon.toolbar.underline"), "strike": i18n.T("ribbon.toolbar.strikethrough"), "note": i18n.T("ribbon.toolbar.stickyNote"), "ink": i18n.T("ribbon.toolbar.pen"), "rect": i18n.T("ribbon.toolbar.rectangle"), "ellipse": i18n.T("ribbon.toolbar.oval"),
		"line": i18n.T("pdf.side.line"), "arrow": i18n.T("ribbon.toolbar.arrow"), "text": i18n.T("ribbon.toolbar.textBox"), "image": i18n.T("ribbon.toolbar.pictures"), "stamp": i18n.T("pdf.side.stamp"), "link": i18n.T("pdf.side.link"),
	}
})

func (s *Shell) drawPDFSide(c *ui.Context, v *pdfDocument, width, height float32) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			for i, title := range []string{i18n.T("pdf.print.layout"), i18n.T("ribbon.toolbar.tableOfContents"), i18n.T("ribbon.toolbar.comment")} {
				ink := p.Ink3
				if i == v.SideTab {
					ink = p.Ink
				}
				tab := ui.Row(c, func() { label(c, title, 12.5, ink) }, layout.H(30), layout.PadVH(0, 9), layout.Middle()).Semantics(a11y.RoleTab, title)
				if i == v.SideTab {
					tab.A11yState(a11y.Selected).PaintOver(func(l *paint.List, r geom.Rect) {
						l.Fill(geom.R(r.X, r.Bottom()-2, r.W, 2), geom.Rad(0), p.PDF)
					})
				}
				if tab.Focusable(input.CursorPointer).Clicked {
					v.SideTab = i
					if i == 2 {
						s.loadPDFAnnots(v)
					}
					widget.Changed(c)
				}
			}
		}, layout.PadSE(6, 8, 8), layout.Gap(2))
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Key(c, v.SideTab, func() {
			switch v.SideTab {
			case 0:
				ui.Comp(c, drawThumbRegion, thumbRegion{s, v, width - 1, height})
			case 1:
				ui.Scroll(c, func() {
					if len(v.Outline) == 0 {
						label(c, i18n.T("pdf.side.noTableOfContents"), 12, p.Ink3).Layout(layout.Margin(geom.VH(16, 10)))
					}
					s.drawPDFOutline(c, v, v.Outline, 0)
				}, layout.Grow(1), layout.MinH(0), layout.Pad(6))
			case 2:
				s.drawPDFAnnots(c, v, width-1)
			}
		})
	}, layout.W(width-1), layout.Shrink(0)).Bg(p.Panel)
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
}

type thumbRegion struct {
	shell         *Shell
	view          *pdfDocument
	width, height float32
}

func drawThumbRegion(c *ui.Context, p thumbRegion) {
	widget.Observe(c)
	formSignal(&p.view.thumbRevision).Get(c)
	p.shell.measureDraw("pdf_thumbs", func() { p.shell.drawPDFThumbs(c, p.view, p.width, p.height) })
}

func (s *Shell) drawPDFThumbs(c *ui.Context, v *pdfDocument, width, height float32) {
	formSignal(&v.pageRevision).Get(c)
	p := s.palette()
	if v.fixed == nil {
		ui.Row(c, func() {
			items := []struct {
				title, icon string
				action      func()
			}{
				{i18n.T("pdf.pages.rotateLeft"), "rotate", func() { s.rotatePDFPages(v, -90) }}, {i18n.T("pdf.pages.rotateRight"), "rotate", func() { s.rotatePDFPages(v, 90) }},
				{i18n.T("pdf.pages.insertBlankPage"), "inspage", func() { s.insertPDFBlank(v) }}, {i18n.T("ribbon.toolbar.extractPages"), "extract", func() { s.openPDFExtract(v) }}, {i18n.T("ribbon.toolbar.deletePages"), "trash", func() { s.confirmPDFDelete(v) }},
			}
			for i, it := range items {
				if i == 4 {
					ui.Div(c, layout.Grow(1))
				}
				box := ui.Row(c, func() { s.symbol(c, it.icon, 15, p.Ink2) }, layout.Size(26, 26), layout.Center(), layout.Middle()).Radius(5)
				hit := buttonHit(c, box, it.title, it.action == nil, p.Hover)
				s.controlTip(c, box, hit, it.title, "", "")
				if it.action != nil && hit.Clicked {
					it.action()
					widget.Changed(c)
				}
			}
		}, layout.PadVH(6, 8), layout.Gap(4))
	}
	ui.Div(c, layout.H(1)).Bg(p.Line)
	var visible []int
	var targets []thumbTarget
	scroll := ui.Scroll(c, func() {
		y := float32(8)
		stack := ui.StackBox(c, func() {
			for i, size := range v.Sizes {
				w := float32(132)
				if v.Rotations[i]%180 != 0 {
					w = 150
				}
				h := w * float32(size[1]/size[0])
				rowH := h + 33
				if y+rowH >= v.thumbOffset-100 && y < v.thumbOffset+height+100 {
					visible = append(visible, i)
					ui.Key(c, i, func() { targets = append(targets, s.drawPDFThumb(c, v, i, y, width-20, w, h)) })
				}
				y += rowH + 6
			}
		}, layout.W(width), layout.Shrink(0))
		stack.Style(layout.H(y + 8))
	}, layout.Grow(1), layout.MinH(0))
	_, y := scroll.Offset()
	if float32(y) != v.thumbOffset {
		v.thumbOffset = float32(y)
		formSignal(&v.thumbRevision).Notify()
	}
	s.handlePDFThumbDrag(c, v, targets)
	s.requestPDFThumbs(v, visible, c.PixelScale())
}

type thumbTarget struct {
	page int
	rect geom.Rect
}

func (s *Shell) drawPDFThumb(c *ui.Context, v *pdfDocument, index int, y, width, w, h float32) thumbTarget {
	p := s.palette()
	name := fmt.Sprintf(i18n.T("pdf.pages.page"), index+1)
	row := ui.Column(c, func() {
		img := s.pdfThumb(v, index)
		thumb := ui.Div(c, layout.Size(w, h), layout.Shrink(0)).Bg(p.Paper).Radius(3)
		if img != nil {
			thumb.Semantics(a11y.RoleImage, fmt.Sprintf(i18n.T("pdf.side.pdfThumbnailForPage"), index+1))
		}
		pixelScale := c.PixelScale()
		thumb.Paint(func(l *paint.List, r geom.Rect) {
			paintPDFPaperEdge(l, r)
			if img != nil {
				drawPDFBitmap(l, img, r, pixelScale)
			}
		})
		if v.Current == index {
			thumb.PaintOver(func(l *paint.List, r geom.Rect) { l.Stroke(r, geom.Rad(3), 2, p.PDF) })
		}
		ink := p.Ink3
		if v.Current == index {
			ink = p.Ink
		}
		label(c, fmt.Sprint(index+1), 11.5, ink)
	}, layout.Abs(10, y, layout.Unset, layout.Unset), layout.W(width), layout.H(h+33), layout.AlignItems(layout.AlignCenter), layout.Gap(4), layout.PadVH(6, 4)).Radius(6).Semantics(a11y.RoleButton, name)
	if v.PageSelection[index] {
		row.Bg(p.KindSoft(s.ws.Active().Kind)).A11yState(a11y.Selected)
	}
	if v.thumbDragging && v.PageSelection[index] {
		row.Opacity(.4)
	}
	if v.thumbDragging && (index == v.thumbDrop || index == len(v.Sizes)-1 && v.thumbDrop == len(v.Sizes)) {
		row.PaintOver(func(l *paint.List, r geom.Rect) {
			y := r.Y - 3
			if v.thumbDrop == len(v.Sizes) {
				y = r.Bottom() + 2
			}
			l.Fill(geom.R(r.X+10, y, r.W-20, 3), geom.Rad(2), p.Accent)
		})
	}
	hit := row.Focusable(input.CursorDefault)
	var modifiers input.Modifiers
	selected := hit.Clicked
	if hit.Clicked {
		for _, e := range c.PointerEvents() {
			if e.Kind == input.Release {
				modifiers = e.Mods
			}
		}
	}
	for _, key := range c.KeysFor(row.ID()) {
		if key.Down && key.Key == input.KeySpace && key.Mods&(input.ModShift|input.ModCtrl|input.ModMeta) != 0 {
			selected, modifiers = true, key.Mods
		}
	}
	if selected && !v.thumbDragging {
		v.SelectPage(index, modifiers.Has(input.ModMeta) || modifiers.Has(input.ModCtrl), modifiers.Has(input.ModShift))
		widget.Changed(c)
	}
	if pos, ok := c.ContextMenuFor(row.ID()); ok {
		if !v.PageSelection[index] {
			v.PageSelection = map[int]bool{index: true}
		}
		widget.OpenMenu(c, i18n.T("pdf.print.layout"), s.pdfThumbMenu(v), pos)
	}
	return thumbTarget{index, row.Rect()}
}

func (s *Shell) handlePDFThumbDrag(c *ui.Context, v *pdfDocument, targets []thumbTarget) {
	if v.fixed != nil {
		return
	}
	for _, e := range c.PointerEvents() {
		switch e.Kind {
		case input.Press:
			if e.Button != input.ButtonLeft || widget.MenuOpen(c) {
				continue
			}
			for _, t := range targets {
				if t.rect.Contains(e.Pos) {
					v.thumbDrag, v.thumbY = t.page+1, e.Pos.Y
					break
				}
			}
		case input.Move:
			if v.thumbDrag == 0 {
				continue
			}
			if !v.thumbDragging && (e.Pos.Y-v.thumbY > 6 || v.thumbY-e.Pos.Y > 6) {
				v.thumbDragging = true
				if !v.PageSelection[v.thumbDrag-1] {
					v.PageSelection = map[int]bool{v.thumbDrag - 1: true}
				}
			}
			if !v.thumbDragging {
				continue
			}
			v.thumbDrop = -1
			for _, t := range targets {
				if t.rect.Contains(e.Pos) {
					v.thumbDrop = t.page
					if e.Pos.Y > t.rect.Y+t.rect.H/2 {
						v.thumbDrop++
					}
					break
				}
			}
			formSignal(&v.thumbRevision).Notify()
		case input.Release:
			if v.thumbDrag == 0 && !v.thumbDragging {
				continue
			}
			if v.thumbDragging && v.thumbDrop >= 0 && !v.PageSelection[v.thumbDrop] {
				s.movePDFThumbs(v, v.thumbDrag-1, v.thumbDrop)
				widget.Changed(c)
			}
			v.thumbDrag, v.thumbDragging = 0, false
			formSignal(&v.thumbRevision).Notify()
		}
	}
}

func (s *Shell) requestPDFThumbs(v *pdfDocument, pages []int, scale float32) {
	if s.pdf.post == nil {
		return
	}
	keys := make([]cache.Key, 0, len(pages))
	for _, i := range pages {
		w := float32(132)
		if v.Rotations[i]%180 != 0 {
			w = 150
		}
		keys = append(keys, cache.Key{DocID: v.id, Page: i, ScaleQ: max(1, int(w*scale*1000/float32(v.Sizes[i][0]))), Rev: v.Revision, Annotations: true, Width: pdfPixel(w, scale), Height: pdfPixel(w*float32(v.Sizes[i][1]/v.Sizes[i][0]), scale)})
	}
	if slices.Equal(keys, v.thumbs.lastKeys) {
		return
	}
	v.thumbs.lastKeys = keys
	if v.thumbs.previous == nil {
		v.thumbs.previous = make(map[int]cache.Key)
	}
	var missing []int
	for i, key := range keys {
		if _, ok := s.pdf.images.Get(key); ok {
			v.thumbs.previous[key.Page] = key
		} else {
			missing = append(missing, i)
		}
	}
	post, images := s.pdf.thumbPost, s.pdf.images
	if post == nil {
		post = s.pdf.post
	}
	v.thumbs.queue.request(80*time.Millisecond, missing, func(ctx context.Context, i int) {
		key := keys[i]
		var img *image.RGBA
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			img, err = doc.Render(ctx, key.Page, float64(key.ScaleQ)/1000, engine.RenderOpt{Annotations: true, MaxPixels: 260_000, PixelSize: image.Pt(key.Width, key.Height), SkipCache: true})
			return err
		})
		if err == nil && ctx.Err() == nil {
			post(func() {
				if !v.closed && slices.Contains(v.thumbs.lastKeys, key) {
					images.Put(key, img)
					v.thumbs.previous[key.Page] = key
					formSignal(&v.thumbRevision).Notify()
				}
			})
		}
	})
}

func (s *Shell) pdfThumb(v *pdfDocument, index int) *image.RGBA {
	if key, ok := v.thumbs.previous[index]; ok {
		img, _ := s.pdf.images.Get(key)
		return img
	}
	return nil
}

func (s *Shell) pdfThumbMenu(v *pdfDocument) []widget.MenuItem {
	if v.fixed != nil {
		return []widget.MenuItem{{Label: i18n.T("pdf.side.printSelectedPages"), Icon: "print", Run: func() { s.openPDFPrint(v, v.SelectedPages()) }}}
	}
	return []widget.MenuItem{
		{Label: i18n.T("pdf.pages.rotateRight"), Icon: "rotate", Run: func() { s.rotatePDFPages(v, 90) }}, {Label: i18n.T("pdf.pages.rotateLeft"), Icon: "rotate", Run: func() { s.rotatePDFPages(v, -90) }}, {Separator: true},
		{Label: i18n.T("pdf.annot.insertBlankPageAfter"), Icon: "inspage", Run: func() { s.insertPDFBlank(v) }}, {Label: i18n.T("pdf.pages.duplicatePage"), Icon: "dup", Run: func() { s.duplicatePDFPages(v) }},
		{Label: i18n.T("ribbon.toolbar.moveUp"), Icon: "up", Run: func() { pages := v.SelectedPages(); s.applyPDFPageOp(v, v.Session.Move(pages, max(1, pages[0]-1))) }},
		{Label: i18n.T("ribbon.toolbar.moveDown"), Icon: "down", Run: func() {
			pages := v.SelectedPages()
			s.applyPDFPageOp(v, v.Session.Move(pages, min(len(v.Sizes)+1, pages[len(pages)-1]+2)))
		}}, {Separator: true},
		{Label: i18n.T("pdf.side.extractPages"), Icon: "extract", Run: func() { s.openPDFExtract(v) }}, {Label: i18n.T("ribbon.toolbar.deletePages"), Icon: "trash", Run: func() { s.confirmPDFDelete(v) }}, {Separator: true}, {Label: i18n.T("pdf.side.printSelectedPages"), Icon: "print", Run: func() { s.openPDFPrint(v, v.SelectedPages()) }},
	}
}

func (s *Shell) movePDFThumbs(v *pdfDocument, from, before int) {
	if !v.PageSelection[from] {
		v.PageSelection = map[int]bool{from: true}
	}
	s.applyPDFPageOp(v, v.Session.Move(v.SelectedPages(), before+1))
}

func (s *Shell) rotatePDFPages(v *pdfDocument, angle int) {
	s.applyPDFPageOp(v, v.Session.Rotate(v.SelectedPages(), angle))
}
func (s *Shell) insertPDFBlank(v *pdfDocument) {
	pages := v.SelectedPages()
	s.applyPDFPageOp(v, v.Session.InsertBlank(pages[len(pages)-1]))
}

func (s *Shell) applyPDFPageOp(v *pdfDocument, err error) {
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	if rev := v.Session.Rev(); rev == v.Revision {
		return
	}
	v.renderer.queue.stop()
	v.geometryPending = false
	if v.geometryCancel != nil {
		v.geometryCancel()
	}
	v.thumbs.queue.stop()
	v.renderer.lastKeys = nil
	v.thumbs.lastKeys = nil
	clear(v.renderer.previous)
	clear(v.renderer.bitmaps)
	clear(v.thumbs.previous)
	clear(v.pageTexts)
	v.Revision = v.Session.Rev()
	v.PageSelection = nil
	v.Selection = pdfview.TextSelection{}
	v.SelectedAnnot = ""
	v.HasJump = false
	_ = v.LoadPages()
	if v.SideTab == 2 {
		s.loadPDFAnnots(v)
	}
	if v.FindOpen {
		s.findPDF(v, v.Query)
	}
	if d := s.ws.Active(); d.Payload == v {
		d.Dirty = v.Session.Dirty()
	}
}

func (s *Shell) drawPDFOutline(c *ui.Context, v *pdfDocument, items []engine.OutlineItem, depth int) {
	p := s.palette()
	for _, item := range items {
		row := ui.Row(c, func() {
			label(c, item.Title, 12.5, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
			if item.Page >= 0 {
				label(c, fmt.Sprint(item.Page+1), 11, p.Ink3)
			}
		}, layout.H(30), layout.PadSE(0, 8, 8+float32(depth)*12), layout.Gap(6), layout.Middle()).Radius(5)
		if buttonHit(c, row, item.Title, item.Page < 0, p.Hover).Clicked {
			v.JumpToBookmark(item)
			widget.Changed(c)
		}
		s.drawPDFOutline(c, v, item.Children, depth+1)
	}
}

func (s *Shell) loadPDFAnnots(v *pdfDocument) {
	if v.annotations != nil && v.annotationsRev == v.Revision {
		return
	}
	var list []pdfAnnotation
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		list = make([]pdfAnnotation, 0)
		for page := range doc.PageCount() {
			annots, err := doc.Annotations(context.Background(), page)
			if err != nil {
				return err
			}
			for _, a := range annots {
				list = append(list, pdfAnnotation{page, a})
			}
		}
		return nil
	})
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	v.annotations, v.annotationsRev = list, v.Revision
}

func (s *Shell) drawPDFAnnots(c *ui.Context, v *pdfDocument, width float32) {
	p := s.palette()
	types, authors := []ui.Option{{Label: i18n.T("pdf.side.allTypes")}}, []ui.Option{{Label: i18n.T("pdf.side.allAuthors")}}
	seenType, seenAuthor := make(map[string]bool), make(map[string]bool)
	for _, a := range v.annotations {
		if !seenType[a.Type] {
			types = append(types, ui.Option{Label: pdfAnnotLabels()[a.Type], Value: a.Type})
			seenType[a.Type] = true
		}
		if a.Author != "" && !seenAuthor[a.Author] {
			authors = append(authors, ui.Option{Label: a.Author, Value: a.Author})
			seenAuthor[a.Author] = true
		}
	}
	ui.Row(c, func() {
		ui.Select(c, v.filterTypeSignal(), types).A11yLabel(i18n.T("pdf.side.commentType")).Placeholder(i18n.T("pdf.side.allTypes")).Layout(layout.Grow(1), layout.MinW(0)).Changed()
		ui.Select(c, v.filterAuthorSignal(), authors).A11yLabel(i18n.T("pdf.side.commentAuthor")).Placeholder(i18n.T("pdf.side.allAuthors")).Layout(layout.Grow(1), layout.MinW(0)).Changed()
	}, layout.Gap(6), layout.PadVH(8, 10))
	ui.Div(c, layout.H(1)).Bg(p.Line)
	ui.Scroll(c, func() {
		shown := 0
		for _, a := range v.annotations {
			if v.filterTypeSignal().Peek() != "" && a.Type != v.filterTypeSignal().Peek() || v.filterAuthorSignal().Peek() != "" && a.Author != v.filterAuthorSignal().Peek() {
				continue
			}
			shown++
			title := pdfAnnotLabels()[a.Type]
			row := ui.Row(c, func() {
				swatch := a.Color
				// The list uses a solid stripe even when the page highlight is translucent.
				swatch.A = 255
				ui.Div(c, layout.W(4), layout.Shrink(0)).Bg(swatch).Radius(2)
				ui.Column(c, func() {
					ui.Row(c, func() {
						pdfDeskTitle(c, title, p)
						label(c, fmt.Sprintf(i18n.T("pdf.side.page"), a.page+1, a.Author), 10.5, p.Ink3).Ellipsis()
						if a.Resolved {
							label(c, i18n.T("pdf.advanced.done"), 10, p.OK)
						}
					}, layout.Gap(6), layout.Middle())
					body := a.Comment
					if body == "" {
						body = a.Contents
					}
					if body != "" {
						const fontSize, lineHeight = 12.5, 17
						bodyWidth := width - 51
						style := c.TextStyle(fontSize, text.Regular)
						style.LineHeight = lineHeight
						// Tango measures ellipsized labels at their natural width.
						// Reserve the wrapped height so replies stay below the comment.
						space := text.Measure(body, style, c.TextOpts(text.Options{MaxWidth: bodyWidth, MaxLines: 2, Ellipsis: true}))
						ui.Text(c, body).Size(fontSize).Color(p.Ink2).LineHeight(lineHeight).Lines(2).
							Layout(layout.Size(bodyWidth, space.H), layout.Shrink(0))
					}
					if a.ReplyCount > 0 {
						label(c, fmt.Sprintf(i18n.T("pdf.side.replies"), a.ReplyCount), 12, p.Ink3)
					}
				}, layout.Grow(1), layout.MinW(0), layout.Gap(2))
			}, layout.Pad(9), layout.Gap(9), layout.Stretch()).Radius(8)
			selected := v.SelectedAnnot == a.ID
			hit := buttonHit(c, row, title+i18n.T("ribbon.toolbar.comment"), false, p.Hover)
			if selected {
				row.Bg(p.AccentSoft).Border(1, p.Accent).A11yState(a11y.Selected)
			}
			if hit.Clicked {
				v.SelectedAnnot = a.ID
				if v.fixed == nil {
					s.flags["pdfRight"] = true
				}
				v.Jump(a.page, a.Rect.Min.Y, true)
				widget.Changed(c)
			}
		}
		if shown == 0 {
			label(c, i18n.T("pdf.side.noMatchingComments"), 12, p.Ink3).Layout(layout.Margin(geom.VH(16, 8)))
		}
	}, layout.Grow(1), layout.MinH(0), layout.Pad(8))
	if ui.Button(c, i18n.T("ribbon.toolbar.exportComments")).Layout(layout.Margin(geom.VH(8, 10))).Clicked() {
		v.exportOpen = true
		widget.Changed(c)
	}
}
