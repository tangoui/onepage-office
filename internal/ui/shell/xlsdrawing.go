package shell

import (
	"bytes"
	"image"
	"image/color"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/slidepaint"
	"onepage-office/internal/ui/widget"
)

type xlsObjectDialog struct {
	open, vertical bool
	label, value   string
	sheet          string
	at             sheet.Ref
}

func (x *xlsDocument) insertXLSSymbol(name string, at sheet.Ref, symbol string) error {
	ws := x.book.Sheet(name)
	cell := ws.Cell(at.Row, at.Col)
	cell.Formula = ""
	cell.Value = sheet.Value{Kind: sheet.String, Str: xlsCellText(cell.Value) + symbol}
	if err := x.mutate(sheet.SetCells{Sheet: name, At: at, Cells: [][]sheet.Cell{{cell}}}); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

func (x *xlsDocument) openXLSObject(label string) {
	ws, view := x.current()
	dd := xlsObjectDialog{open: true, label: label, sheet: ws.Name(), at: view.Active()}
	switch label {
	case i18n.T("ribbon.toolbar.link"):
		dd.value = x.book.SheetLink(dd.sheet, dd.at)
	case i18n.T("ribbon.toolbar.comment"):
		dd.value = x.book.SheetNote(dd.sheet, dd.at)
	}
	x.objectDialog = dd
}

func (s *Shell) drawXLSObjectDialog(c *ui.Context, x *xlsDocument) {
	d := &x.objectDialog
	widget.Dialog(c, &widget.DialogSpec{Title: d.label, Width: 414, Body: func(c *ui.Context, _ int) {
		ui.Column(c, func() {
			if d.label == i18n.T("ribbon.toolbar.link") {
				bindField(c, &d.value, func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).Placeholder(i18n.T("word.insert.address")).A11yLabel(i18n.T("word.insert.address"))
				})
			} else if d.label == i18n.T("sheet.dropdown.moreSymbols") {
				for _, group := range []string{"αβγδεθλμπσφω", "∑∏∫∂∇≠≈∈∉⊂⊆∅", "←↑→↓↔⇒⇔✓✕■□●○", "€£¥₹₩¢©®™§¶"} {
					ui.Row(c, func() {
						for _, symbol := range group {
							if ui.Button(c, string(symbol)).Clicked() {
								d.value = string(symbol)
								widget.Changed(c)
							}
						}
					}, layout.Gap(3))
				}
				bindField(c, &d.value, func(signal *ui.Signal[string]) *ui.InputW {
					// TODO(signals-field)
					return ui.Input(c, signal).A11yLabel(d.label)
				})

			} else {
				bindField(c, &d.value, func(signal *ui.Signal[string]) *ui.TextAreaW {
					// TODO(signals-field)
					return ui.TextArea(c, signal).Placeholder(i18n.T("sheet.drawing.enterText")).A11yLabel(d.label).Rows(3)
				})
			}
		}, layout.Pad(16))
	}, OnOK: func() bool {
		var err error
		switch d.label {
		case i18n.T("ribbon.toolbar.link"):
			err = x.mutate(sheet.SetSheetLink{Sheet: d.sheet, At: d.at, Target: d.value})
		case i18n.T("ribbon.toolbar.comment"):
			err = x.mutate(sheet.SetSheetNote{Sheet: d.sheet, At: d.at, Text: d.value})
		case i18n.T("ribbon.toolbar.textBox"):
			err = x.mutate(sheet.InsertSheetShape{Sheet: d.sheet, At: d.at, Preset: "rect", Text: d.value, TextBox: true, Vertical: d.vertical})
		case i18n.T("sheet.dropdown.moreSymbols"):
			symbol := strings.TrimSpace(d.value)
			if r, size := utf8.DecodeRuneInString(symbol); size == 0 || size != len(symbol) || !unicode.IsGraphic(r) {
				return false
			}
			err = x.insertXLSSymbol(d.sheet, d.at, symbol)
		}
		xlsToast(err)
		return err == nil
	}}, &d.open)
}

func (s *Shell) insertXLSImage(x *xlsDocument) {
	if s.pdf.pickImage == nil {
		return
	}
	data, err := s.pdf.pickImage()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	ws, v := x.current()
	xlsToast(x.mutate(sheet.InsertSheetPicture{Sheet: ws.Name(), At: v.Active(), Data: data}))
}

func (s *Shell) xlsObjectMenu(x *xlsDocument, title string) []widget.MenuItem {
	ws, view := x.current()
	at := view.Active()
	switch title {
	case i18n.T("ribbon.toolbar.pictures"):
		return []widget.MenuItem{
			{Label: i18n.T("word.insert.thisDevice"), Icon: "image", Run: func() { s.insertXLSImage(x) }},
			{Label: i18n.T("sheet.dropdown.batchPictures"), Icon: "image", Run: func() { xlsToast(s.insertXLSPictures(x, false)) }},
			{Label: i18n.T("sheet.dropdown.picturesToPDF"), Icon: "pdf", Run: func() { xlsToast(s.insertXLSPictures(x, true)) }},
		}
	case i18n.T("sheet.m6.sparkline"):
		var items []widget.MenuItem
		for _, option := range []struct {
			key  string
			kind sheet.SparklineKind
		}{{"sheet.m6.line", sheet.SparklineLine}, {"sheet.m6.column", sheet.SparklineColumn}, {"sheet.m6.winLoss", sheet.SparklineWinLoss}} {
			items = append(items, widget.MenuItem{Label: i18n.T(option.key), Icon: "xls-sparkline", Run: func() {
				_, err := x.runXLSOrganize("x:sparkline")
				if err == nil {
					x.advanced.organize.choice = string(option.kind)
				}
				xlsToast(err)
			}})
		}
		return items
	case i18n.T("ribbon.toolbar.textBox"):
		return []widget.MenuItem{
			{Label: i18n.T("word.insert.horizontalTextBox"), Icon: "textbox", Run: func() { x.openXLSObject(title) }},
			{Label: i18n.T("word.insert.verticalTextBox"), Icon: "textbox", Run: func() {
				x.openXLSObject(title)
				x.objectDialog.vertical = true
			}},
		}
	case i18n.T("ribbon.toolbar.symbol"):
		var entries []widget.MenuItem
		for _, symbol := range []string{"©", "®", "™", "°", "×", "÷", "±", "≤", "≥", "√", "∞", "π", "¥", "€", "→", "★"} {
			entries = append(entries, widget.MenuItem{Label: symbol, Run: func() {
				xlsToast(x.insertXLSSymbol(ws.Name(), at, symbol))
			}})
		}
		return append(entries, widget.MenuItem{Separator: true},
			widget.MenuItem{Label: i18n.T("sheet.dropdown.moreSymbols"), Icon: "symbol", Run: func() {
				x.openXLSObject(i18n.T("sheet.dropdown.moreSymbols"))
			}})
	}
	return nil
}

func (s *Shell) paintXLSObjects(l *paint.List, bounds geom.Rect, ws *sheet.Sheet, v *xlsSheetView, objects []sheet.WorksheetDrawing) {
	if len(objects) == 0 {
		return
	}
	p := s.palette()
	l.Clip(geom.R(bounds.X+v.grid.HeaderWidth, bounds.Y+v.grid.HeaderHeight, bounds.W-v.grid.HeaderWidth, bounds.H-v.grid.HeaderHeight), geom.Rad(0))
	for _, item := range objects {
		r := xlsChartRect(ws, v, sheet.WorksheetChart{Anchor: item.Anchor, End: item.End, X: item.X, Y: item.Y,
			EndX: item.EndX, EndY: item.EndY, Width: item.Width, Height: item.Height}, bounds)
		if r.W <= 0 || r.H <= 0 || r.Right() < bounds.X || r.Bottom() < bounds.Y || r.X > bounds.Right() || r.Y > bounds.Bottom() {
			continue
		}
		if len(item.Picture) != 0 {
			if img, _, err := image.Decode(bytes.NewReader(item.Picture)); err == nil {
				l.DrawImage(img, r, geom.Rad(0))
			}
			continue
		}
		shape := slidepaint.PresetOutline(slidepaint.PresetPath(item.Preset, float64(r.W), float64(r.H), nil))
		l.Transform(geom.Translate(r.X, r.Y))
		fill := p.KindSoft(kind.XLS)
		if item.Fill != "" {
			fill = slidepaint.ResolveColor(dml.Color{Kind: "srgbClr", Value: item.Fill}, nil, nil)
		}
		l.Path(shape, fill)
		l.StrokePath(shape, paint.StrokeStyle{Width: 1}, p.XLS)
		l.Pop()
		l.Clip(r, geom.Rad(0))
		fontSize := 13 * float32(v.Zoom) / 100
		lines := strings.Split(item.Text, "\n")
		if item.Vertical {
			for col, line := range lines {
				for row, glyph := range []rune(line) {
					shaped := text.Shape(string(glyph), text.Style{Size: fontSize}, text.Options{NoWrap: true})
					x := r.Right() - 6 - float32(col+1)*fontSize
					y := r.Y + 5 + float32(row)*fontSize*1.2
					l.Glyphs(geom.Pt(x, y), shaped.Glyphs, p.Ink)
				}
			}
			l.Pop()
			continue
		}
		for i, line := range lines {
			if line == "" {
				continue
			}
			shaped := text.Shape(line, text.Style{Size: fontSize}, text.Options{NoWrap: true})
			l.Glyphs(geom.Pt(r.X+7, r.Y+4+float32(i)*fontSize*1.2), shaped.Glyphs, p.Ink)
		}
		l.Pop()
	}
	l.Pop()
}

type xlsShapeInsert struct {
	open, dragged bool
	anchor        geom.Rect
	preset        string
	start, end    geom.Point
}

func (s *Shell) drawXLSShapeGallery(c *ui.Context, x *xlsDocument) {
	d := &x.shapeInsert
	if !d.open {
		return
	}
	p := s.palette()
	popup := ui.Overlay(c, ui.OverlayOptions{Place: ui.BottomStart, AnchorRect: d.anchor, Offset: 2}, func() {
		ui.Column(c, func() {
			s.drawShapeGrid(c, kind.XLS, func(name string) {
				d.open, d.preset = false, name
				widget.Changed(c)
			})
		}, layout.PadVH(6, 10)).Bg(p.Panel).Border(1, p.Line).Radius(8).Shadow(paperShadow())
	})
	for _, e := range c.PointerEvents() {
		if e.Kind == input.Press && !popup.Rect().Contains(e.Pos) && !d.anchor.Contains(e.Pos) {
			d.open = false
			widget.Changed(c)
		}
	}
}

func (s *Shell) xlsShapePointer(c *ui.Context, x *xlsDocument, ws *sheet.Sheet, v *xlsSheetView, bounds geom.Rect, e input.Pointer) bool {
	d := &x.shapeInsert
	if d.preset == "" {
		return false
	}
	cursor := func(p geom.Point) (int, int, sheetview.Area) {
		return v.grid.CellAt(geom.Pt(p.X-bounds.X, p.Y-bounds.Y))
	}
	switch e.Kind {
	case input.Press:
		if e.Button == input.ButtonLeft && bounds.Contains(e.Pos) {
			if _, _, hit := cursor(e.Pos); hit == sheetview.Cell {
				d.dragged, d.start, d.end = true, e.Pos, e.Pos
				widget.Changed(c)
				return true
			}
		}
	case input.Move:
		if d.dragged {
			d.end = e.Pos
			widget.Changed(c)
			return true
		}
	case input.Release:
		if d.dragged && e.Button == input.ButtonLeft {
			start := geom.Pt(min(d.start.X, e.Pos.X), min(d.start.Y, e.Pos.Y))
			row, col, hit := cursor(start)
			if hit == sheetview.Cell {
				op := sheet.InsertSheetShape{Sheet: ws.Name(), At: sheet.Ref{Row: row, Col: col}, Preset: d.preset}
				scale := float32(v.Zoom) / 100
				width := max(d.start.X, e.Pos.X) - start.X
				height := max(d.start.Y, e.Pos.Y) - start.Y
				if width+height > 8 {
					op.Width, op.Height = uint(max(2, width/scale)), uint(max(2, height/scale))
				}
				xlsToast(x.mutate(op))
			}
			*d = xlsShapeInsert{}
			widget.Changed(c)
			return true
		}
	}
	return false
}

func drawXLSShapeDrag(l *paint.List, d xlsShapeInsert, ink color.NRGBA) {
	if d.dragged {
		rect := geom.R(min(d.start.X, d.end.X), min(d.start.Y, d.end.Y),
			max(d.start.X, d.end.X)-min(d.start.X, d.end.X), max(d.start.Y, d.end.Y)-min(d.start.Y, d.end.Y))
		l.StrokeDashed(rect, geom.Rad(0), 1, ink, []float32{4, 3})
	}
}

func (s *Shell) xlsObjectCellMenu(x *xlsDocument, items []widget.MenuItem) []widget.MenuItem {
	ws, v := x.current()
	target := x.book.SheetLink(ws.Name(), v.Active())
	if target != "" {
		items = append(items, widget.MenuItem{Label: i18n.T("sheet.drawing.openHyperlink"), Icon: "link", Run: func() {
			link, err := url.Parse(target)
			if err == nil && (link.Scheme == "https" || link.Scheme == "http" || link.Scheme == "mailto") {
				if s.pdf.openURL != nil {
					xlsToast(s.pdf.openURL(target))
				}
				return
			}
			rng, err := sheet.ParseRange(strings.TrimPrefix(target, "#"))
			if err != nil {
				xlsToast(err)
				return
			}
			if rng.Start.Sheet != "" {
				if err := x.switchSheet(rng.Start.Sheet); err != nil {
					xlsToast(err)
					return
				}
			}
			rng.Start.Sheet, rng.End.Sheet = "", ""
			ws, v := x.current()
			xlsToast(v.GoTo(ws, xlsAdvancedRange(rng)))
			x.updateSelection()
		}})
	}
	if x.book.SheetNote(ws.Name(), v.Active()) != "" {
		items = append(items, widget.MenuItem{Label: i18n.T("sheet.drawing.viewComment"), Icon: "comment", Run: func() { x.openXLSObject(i18n.T("ribbon.toolbar.comment")) }})
	}
	return items
}

func paintXLSNotes(l *paint.List, bounds geom.Rect, v *xlsSheetView, notes map[sheet.Ref]string, ink color.NRGBA) {
	for ref := range notes {
		r := v.grid.RectOf(ref.Row, ref.Col).Offset(bounds.X, bounds.Y)
		if r.W < 7 || r.H < 7 {
			continue
		}
		right := r.Right()
		mark := paint.NewPath().MoveTo(right-7, r.Y).LineTo(right, r.Y).LineTo(right, r.Y+7).Close()
		l.Path(mark, ink)
	}
}
