package shell

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

type pdfGesture struct {
	tool            string
	page            int
	start, end      engine.Point
	path            []engine.Point
	before, preview *pdfAnnotation
	resize          bool
}

func (s *Shell) interactPDFPage(c *ui.Context, v *pdfDocument, pb pdfview.PageBox, box *ui.Box) {
	if v.Reading || v.inlineText != nil || v.pdfParityDialogOpen() {
		return
	}
	tool := pdfTool(v)
	r := box.Rect()
	cursor := input.CursorDefault
	switch tool {
	case "hand":
		cursor = input.CursorGrab
	case "note", "img":
		cursor = input.CursorCopy
	case "hl", "ul", "st", "text", "typewriter", "addText":
		cursor = input.CursorText
	case "select":
		cursor = input.CursorText
		if p, ok := c.Pointer(); ok && r.Contains(p) && !v.HideAnnots && v.fixed == nil {
			if a := s.pdfAnnotAt(v, pb, r, p); a != nil {
				cursor = input.CursorMove
				if a.ID == v.SelectedAnnot && annotHandle(pb.DisplayRect(r, a.Rect)).Contains(p) {
					cursor = input.CursorResizeNWSE
				}
			}
		}
	}
	if v.colorSample != nil {
		cursor = input.CursorCopy
	}
	box.Interact(cursor)
	for _, e := range c.PointerEvents() {
		switch e.Kind {
		case input.Press:
			if e.Button != input.ButtonLeft || !r.Contains(e.Pos) || widget.MenuOpen(c) || v.annotOpen || tool == "hand" {
				continue
			}
			if v.colorSample != nil {
				s.samplePDFColor(v, pb.Index, (e.Pos.X-r.X)/r.W, (e.Pos.Y-r.Y)/r.H)
				widget.Changed(c)
				continue
			}
			start := pb.DisplayPoint(e.Pos.X-r.X, e.Pos.Y-r.Y)
			if tool == "select" && e.Clicks >= 2 && v.fixed == nil && s.pdfEditable() && s.editPDFTableAt(v, pb.Index, start) {
				widget.Changed(c)
				continue
			}
			if v.advanced.editing {
				s.openPDFOriginalText(v, pb.Index, start)
				widget.Changed(c)
				continue
			}
			var selected *pdfAnnotation
			if tool == "select" && !v.HideAnnots && v.fixed == nil {
				s.loadPDFAnnots(v)
				selected = s.pdfAnnotAt(v, pb, r, e.Pos)
			}
			if selected != nil {
				resize := v.SelectedAnnot == selected.ID && annotHandle(pb.DisplayRect(r, selected.Rect)).Contains(e.Pos)
				v.SelectedAnnot = selected.ID
				s.flags["pdfRight"] = true
				if e.Clicks >= 2 {
					if selected.Type == "text" {
						s.editPDFAnnot(v, *selected, selected.Type)
					} else if selected.Type == "link" {
						s.openPDFLink(v, *selected)
					}
					continue
				}
				v.annotGesture = &pdfGesture{tool: tool, page: pb.Index, start: start, end: start, before: selected, resize: resize}
			} else {
				v.SelectedAnnot = ""
				v.Selection = pdfview.TextSelection{}
				v.annotGesture = &pdfGesture{tool: tool, page: pb.Index, start: start, end: start, path: []engine.Point{start}}
				if tool == "select" || textMarkup(tool) {
					_ = s.pdfPageText(v, pb.Index)
				}
			}
			widget.Changed(c)
		case input.Move, input.Release:
			g := v.annotGesture
			if g == nil || g.page != pb.Index {
				continue
			}
			if e.Kind == input.Release && e.Button != input.ButtonLeft {
				continue
			}
			g.end = pb.DisplayPoint(e.Pos.X-r.X, e.Pos.Y-r.Y)
			if (g.tool == "line" || g.tool == "arrow") && e.Mods.Has(input.ModShift) {
				if math.Abs(g.end.X-g.start.X) > math.Abs(g.end.Y-g.start.Y) {
					g.end.Y = g.start.Y
				} else {
					g.end.X = g.start.X
				}
			}
			if g.tool == "pen" {
				g.path = append(g.path, g.end)
			}
			if g.before != nil && g.end != g.start {
				moved := transformPDFAnnot(g.before.Annot, engine.Point{X: g.end.X - g.start.X, Y: g.end.Y - g.start.Y}, g.resize)
				g.preview = &pdfAnnotation{g.page, moved}
			} else if (g.tool == "select" || textMarkup(g.tool)) && g.before == nil && g.end != g.start {
				v.SelectText(pb.Index, s.pdfPageText(v, pb.Index), g.start, g.end)
			}
			if e.Kind == input.Release {
				v.annotGesture = nil
				s.finishPDFGesture(v, g)
			}
			widget.Changed(c)
		}
	}
	if pos, ok := c.ContextMenuFor(box.ID()); ok {
		s.loadPDFAnnots(v)
		if a := s.pdfAnnotAt(v, pb, r, pos); a != nil && !v.HideAnnots {
			v.SelectedAnnot = a.ID
			widget.OpenMenu(c, i18n.T("ribbon.toolbar.comment"), s.pdfAnnotMenu(v, *a), pos)
		} else {
			widget.OpenMenu(c, i18n.T("pdf.annot.pdfPage"), s.pdfPageMenu(c, v, pb.Index), pos)
		}
	}
}

func (s *Shell) finishPDFGesture(v *pdfDocument, g *pdfGesture) {
	if g.tool == "stamp" {
		s.placePDFStamp(v, g.page, g.start, v.stamp)
		return
	}
	if g.before != nil {
		if g.preview != nil {
			s.updatePDFAnnot(v, *g.preview)
		}
		return
	}
	if s.finishPDFGraphic(v, g) || s.finishPDFPageContent(v, g) || s.finishPDFFieldSelection(v, g) || s.finishPDFOCRSelection(v, g) {
		return
	}
	if g.tool == "crop" {
		w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
		crop := pdfRect(g.start, g.end)
		crop.Min.X, crop.Min.Y = max(0, crop.Min.X), max(0, crop.Min.Y)
		crop.Max.X, crop.Max.Y = min(w, crop.Max.X), min(h, crop.Max.Y)
		if crop.Max.X-crop.Min.X >= 4 && crop.Max.Y-crop.Min.Y >= 4 {
			v.appearance.crop, v.appearance.cropPage, v.appearance.cropOpen = crop, g.page, true
		}
		return
	}
	a, ok := buildPDFAnnot(g.tool, g.start, g.end, g.path, v.Selection, v.toolInk, v.toolWidth)
	if !ok {
		return
	}
	if ink := v.annotationColors[g.tool]; ink.A != 0 {
		a.Color = ink
	}
	item := pdfAnnotation{g.page, a}
	switch g.tool {
	case "text", "typewriter", "link":
		s.editPDFAnnot(v, item, a.Type)
	case "img":
		if s.pdf.pickImage == nil {
			return
		}
		image, err := s.pdf.pickImage()
		if err != nil {
			s.pdfDialogError(err)
			return
		}
		item.Image = image
		s.addPDFAnnot(v, item)
	default:
		s.addPDFAnnot(v, item)
	}
	if g.tool == "redact" {
		widget.Toast(i18n.T("pdf.annot.areaMarkedForRedactionSelectApplyRedactionsTo"))
	}
	if g.tool != "pen" && g.tool != "redact" && !textMarkup(g.tool) {
		v.Tool = "select"
	}
}

func (s *Shell) pdfAnnotAt(v *pdfDocument, pb pdfview.PageBox, r geom.Rect, pos geom.Point) *pdfAnnotation {
	for i := len(v.annotations) - 1; i >= 0; i-- {
		a := v.annotations[i]
		if a.page != pb.Index {
			continue
		}
		box := pb.DisplayRect(r, a.Rect)
		if box.Contains(pos) || a.ID == v.SelectedAnnot && annotHandle(box).Contains(pos) {
			return &a
		}
	}
	return nil
}

func annotHandle(r geom.Rect) geom.Rect { return geom.R(r.Right()-2, r.Bottom()-2, 9, 9) }

func (s *Shell) paintPDFAnnots(l *paint.List, v *pdfDocument, pb pdfview.PageBox, r geom.Rect) {
	if v.HideAnnots {
		return
	}
	var selected *pdfAnnotation
	for i := range v.annotations {
		a := &v.annotations[i]
		if a.page == pb.Index && a.ID == v.SelectedAnnot {
			selected = a
			break
		}
	}
	accent := s.palette().Accent
	if g := v.annotGesture; g != nil && g.page == pb.Index {
		if g.preview != nil {
			selected = g.preview
		} else if g.before == nil && g.end != g.start && g.tool != "select" && !textMarkup(g.tool) {
			if g.tool == "crop" || g.tool == "ocrRegion" {
				l.Stroke(pb.DisplayRect(r, pdfRect(g.start, g.end)), geom.Rad(2), 2, accent)
			} else if a, ok := buildPDFAnnot(g.tool, g.start, g.end, g.path, v.Selection, v.toolInk, v.toolWidth); ok {
				if a.Type == "ink" || a.Type == "line" || a.Type == "arrow" {
					paths := a.Ink
					if a.Type != "ink" {
						paths = [][]engine.Point{a.Line[:]}
					}
					for _, path := range paths {
						for i := 1; i < len(path); i++ {
							box := pb.DisplayRect(r, engine.Rect{Min: path[i-1], Max: path[i]})
							l.Line(geom.Pt(box.X, box.Y), geom.Pt(box.Right(), box.Bottom()), float32(a.Width), a.Color)
						}
					}
				} else {
					box := pb.DisplayRect(r, a.Rect)
					l.Fill(box, geom.Rad(2), color.NRGBA{R: accent.R, G: accent.G, B: accent.B, A: 18})
					l.Stroke(box, geom.Rad(2), 1, accent)
				}
			}
		}
	}
	if selected != nil {
		box := pb.DisplayRect(r, selected.Rect)
		l.Stroke(geom.R(box.X-3, box.Y-3, box.W+6, box.H+6), geom.Rad(2), 1.5, accent)
		handle := annotHandle(box)
		l.Fill(handle, geom.Rad(5), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		l.Stroke(handle, geom.Rad(5), 1.5, accent)
	}
}

func (s *Shell) handlePDFPan(c *ui.Context, v *pdfDocument, scroll *ui.ScrollBox) {
	if pdfTool(v) != "hand" || v.Reading {
		v.panning = false
		return
	}
	box := scroll.Rect()
	scroll.Interact(input.CursorGrab)
	for _, e := range c.PointerEvents() {
		switch e.Kind {
		case input.Press:
			if e.Button == input.ButtonLeft && box.Contains(e.Pos) && !widget.MenuOpen(c) {
				v.panning = true
				v.panOrigin = e.Pos
				v.panX, v.panY = v.ScrollX, v.ScrollY
			}
		case input.Move:
			if v.panning {
				scroll.ScrollTo(float64(v.panX+v.panOrigin.X-e.Pos.X), float64(v.panY+v.panOrigin.Y-e.Pos.Y))
				widget.Changed(c)
			}
		case input.Release:
			v.panning = false
		}
	}
}

func (s *Shell) addPDFAnnot(v *pdfDocument, a pdfAnnotation) {
	id, err := v.Session.AddAnnot(context.Background(), a.page, a.Annot)
	if err != nil {
		widget.Toast(err.Error())
		return
	}
	v.SelectedAnnot = id
	s.flags["pdfRight"] = true
	v.Selection = pdfview.TextSelection{}
	s.refreshPDFAnnots(v)
}

func (s *Shell) updatePDFAnnot(v *pdfDocument, a pdfAnnotation) {
	if err := v.Session.UpdateAnnot(context.Background(), a.page, a.Annot); err != nil {
		widget.Toast(err.Error())
		return
	}
	s.refreshPDFAnnots(v)
}

func (s *Shell) deletePDFAnnot(v *pdfDocument, id string) {
	for _, a := range v.annotations {
		if a.ID != id {
			continue
		}
		if err := v.Session.DeleteAnnot(context.Background(), a.page, id); err != nil {
			widget.Toast(err.Error())
			return
		}
		v.SelectedAnnot = ""
		s.refreshPDFAnnots(v)
		widget.Toast(i18n.T("pdf.annot.commentDeletedPress") + keys.Label("⌘Z", s.chrome) + i18n.T("pdf.annot.toUndo"))
		return
	}
}

func (s *Shell) refreshPDFAnnots(v *pdfDocument) {
	v.Revision = v.Session.Rev()
	s.loadPDFAnnots(v)
	if d := s.ws.Active(); d.Payload == v {
		d.Dirty = v.Session.Dirty()
	}
}

type pdfInlineText struct {
	annotation pdfAnnotation
	focus      bool
	field      ui.ID
	valueState *ui.Signal[string]
}

func (d *pdfInlineText) valueSignal() *ui.Signal[string] {
	return formSignal(&d.valueState)
}

func (s *Shell) editPDFAnnot(v *pdfDocument, a pdfAnnotation, mode string) {
	if mode == "text" {
		v.inlineText = &pdfInlineText{annotation: a, focus: true, valueState: ui.NewSignal[string](a.Contents)}
		v.annotGesture = nil
		return
	}
	v.annotDraft = &a
	v.annotOpen = true
	v.annotLinkType = "url"
	v.annotEditor = a.URI
	if a.Destination > 0 {
		v.annotLinkType = "page"
		v.annotEditor = strconv.Itoa(a.Destination)
	}
	if v.annotEditor == "" {
		v.annotEditor = "https://"
	}
}

func (s *Shell) drawPDFInlineText(c *ui.Context, v *pdfDocument) {
	edit := v.inlineText
	if edit == nil || edit.annotation.page >= len(v.Layout.Pages) {
		return
	}
	page := v.Layout.Pages[edit.annotation.page]
	rect := page.DisplayRect(geom.R(page.X, page.Y, page.W, page.H), edit.annotation.Rect)
	ui.Key(c, "pdf-inline-text", func() {
		field := ui.TextArea(c, edit.valueSignal()).A11yLabel(i18n.T("pdf.annot.editTextBoxComment")).Rows(1).
			Layout(layout.Abs(rect.X, rect.Y, layout.Unset, layout.Unset), layout.Size(max(50, rect.W), max(28, rect.H)))
		field.Changed()
		edit.field = field.ID()
		if edit.focus {
			c.SetFocus(field.ID())
			edit.focus = false
			widget.Changed(c)
		}
		field.Changed()
	})
}

func (s *Shell) finishPDFInlineText(v *pdfDocument) {
	edit := v.inlineText
	if edit == nil {
		return
	}
	v.inlineText = nil
	a := edit.annotation
	if a.ID == "" {
		if strings.TrimSpace(edit.valueSignal().Peek()) != "" {
			a.Contents = edit.valueSignal().Peek()
			s.addPDFAnnot(v, a)
		}
	} else if a.Contents != edit.valueSignal().Peek() {
		a.Contents = edit.valueSignal().Peek()
		s.updatePDFAnnot(v, a)
	}
}

func (s *Shell) drawPDFAnnotDialog(c *ui.Context, v *pdfDocument) {
	if v.deleteAllAnnots {
		widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.review.deleteAllComments"), OK: i18n.T("ribbon.toolbar.delete"), Width: 400, Centered: true,
			Body: func(c *ui.Context, _ int) {
				label(c, fmt.Sprintf(i18n.T("pdf.annot.deleteAllComments"), len(v.annotations)), 13, s.palette().Ink).Layout(layout.Pad(16))
			},
			OnOK: func() bool {
				for _, a := range v.annotations {
					if err := v.Session.DeleteAnnot(context.Background(), a.page, a.ID); err != nil {
						widget.Toast(err.Error())
						break
					}
				}
				v.SelectedAnnot = ""
				s.refreshPDFAnnots(v)
				return true
			}}, &v.deleteAllAnnots)
	}
	if !v.annotOpen || v.annotDraft == nil {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("ribbon.toolbar.addLink"), Width: 420, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			bindField(c, &v.annotLinkType, func(signal *ui.Signal[string]) *ui.SelectW {
				// TODO(signals-field)
				return ui.Select(c, signal, []ui.Option{{Label: i18n.T("pdf.annot.webAddress"), Value: "url"}, {Label: i18n.T("pdf.annot.pageInThisFile"), Value: "page"}}).A11yLabel(i18n.T("pdf.annot.linkTo"))
			})
			bindField(c, &v.annotEditor, func(signal *ui.Signal[string]) *ui.InputW {
				// TODO(signals-field)
				return ui.Input(c, signal).A11yLabel(i18n.T("word.insert.address")).Placeholder(i18n.T("word.insert.address"))
			})
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		a := *v.annotDraft
		value := strings.TrimSpace(v.annotEditor)
		a.Destination, a.URI = 0, ""
		if v.annotLinkType == "page" {
			page, err := strconv.Atoi(value)
			if err != nil || page < 1 || page > len(v.Sizes) {
				widget.Toast(i18n.T("pdf.annot.invalidPageRange"))
				return false
			}
			a.Destination = page
		} else {
			u, err := url.Parse(value)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				widget.Toast(i18n.T("pdf.annot.enterAValidWebAddress"))
				return false
			}
			a.URI = value
		}
		if a.ID == "" {
			s.addPDFAnnot(v, a)
		} else {
			s.updatePDFAnnot(v, a)
		}
		return true
	}}, &v.annotOpen)
}

func (s *Shell) pdfAnnotMenu(v *pdfDocument, a pdfAnnotation) []widget.MenuItem {
	var items []widget.MenuItem
	done := i18n.T("pdf.annot.markAsDone")
	if a.Resolved {
		done = i18n.T("pdf.annot.reopen")
	}
	if a.Type == "text" {
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.editText"), Icon: "text", Run: func() { s.editPDFAnnot(v, a, "text") }})
	}
	if a.Type == "link" {
		items = append(items, widget.MenuItem{Label: i18n.T("pdf.annot.editLink"), Icon: "link", Run: func() { s.editPDFAnnot(v, a, "link") }}, widget.MenuItem{Label: i18n.T("pdf.annot.openLink"), Icon: "open", Run: func() { s.openPDFLink(v, a) }})
	}
	return append(items,
		widget.MenuItem{Label: i18n.T("ribbon.toolbar.copy"), Icon: "copy", Run: func() {
			a.ID = ""
			a.Annot = transformPDFAnnot(a.Annot, engine.Point{X: 12, Y: 12}, false)
			s.addPDFAnnot(v, a)
		}},
		widget.MenuItem{Label: done, Icon: "check", Run: func() {
			a.Resolved = !a.Resolved
			s.updatePDFAnnot(v, a)
		}}, widget.MenuItem{Separator: true},
		widget.MenuItem{Label: i18n.T("ribbon.toolbar.delete"), Icon: "trash", Shortcut: "⌫", Run: func() { s.deletePDFAnnot(v, a.ID) }},
	)
}

func (s *Shell) openPDFLink(v *pdfDocument, a pdfAnnotation) {
	if a.Destination > 0 {
		v.Jump(a.Destination-1, 0, false)
		return
	}
	if a.URI != "" && s.pdf.openURL != nil {
		if err := s.pdf.openURL(a.URI); err != nil {
			widget.Toast(err.Error())
		}
	}
}

func (s *Shell) pdfPageMenu(c *ui.Context, v *pdfDocument, page int) []widget.MenuItem {
	if v.fixed != nil {
		return []widget.MenuItem{
			{Label: i18n.T("pdf.annot.copyText"), Icon: "copy", Shortcut: "⌘C", Disabled: v.Selection.Text == "", Run: func() { copyPDFSelection(v, c.Window().WriteClipboard) }},
			{Label: i18n.T("shell.filemenu.print"), Icon: "print", Shortcut: "⌘P", Run: func() { s.openPDFPrint(v, []int{page + 1}) }},
			{Label: i18n.T("shell.properties.documentProperties"), Icon: "info", Run: func() { v.infoOpen = true }},
		}
	}
	return []widget.MenuItem{
		{Label: i18n.T("pdf.annot.copyText"), Icon: "copy", Shortcut: "⌘C", Disabled: v.Selection.Text == "", Run: func() { copyPDFSelection(v, c.Window().WriteClipboard) }},
		{Label: i18n.T("pdf.annot.highlightSelectedText"), Icon: "hl", Disabled: v.Selection.Text == "", Run: func() {
			if a, ok := buildPDFAnnot("hl", engine.Point{}, engine.Point{}, nil, v.Selection, v.toolInk, v.toolWidth); ok {
				s.addPDFAnnot(v, pdfAnnotation{v.Selection.Page, a})
			}
		}},
		{Separator: true},
		{Label: i18n.T("pdf.annot.selectTool"), Icon: "select", Checked: pdfTool(v) == "select", Run: func() { s.setPDFTool(v, "select") }},
		{Label: i18n.T("pdf.annot.handTool"), Icon: "hand", Checked: pdfTool(v) == "hand", Run: func() { s.setPDFTool(v, "hand") }},
		{Label: i18n.T("pdf.annot.addStickyNote"), Icon: "note", Run: func() { s.setPDFTool(v, "note") }},
		{Label: i18n.T("pdf.annot.addTextBox"), Icon: "textbox", Run: func() { s.setPDFTool(v, "text") }},
		{Separator: true},
		{Label: fmt.Sprintf(i18n.T("pdf.annot.rotatePage"), page+1), Icon: "rotate", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("pdf.annot.90Clockwise"), Run: func() { s.applyPDFPageOp(v, v.Session.Rotate([]int{page + 1}, 90)) }},
				{Label: i18n.T("pdf.annot.90Counterclockwise"), Run: func() { s.applyPDFPageOp(v, v.Session.Rotate([]int{page + 1}, -90)) }},
			}
		}},
		{Label: i18n.T("pdf.annot.insertBlankPageAfter"), Icon: "inspage", Run: func() { s.applyPDFPageOp(v, v.Session.InsertBlank(page+1)) }},
		{Label: fmt.Sprintf(i18n.T("pdf.annot.extractPage"), page+1), Icon: "extract", Run: func() {
			v.pagesDialog = pdfPagesDialog{extractOpen: true, form: ui.NewSignal(pdfPagesDialogFormValues{rangeText: strconv.Itoa(page + 1)})}
		}},
		{Label: fmt.Sprintf(i18n.T("pdf.annot.deletePage"), page+1), Icon: "delpage", Disabled: len(v.Sizes) <= 1, Run: func() {
			v.pagesDialog = pdfPagesDialog{deleteOpen: true, pages: []int{page + 1}}
		}},
		{Separator: true},
		{Label: i18n.T("shell.filemenu.print"), Icon: "print", Shortcut: "⌘P", Run: func() { s.openPDFPrint(v, []int{page + 1}) }},
		{Label: i18n.T("shell.properties.documentProperties"), Icon: "info", Run: s.openDocumentProperties},
	}
}
