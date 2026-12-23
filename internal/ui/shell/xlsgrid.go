package shell

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/speech"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawXLSGrid(c *ui.Context, x *xlsDocument) {
	_, view := x.current()
	formSignal(&view.viewportRevision).Get(c)
	ui.Column(c, func() {
		ui.Row(c, func() {
			ui.StackBox(c, func() {
				s.drawXLSGridBody(c, x)
				ui.Scope(c, "worksheet-cell-editor", func() {
					ws, view := x.current()
					s.drawXLSCellEditor(c, x, ws, view)
				})
			}, layout.Grow(1), layout.MinW(0), layout.MinH(0)).Clip()
			s.drawXLSScrollbar(c, x, true)
		}, layout.Grow(1), layout.MinH(0))
		ui.Row(c, func() {
			s.drawXLSScrollbar(c, x, false)
			ui.Div(c, layout.Size(xlsBarSize, xlsBarSize), layout.Shrink(0)).Bg(s.palette().Panel2)
		}, layout.Shrink(0))
	}, layout.Grow(1), layout.MinH(0))
}

func (s *Shell) drawXLSGridBody(c *ui.Context, x *xlsDocument) {
	ws, view := x.current()
	formSignal(&view.gridRevision).Get(c)
	formSignal(&x.selectionRevision).Get(c)
	formSignal(&x.editRevision).Get(c)
	formSignal(&view.viewportRevision).Get(c)
	view.OutlineWidth, view.OutlineHeight = 0, 0
	if depth := xlsOutlineDepth(ws.OutlineGroups(true)); depth > 0 {
		view.OutlineWidth = float32(depth+1) * xlsOutlineTrack
	}
	if depth := xlsOutlineDepth(ws.OutlineGroups(false)); depth > 0 {
		view.OutlineHeight = float32(depth+1) * xlsOutlineTrack
	}
	p := s.palette()
	if view.eye {
		p.Panel = xlsTint(p.Panel, p.XLS, .10)
	}
	zoom := x.doc.Zoom
	view.grid = view.Layout(ws, view.grid.Viewport, zoom).WithFillHandle(view.Primary())
	var activeCell ui.ID
	box := ui.StackBox(c, func() {
		if !c.A11yEnabled() {
			return
		}
		formSignal(&x.selectionRevision).Get(c)
		xlsOutlineSemantics(c, ws, view.grid)
		active := view.Active()
		cell := ws.Cell(active.Row, active.Col)
		style, _ := x.styleAt(ws, active.Row, active.Col, cell)
		value := xlsDisplay(cell.Value, style.NumFmt)
		if view.showFormulas && cell.Formula != "" {
			value = "=" + cell.Formula
		}
		r := view.grid.RectOf(active.Row, active.Col)
		node := ui.Div(c, layout.Abs(r.X, r.Y, layout.Unset, layout.Unset), layout.Size(max(1, r.W), max(1, r.H))).
			Semantics(a11y.RoleCell, i18n.T("sheet.a11y.activeCell", "address", sheet.FormatRef(active))).
			A11yState(a11y.Selected).
			A11y(func(node *a11y.Node) {
				node.RowIndex, node.ColIndex = active.Row+1, active.Col+1
				node.Value = value
			})
		activeCell = node.ID()
	}, layout.Fill()).Bg(p.Panel).Clip()
	box.Semantics(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid")).A11y(func(node *a11y.Node) {
		node.Value = view.Address()
		node.RowCount, node.ColCount = sheet.MaxRows, sheet.MaxCols
		node.ActiveDescendant = a11y.NodeID(activeCell)
	})
	x.gridID = box.ID()
	cursor := input.CursorDefault
	r := box.Rect()
	grid := view.Layout(ws, r.Size(), zoom).WithFillHandle(view.Primary())
	if point, ok := c.Pointer(); ok && r.Contains(point) {
		_, _, area := grid.CellAt(geom.Pt(point.X-r.X, point.Y-r.Y))
		switch area {
		case sheetview.ColResize:
			cursor = input.CursorResizeEW
		case sheetview.RowResize:
			cursor = input.CursorResizeNS
		case sheetview.FillHandle:
			cursor = input.CursorCopy
		}
	}
	if box.Focusable(cursor).FocusVisible() {
		box.Border(2, popupFocusColor(c))
	}
	c.CaptureTab(box.ID())
	if dx, dy, ok := c.WheelFor(box.ID()); ok && !widget.MenuOpen(c) {
		if c.PointerMods().Has(input.ModShift) && dx == 0 {
			dx, dy = dy, 0
		}
		before := view.scrollPosition()
		view.ScrollBy(ws, dx, dy)
		grid = view.Layout(ws, r.Size(), zoom).WithFillHandle(view.Primary())
		view.publishScroll(before)
	}
	view.grid = grid
	charts := x.book.Charts(ws.Name())
	objects := x.book.DrawingObjects(ws.Name())
	notes := x.book.SheetNotes(ws.Name())
	if !widget.MenuOpen(c) && !x.deleteOpen && !x.pasteDialog.open && !x.series.open && !x.functions.open &&
		!x.format.open && !x.sort.open && !x.conditions.open && !x.conditions.manager && !x.filter.numberOpen &&
		!x.size.open && !x.structure.open && !x.namesOpen && !x.chartDialog.open &&
		!x.advanced.pivot.openSignal().Peek() && !x.advanced.validation.openSignal().Peek() && !x.advanced.dataTools.openSignal().Peek() && !x.advanced.record.openSignal().Peek() &&
		!x.advanced.subtotal.openSignal().Peek() && !x.advanced.formulaTools.openSignal().Peek() &&
		!x.advanced.duplicateCounts.open && !x.advanced.filterTools.openSignal().Peek() && !x.advanced.fillMenu.openSignal().Peek() && !x.advanced.customPrint.openSignal().Peek() && !x.advanced.watermark.openSignal().Peek() && !x.traceDialog.open && !x.advanced.calcDiagnostic.open && !x.review.languageOpen && !x.readingColor.open && !x.tableBatch.openSignal().Peek() && !x.outlineSettings.openSignal().Peek() && !x.objectDialog.open && !x.shapeInsert.open {
		s.xlsGridPointerWithCharts(c, x, r, charts)
		s.xlsGridKeys(c, x)
	}
	if pos, ok := c.ContextMenuFor(box.ID()); ok {
		if s.xlsChartContextMenu(c, x, ws, view, r, pos, charts) {
			return
		}
		row, col, area := view.grid.CellAt(geom.Pt(pos.X-r.X, pos.Y-r.Y))
		if area == sheetview.Cell && !view.Contains(row, col) {
			view.Select(ws, row, col, area, false, false)
			x.updateSelection()
		}
		var cell *sheet.Ref
		if area == sheetview.Cell {
			cell = &sheet.Ref{Row: row, Col: col}
		}
		s.xlsGridMenu(c, x, pos, cell)
	}
	box.Paint(func(l *paint.List, bounds geom.Rect) {
		widget.Observe(c)
		formSignal(&view.viewportRevision).Get(c)
		formSignal(&view.gridRevision).Get(c)
		formSignal(&x.selectionRevision).Get(c)
		formSignal(&x.editRevision).Get(c)
		if e := x.edit; e != nil {
			formSignal(&e.refsRevision).Get(c)
		}
		// Rendering uses the solved viewport. Input independently computes
		// its grid from the last geometry at the start of each build.
		view.grid = view.Layout(ws, bounds.Size(), zoom).WithFillHandle(view.Primary())
		paintXLSGrid(c, l, bounds, p, x, ws, view)
		paintXLSNotes(l, bounds, view, notes, p.Err)
		if view.showNotes {
			paintXLSNoteCards(c, l, bounds, p, view, notes)
		} else if len(view.visibleNotes) != 0 {
			shown := make(map[sheet.Ref]string)
			for at := range view.visibleNotes {
				if note, exists := notes[at]; exists {
					shown[at] = note
				}
			}
			paintXLSNoteCards(c, l, bounds, p, view, shown)
		}
		s.paintXLSObjects(l, bounds, ws, view, objects)
		s.paintXLSCharts(l, bounds, ws, view, charts)
		drawXLSShapeDrag(l, x.shapeInsert, p.XLS)
		if c.Focused() == box.ID() && x.edit == nil {
			active := view.Active()
			cell := view.grid.RectOf(active.Row, active.Col).Offset(bounds.X, bounds.Y)
			c.WantTextInput(geom.R(cell.X+6, cell.Y+3, 1, max(16, cell.H-6)))
		}
	})
}

func (s *Shell) xlsGridPointerWithCharts(c *ui.Context, x *xlsDocument, bounds geom.Rect, charts []sheet.WorksheetChart) {
	ws, v := x.current()
	for _, e := range c.PointerEvents() {
		if s.xlsShapePointer(c, x, ws, v, bounds, e) || x.edit == nil && s.xlsChartPointer(c, x, ws, v, bounds, e, charts) {
			continue
		}
		switch e.Kind {
		case input.Press:
			if e.Button != input.ButtonLeft || !bounds.Contains(e.Pos) {
				continue
			}
			at := geom.Pt(e.Pos.X-bounds.X, e.Pos.Y-bounds.Y)
			if at.X < v.grid.OutlineWidth || at.Y < v.grid.OutlineHeight ||
				at.X < v.grid.HeaderWidth && at.Y < v.grid.HeaderHeight {
				if button := slices.IndexFunc(xlsOutlineButtons(ws, v.grid), func(button xlsOutlineButton) bool { return button.bounds.Contains(at) }); button >= 0 {
					xlsToast(x.mutate(xlsOutlineButtons(ws, v.grid)[button].op))
					widget.Changed(c)
					continue
				}
			}
			row, col, area := v.grid.CellAt(geom.Pt(e.Pos.X-bounds.X, e.Pos.Y-bounds.Y))
			if area == sheetview.ColResize || area == sheetview.RowResize {
				isRow := area == sheetview.RowResize
				index, axis := col, e.Pos.X
				px := sheetview.ColPixels(ws, col)
				if isRow {
					index, axis, px = row, e.Pos.Y, sheetview.RowPixels(ws, row)
				}
				if e.Clicks >= 2 {
					s.xlsAutoFit(c, x, isRow, index, index)
					widget.Changed(c)
				} else {
					v.resize = &xlsResizeDrag{row: isRow, index: index, start: axis, preview: axis, original: px}
					formSignal(&v.gridRevision).Notify()
				}
				continue
			}
			if region, hasFilter := ws.FilterRange(); hasFilter && area == sheetview.Cell &&
				row == region.Start.Row && col >= region.Start.Col && col <= region.End.Col {
				if rect := filterButtonRect(v.grid.RectOf(row, col)); xlsFilterPress(e, bounds, rect) {
					x.openFilter(col, geom.Pt(bounds.X+rect.X, bounds.Y+rect.Bottom()))
					widget.Changed(c)
					continue
				}
			}
			if area == sheetview.FillHandle && x.edit == nil {
				if e.Clicks >= 2 {
					xlsToast(x.fillDoubleClick())
					widget.Changed(c)
				} else {
					v.fill = &xlsFillDrag{source: v.Primary(), pointer: e.Pos}
					c.SetFocus(x.gridID)
					formSignal(&v.gridRevision).Notify()
				}
				continue
			}
			if edit := x.edit; edit != nil {
				if !edit.fromBar && edit.editorRect.Contains(e.Pos) {
					continue
				}
				if area == sheetview.Cell {
					ref := sheet.Ref{Row: row, Col: col}
					rng := sheet.Range{Start: ref, End: ref}
					if merge, ok := v.grid.MergeAt(row, col); ok {
						rng = merge
					}
					if edit.insertRef(ws.Name(), rng) {
						edit.pointed = ref
						c.SetFocus(edit.editorID)
						continue
					}
				}
				s.finishXLSEdit(c, x, true)
			}
			if area < sheetview.Cell || area > sheetview.Corner {
				continue
			}
			v.Select(ws, row, col, area, e.Mods.Has(input.ModShift), xlsModifier(e.Mods))
			v.dragArea = area
			c.SetFocus(x.gridID)
			x.updateSelection()
			if area == sheetview.Cell && e.Clicks >= 2 {
				s.beginXLSEdit(c, x, nil, false)
			}
		case input.Move, input.Release:
			if resize := v.resize; resize != nil {
				axis := e.Pos.X
				if resize.row {
					axis = e.Pos.Y
				}
				resize.preview = axis
				if e.Kind == input.Release && e.Button == input.ButtonLeft {
					v.resize = nil
					delta := (axis - resize.start) * 100 / float32(max(1, v.Zoom))
					if delta != 0 {
						px := max(12, resize.original+delta)
						units := xlsColumnUnits(px)
						if resize.row {
							units = float64(px) * .75
						}
						xlsToast(x.resizeAxis(resize.row, resize.index, resize.index, units))
						widget.Changed(c)
					}
				}
				formSignal(&v.gridRevision).Notify()
				continue
			}
			if f := v.fill; f != nil {
				p := geom.Pt(max(v.grid.HeaderWidth, min(bounds.W-1, e.Pos.X-bounds.X)),
					max(v.grid.HeaderHeight, min(bounds.H-1, e.Pos.Y-bounds.Y)))
				row, col, area := v.grid.CellAt(p)
				if area == sheetview.Cell {
					dir, count := fillDirection(f.source, sheet.Ref{Row: row, Col: col})
					if count != f.count || dir != f.direction {
						f.count, f.direction = count, dir
						f.preview = ""
						if count > 0 {
							_, f.target = fillRanges(f.source, dir, count)
							if matrix := x.book.FillSeries(xlsMatrix(ws, f.source), dir, count); len(matrix) > 0 {
								last := matrix[len(matrix)-1]
								f.preview = sheetview.EditText(last[len(last)-1], nil)
							}
						}
					}
				}
				f.pointer = e.Pos
				if e.Kind == input.Release && e.Button == input.ButtonLeft {
					v.fill = nil
					xlsToast(x.applyFill(f.source, f.direction, f.count))
					widget.Changed(c)
				}
				formSignal(&v.gridRevision).Notify()
				continue
			}
			if v.dragArea == sheetview.Outside || v.dragArea == sheetview.Corner {
				v.dragArea = sheetview.Outside
				continue
			}
			p := geom.Pt(e.Pos.X-bounds.X, e.Pos.Y-bounds.Y)
			switch v.dragArea {
			case sheetview.Cell:
				p.X = max(v.grid.HeaderWidth, p.X)
				p.Y = max(v.grid.HeaderHeight, p.Y)
			case sheetview.ColHeader:
				p.Y = v.grid.HeaderHeight / 2
			case sheetview.RowHeader:
				p.X = v.grid.HeaderWidth / 2
			}
			p.X, p.Y = min(bounds.W-1, p.X), min(bounds.H-1, p.Y)
			row, col, area := v.grid.CellAt(p)
			if area == sheetview.Cell || area == sheetview.RowHeader || area == sheetview.ColHeader {
				previous := v.Primary()
				v.Select(ws, row, col, v.dragArea, true, false)
				if previous != v.Primary() {
					x.updateSelection()
				}
			}
			if e.Kind == input.Release {
				v.dragArea = sheetview.Outside
				if x.painter != nil {
					xlsToast(x.applyPainter())
					widget.Changed(c)
				}
			}
		}
	}
}

func xlsModifier(mods input.Modifiers) bool {
	return mods.Has(input.ModMeta) || mods.Has(input.ModCtrl)
}

func (s *Shell) xlsGridKeys(c *ui.Context, x *xlsDocument) {
	if x.edit != nil {
		return
	}
	if composing, _ := c.CompositionFor(x.gridID); composing != "" {
		value := ""
		s.beginXLSEdit(c, x, &value, false)
		return
	}
	if committed := c.TextFor(x.gridID); len(committed) > 0 {
		value := strings.Join(committed, "")
		if value != "\t" && value != "\n" && value != "" {
			s.beginXLSEdit(c, x, &value, false)
			return
		}
	}
	ws, v := x.current()
	for _, key := range c.KeysFor(x.gridID) {
		if !key.Down {
			continue
		}
		mod, shift := xlsModifier(key.Mods), key.Mods.Has(input.ModShift)
		switch key.Key {
		case input.KeyUp:
			v.Move(ws, -1, 0, shift, mod)
		case input.KeyDown:
			v.Move(ws, 1, 0, shift, mod)
		case input.KeyLeft:
			v.Move(ws, 0, -1, shift, mod)
		case input.KeyRight:
			v.Move(ws, 0, 1, shift, mod)
		case input.KeyTab, input.KeyEnter:
			if mod {
				continue
			}
			if key.Key == input.KeyEnter && x.review.enterSpeechSignal().Peek() {
				x.startXLSSpeech(xlsSpeechCell, speech.SystemVoice)
				widget.Changed(c)
				continue
			}
			if key.Key == input.KeyEnter && x.clip != nil && x.clip.cut {
				s.pasteXLS(c, x, false)
				continue
			}
			v.Cycle(ws, key.Key == input.KeyEnter, shift)
		case input.KeyPageUp, input.KeyPageDown:
			rows := v.grid.Rows()
			n := len(rows) - slices.IndexFunc(rows, func(t sheetview.Track) bool { return !t.Frozen })
			n = max(1, n-1)
			if key.Key == input.KeyPageUp {
				n = -n
			}
			v.Move(ws, n, 0, shift, false)
		case input.KeyA:
			if !mod {
				continue
			}
			v.Select(ws, 0, 0, sheetview.Corner, false, false)
		case input.KeyC, input.KeyX, input.KeyV:
			if mod {
				if key.Key == input.KeyV {
					s.pasteXLS(c, x, key.Mods.Has(input.ModAlt))
				} else {
					s.copyXLS(c, x, key.Key == input.KeyX)
				}
			}
			continue
		case input.KeyDelete, input.KeyBackspace:
			xlsToast(x.deleteValues())
			widget.Changed(c)
			continue
		case input.KeyEscape:
			x.clip, v.fill = nil, nil
			x.painter = nil
			widget.Changed(c)
			continue
		case input.KeyF2:
			s.beginXLSEdit(c, x, nil, false)
			return
		case input.KeyF, input.KeyH, input.KeyG:
			if mod {
				x.openFind(map[input.Key]string{input.KeyF: i18n.T("ribbon.toolbar.find"), input.KeyH: i18n.T("word.review.replace"), input.KeyG: i18n.T("word.review.goTo")}[key.Key])
				widget.Changed(c)
			}
			continue
		case input.KeyF3:
			if shift {
				x.openFunctions("")
				widget.Changed(c)
			}
			continue
		default:
			continue
		}
		before := v.scrollPosition()
		v.Reveal(v.Active())
		v.publishScroll(before)
		x.updateSelection()
	}
}

func (v *xlsSheetView) Reveal(ref sheet.Ref) {
	if ref.Row >= v.FrozenRows && !xlsTrackVisible(v.grid.Rows(), ref.Row) {
		v.ScrollRow, v.OffsetY = revealXLSAxis(v.grid.Rows(), ref.Row, v.FrozenRows), 0
	}
	if ref.Col >= v.FrozenCols && !xlsTrackVisible(v.grid.Cols(), ref.Col) {
		v.ScrollCol, v.OffsetX = revealXLSAxis(v.grid.Cols(), ref.Col, v.FrozenCols), 0
	}
}

func revealXLSAxis(tracks []sheetview.Track, index, frozen int) int {
	first := slices.IndexFunc(tracks, func(t sheetview.Track) bool { return !t.Frozen })
	if first >= 0 && index > tracks[len(tracks)-1].Index {
		return max(frozen, index-(tracks[len(tracks)-1].Index-tracks[first].Index)+1)
	}
	return index
}

func xlsTrackVisible(tracks []sheetview.Track, index int) bool {
	return slices.ContainsFunc(tracks, func(t sheetview.Track) bool {
		return t.Index == index && t.Start == t.Origin && t.End == t.Origin+t.Size
	})
}

func paintXLSGrid(c *ui.Context, list *paint.List, bounds geom.Rect, p theme.Palette, x *xlsDocument, ws *sheet.Sheet, v *xlsSheetView) {
	if v.textCache == nil {
		v.textCache = make(map[xlsTextKey]*text.Layout)
	} else if len(v.textCache) > 8192 {
		clear(v.textCache)
	}
	g := v.grid
	head, grid := xlsColor("F5F6F8", p.Panel2), xlsColor("E3E5E9", p.Line)
	if p.Panel.R < 100 {
		head, grid = xlsColor("232731", p.Panel2), p.Hair
	}
	list.Clip(bounds, geom.Rad(0))
	list.Transform(geom.Translate(bounds.X, bounds.Y))
	paintXLSSheetBackground(list, ws, g.Viewport.W, g.Viewport.H, geom.Pt(g.HeaderWidth, g.HeaderHeight), float32(v.Zoom)/100)
	if !v.hideGrid {
		for _, t := range g.Rows() {
			xlsHLine(list, 0, g.Viewport.W, t.End, grid)
		}
		for _, t := range g.Cols() {
			xlsVLine(list, t.End, 0, g.Viewport.H, grid)
		}
	}
	scale := float32(v.Zoom) / 100
	active := v.Active()
	activeRect := g.RectOf(active.Row, active.Col)
	for _, rng := range v.Ranges() {
		if r := g.RangeRect(rng); !r.Empty() && r != activeRect {
			tint := p.XLS
			tint.A = 28
			list.Fill(r, geom.Rad(0), tint)
			if r.Intersect(activeRect) == activeRect {
				list.Fill(activeRect.Inset(geom.Insets{Right: 1, Bottom: 1}), geom.Rad(0), p.Panel)
			}
		}
	}
	for _, merge := range g.Merges() {
		r := g.RangeRect(merge)
		if r.Empty() {
			continue
		}
		row, col := merge.Start.Row, merge.Start.Col
		list.Fill(r, geom.Rad(0), p.Panel)
		xlsHLine(list, r.X, r.Right(), r.Bottom(), grid)
		xlsVLine(list, r.Right(), r.Y, r.Bottom(), grid)
		paintXLSCell(c, list, p, x, ws, v, row, col, ws.Cell(row, col), r, true)
	}
	v.numericGlyphs = v.numericGlyphs[:0]
	_, filtered := ws.FilterRange()
	batchNumbers := !filtered && !ws.HasConditions() && !v.showFormulas && !x.find.matched
	font := c.TextStyle(12.8*scale, text.Regular)
	cellPadding := geom.VH(0, 6*scale)
	iterXLSViewport(ws, g, func(row, col int, cell sheet.Cell) bool {
		if _, merged := g.MergeAt(row, col); !merged {
			r := g.RectOf(row, col)
			if !r.Empty() {
				if !batchNumbers || cell.StyleID != 0 || cell.Value.Kind != sheet.Number ||
					!v.batchXLSNumber(c, cell.Value.Num, r.Inset(cellPadding), font) {
					paintXLSCell(c, list, p, x, ws, v, row, col, cell, r, false)
				}
			}
		}
		return true
	})
	list.Glyphs(geom.Point{}, v.numericGlyphs, p.Ink)
	paintXLSSparklines(list, p, x.book, ws, g)
	paintXLSViewOptions(c, list, p, ws, v)
	for _, ref := range v.invalidCells {
		if r := g.RectOf(ref.Row, ref.Col); !r.Empty() {
			const bezierCircle = .55228475
			x, y := r.X+r.W/2, r.Y+r.H/2
			a, b := max(1, r.W/2-2), max(1, r.H/2-2)
			u, v := a*bezierCircle, b*bezierCircle
			ellipse := new(paint.Path).MoveTo(x+a, y).
				CubeTo(x+a, y+v, x+u, y+b, x, y+b).
				CubeTo(x-u, y+b, x-a, y+v, x-a, y).
				CubeTo(x-a, y-v, x-u, y-b, x, y-b).
				CubeTo(x+u, y-b, x+a, y-v, x+a, y).Close()
			list.StrokePath(ellipse, paint.StrokeStyle{Width: 1.5}, xlsColor("DA2323", p.Ink))
		}
	}
	paintXLSHeaders(c, list, p, v, head, grid, scale)
	paintXLSOutline(c, list, p, ws, g)
	if g.FrozenX > g.HeaderWidth {
		xlsVLine(list, g.FrozenX, g.HeaderHeight, g.Viewport.H, p.Ink3)
	}
	if g.FrozenY > g.HeaderHeight {
		xlsHLine(list, g.HeaderWidth, g.Viewport.W, g.FrozenY, p.Ink3)
	}
	paintXLSReferences(list, x, g, ws.Name())
	for _, traces := range [][]sheet.Range{v.precedentTrace, v.dependentTrace} {
		for _, region := range traces {
			if rect := g.RangeRect(region); !rect.Empty() {
				list.Stroke(rect.Inset(geom.All(1)), geom.Rad(0), 2, p.Accent)
			}
		}
	}
	marquee, marqueeVisible := x.clip.marquee(ws.Name())
	for _, rng := range v.Ranges() {
		if marqueeVisible && marquee == rng {
			continue
		}
		if r := g.RangeRect(rng); !r.Empty() {
			list.Stroke(r.Inset(geom.All(.5)), geom.Rad(0), 2, p.XLS)
		}
	}
	if marqueeVisible {
		if rect := g.RangeRect(marquee); !rect.Empty() {
			list.StrokeDashed(rect.Inset(geom.All(1)), geom.Rad(0), 2, p.XLS, []float32{4, 4})
		}
	}
	if r := g.HandleRect(); !r.Empty() {
		list.Fill(r, geom.Rad(0), p.Panel)
		list.Fill(r.Inset(geom.All(1)), geom.Rad(0), p.XLS)
	}
	if f := v.fill; f != nil && f.count > 0 {
		if rect := g.RangeRect(f.target); !rect.Empty() {
			list.StrokeDashed(rect.Inset(geom.All(.5)), geom.Rad(0), 1.5, p.Ink3, []float32{4, 3})
		}
		if f.preview != "" {
			st := c.TextStyle(12, text.Regular)
			w := text.Measure(f.preview, st, c.TextOpts(text.Options{NoWrap: true})).W
			r := geom.R(min(f.pointer.X-bounds.X+14, g.Viewport.W-w-16), min(f.pointer.Y-bounds.Y+16, g.Viewport.H-26), w+16, 24)
			list.Fill(r, geom.Rad(5), p.Panel2)
			list.Stroke(r, geom.Rad(5), 1, p.Line)
			xlsGridText(c, list, f.preview, r, "center", "center", st, p.Ink, false, false, false)
		}
	}
	if v.resize != nil {
		list.Fill(xlsResizePreview(bounds, v.resize), geom.Rad(0), p.XLS)
	}
	list.Pop()
	list.Pop()
}

func iterXLSViewport(ws *sheet.Sheet, g sheetview.Grid, visit func(int, int, sheet.Cell) bool) {
	rows, cols := g.Rows(), g.Cols()
	rSplit := slices.IndexFunc(rows, func(t sheetview.Track) bool { return !t.Frozen })
	cSplit := slices.IndexFunc(cols, func(t sheetview.Track) bool { return !t.Frozen })
	if rSplit < 0 {
		rSplit = len(rows)
	}
	if cSplit < 0 {
		cSplit = len(cols)
	}
	for _, rs := range [2][]sheetview.Track{rows[:rSplit], rows[rSplit:]} {
		for _, cs := range [2][]sheetview.Track{cols[:cSplit], cols[cSplit:]} {
			if len(rs) != 0 && len(cs) != 0 {
				rng := sheet.Range{
					Start: sheet.Ref{Row: rs[0].Index, Col: cs[0].Index},
					End:   sheet.Ref{Row: rs[len(rs)-1].Index, Col: cs[len(cs)-1].Index},
				}
				ws.IterStyled(rng, visit)
			}
		}
	}
}

var xlsCorner = paint.MustSVGPath("M29 22L39 12V22Z")

func paintXLSHeaders(c *ui.Context, l *paint.List, p theme.Palette, v *xlsSheetView, head, grid color.NRGBA, scale float32) {
	g := v.grid
	if g.HeaderHeight == 0 {
		return
	}
	l.Fill(geom.R(0, 0, g.Viewport.W, g.HeaderHeight), geom.Rad(0), head)
	l.Fill(geom.R(0, 0, g.HeaderWidth, g.Viewport.H), geom.Rad(0), head)
	for _, col := range g.Cols() {
		xlsVLine(l, col.End, 0, g.HeaderHeight, grid)
		xlsHLine(l, col.Start, col.End, g.HeaderHeight, grid)
		r := geom.R(col.Start, g.OutlineHeight, col.End-col.Start, g.HeaderHeight-g.OutlineHeight)
		ink := p.Ink3
		for _, rng := range v.Ranges() {
			_, left, _, right := rng.Limits()
			if col.Index >= left && col.Index <= right {
				ink = p.XLS
				l.Fill(r, geom.Rad(0), xlsTint(head, p.XLS, .16))
				l.Fill(geom.R(r.X, r.Bottom()-2, r.W, 2), geom.Rad(0), p.XLS)
				break
			}
		}
		name, _ := excelize.ColumnNumberToName(col.Index + 1)
		xlsGridTextCached(c, l, v.textCache, name, r, "center", "center", c.TextStyle(11.84*scale, text.Regular), ink, false, false, false)
	}
	for _, row := range g.Rows() {
		xlsHLine(l, 0, g.HeaderWidth, row.End, grid)
		xlsVLine(l, g.HeaderWidth, row.Start, row.End, grid)
		r := geom.R(g.OutlineWidth, row.Start, g.HeaderWidth-g.OutlineWidth, row.End-row.Start)
		ink := p.Ink3
		for _, rng := range v.Ranges() {
			top, _, bottom, _ := rng.Limits()
			if row.Index >= top && row.Index <= bottom {
				ink = p.XLS
				l.Fill(r, geom.Rad(0), xlsTint(head, p.XLS, .16))
				l.Fill(geom.R(r.Right()-2, r.Y, 2, r.H), geom.Rad(0), p.XLS)
				break
			}
		}
		xlsGridTextCached(c, l, v.textCache, strconv.Itoa(row.Index+1), r, "center", "center", c.TextStyle(11.52*scale, text.Regular), ink, false, false, false)
	}
	xlsHLine(l, 0, g.HeaderWidth, g.HeaderHeight, grid)
	xlsVLine(l, g.HeaderWidth, 0, g.HeaderHeight, grid)
	l.Transform(geom.Translate(g.OutlineWidth, g.OutlineHeight).Mul(geom.Scale(scale, scale)))
	l.Path(xlsCorner, p.Ink4)
	l.Pop()
}

func paintXLSCell(c *ui.Context, l *paint.List, p theme.Palette, x *xlsDocument, ws *sheet.Sheet, v *xlsSheetView, row, col int, cell sheet.Cell, r geom.Rect, merged bool) {
	style, bar := x.styleAt(ws, row, col, cell)
	ink := xlsColor(style.Font.Color, p.Ink)
	if p.Panel.R < 100 && ink.R < 42 && ink.G < 42 && ink.B < 42 {
		ink = p.Ink
	}
	if cell.Value.Kind == sheet.Error {
		ink = p.Err
	}
	if style.Fill != "" {
		fill := xlsColor(style.Fill, p.Panel)
		if p.Panel.R < 100 && strings.HasSuffix(strings.ToUpper(style.Fill), "E9F5EE") {
			fill = xlsTint(p.Panel, p.XLS, .10)
		}
		active := v.Active()
		if v.Contains(row, col) && (row != active.Row || col != active.Col) {
			fill = xlsTint(fill, p.XLS, .11)
		}
		l.Fill(r, geom.Rad(0), fill)
	}
	if bar != nil && r.W > 4 {
		b := geom.R(r.X+2, r.Y+4, (r.W-4)*float32(bar.Fraction), max(0, r.H-8))
		l.Fill(b, geom.Rad(2), xlsColor(bar.Color, p.XLS))
	}
	if x.find.position == (sheet.Ref{Row: row, Col: col}) && x.find.matched {
		l.Fill(r.Inset(geom.VH(1, 1)), geom.Rad(0), xlsTint(p.Panel, xlsColor("FFC800", p.Warn), .42))
	}
	for i, b := range style.Border {
		if b.Style == 0 {
			continue
		}
		color := xlsColor(b.Color, p.PaperInk)
		if p.Panel.R < 100 && color.R < 60 && color.G < 60 && color.B < 60 {
			color = p.Line2
		}
		switch i {
		case 0:
			xlsVLine(l, r.X, r.Y, r.Bottom(), color)
		case 1:
			xlsVLine(l, r.Right(), r.Y, r.Bottom(), color)
		case 2:
			xlsHLine(l, r.X, r.Right(), r.Y, color)
		case 3:
			xlsHLine(l, r.X, r.Right(), r.Bottom(), color)
		}
	}
	value := xlsDisplay(cell.Value, style.NumFmt)
	if v.showFormulas && cell.Formula != "" {
		value = "=" + cell.Formula
	}
	if region, ok := ws.FilterRange(); ok && row == region.Start.Row && col >= region.Start.Col && col <= region.End.Col {
		b := filterButtonRect(r)
		bg, ink := p.Panel, p.Ink3
		if ws.FilteredColumn(col) {
			bg, ink = p.XLS, p.Panel
		}
		l.Fill(b, geom.Rad(3), bg)
		l.Stroke(b, geom.Rad(3), 1, p.Line2)
		cx, cy := b.Center().X, b.Center().Y
		l.Line(geom.Pt(cx-3, cy-1), geom.Pt(cx, cy+2), 1, ink)
		l.Line(geom.Pt(cx, cy+2), geom.Pt(cx+3, cy-1), 1, ink)
		r.W -= 18
	}
	if paintXLSConditionalIcon(c, l, p, ws, row, col, &r, v.Zoom) || value == "" {
		return
	}
	if cell.Value.Kind == sheet.Number && strings.HasPrefix(style.NumFmt, "+") && strings.Contains(style.NumFmt, "%") {
		ink = p.OK
		if cell.Value.Num < 0 {
			ink = p.Err
		}
	}
	align := style.HAlign
	if align == "" || align == "general" {
		switch cell.Value.Kind {
		case sheet.Number:
			align = "right"
		case sheet.Bool, sheet.Error:
			align = "center"
		default:
			align = "left"
		}
	}
	if align == "left" && cell.Value.Kind == sheet.String && !merged && !style.Wrap && style.TextRotation == 0 {
		for _, t := range v.grid.Cols() {
			if t.Index <= col {
				continue
			}
			if t.Frozen != (col < v.FrozenCols) || ws.Cell(row, t.Index) != (sheet.Cell{}) {
				break
			}
			if _, covered := v.grid.MergeAt(row, t.Index); covered {
				break
			}
			r.W = t.End - r.X
		}
	}
	scale := float32(v.Zoom) / 100
	size := 12.8 * scale
	if style.Font.Size > 0 {
		size *= float32(style.Font.Size / 11)
	}
	weight := text.Regular
	if style.Font.Bold {
		weight = text.Semibold
	}
	font := c.TextStyle(size, weight)
	font, replaced := xlsDocumentFont(font, style.Font, value)
	if replaced && !x.fontsReplaced {
		x.fontsReplaced = true
		widget.Changed(c)
	}
	inset := geom.Insets{Left: (6 + float32(style.Indent)*12) * scale, Right: 6 * scale}
	if rotation := style.TextRotation; rotation != 0 {
		l.Clip(r, geom.Rad(0))
		if rotation == 255 {
			value = strings.Join(strings.Split(value, ""), "\n")
			xlsGridTextCached(c, l, v.textCache, value, r.Inset(inset), "center", style.VAlign, font, ink, true, style.Font.Underline != "", style.Font.Strike)
		} else {
			degrees := -rotation
			if rotation > 90 {
				degrees = rotation - 90
			}
			center := r.Center()
			l.Transform(geom.RotateAround(float64(degrees)*math.Pi/180, center))
			if degrees == -90 || degrees == 90 {
				r = geom.R(center.X-r.H/2, center.Y-r.W/2, r.H, r.W)
			}
			xlsGridTextCached(c, l, v.textCache, value, r.Inset(inset), "center", "center", font, ink, style.Wrap, style.Font.Underline != "", style.Font.Strike)
			l.Pop()
		}
		l.Pop()
		return
	}
	if align == "centerContinuous" {
		align = "center"
		if !merged && value != "" {
			for _, track := range v.grid.Cols() {
				if track.Index <= col {
					continue
				}
				next := ws.Cell(row, track.Index)
				_, merged := v.grid.MergeAt(row, track.Index)
				if merged || next.Formula != "" || next.Value.Kind != sheet.Empty || x.book.Style(next.StyleID).HAlign != "centerContinuous" {
					break
				}
				r.W = max(r.W, track.End-r.X)
			}
		}
	}
	xlsGridTextCached(c, l, v.textCache, value, r.Inset(inset), align, style.VAlign, font, ink, style.Wrap, style.Font.Underline != "", style.Font.Strike)
}

func filterButtonRect(r geom.Rect) geom.Rect {
	return geom.R(r.Right()-18, r.Y+(r.H-16)/2, 16, 16)
}

func xlsGridText(c *ui.Context, l *paint.List, value string, r geom.Rect, align, vertical string, st text.Style, ink color.NRGBA, wrap, underline, strike bool) {
	xlsGridTextCached(c, l, nil, value, r, align, vertical, st, ink, wrap, underline, strike)
}

type xlsTextKey struct {
	value string
	style text.Style
	width float32
	wrap  bool
}

func (v *xlsSheetView) batchXLSNumber(c *ui.Context, value float64, r geom.Rect, st text.Style) bool {
	if r.W < 1 {
		return false
	}
	shaped := xlsShape(c, v.textCache, xlsNumber(value, ""), st, r.W, false)
	if shaped.Width > r.W || shaped.Height > r.H {
		return false
	}
	x, y := r.Right()-shaped.Width, r.Y+(r.H-shaped.Height)/2
	for _, glyph := range shaped.Glyphs {
		glyph.X += x
		glyph.Y += y
		v.numericGlyphs = append(v.numericGlyphs, glyph)
	}
	return true
}

func xlsShape(c *ui.Context, cache map[xlsTextKey]*text.Layout, value string, st text.Style, width float32, wrap bool) *text.Layout {
	key := xlsTextKey{value, st, width, wrap}
	shaped := cache[key]
	if shaped == nil {
		shaped = text.Shape(value, st, c.TextOpts(text.Options{MaxWidth: width, NoWrap: !wrap, Ellipsis: !wrap}))
		if cache != nil {
			cache[key] = shaped
		}
	}
	return shaped
}

func xlsGridTextCached(c *ui.Context, l *paint.List, cache map[xlsTextKey]*text.Layout, value string, r geom.Rect, align, vertical string, st text.Style, ink color.NRGBA, wrap, underline, strike bool) {
	if r.W < 1 || value == "" {
		return
	}
	shaped := xlsShape(c, cache, value, st, r.W, wrap)
	x, y := r.X, r.Y+(r.H-shaped.Height)/2
	switch align {
	case "center":
		x += (r.W - shaped.Width) / 2
	case "right":
		x += r.W - shaped.Width
	}
	switch vertical {
	case "top":
		y = r.Y
	case "bottom":
		y = r.Bottom() - shaped.Height
	}
	clipped := shaped.Width > r.W || shaped.Height > r.H
	if clipped {
		l.Clip(r, geom.Rad(0))
	}
	l.Glyphs(geom.Pt(x, y), shaped.Glyphs, ink)
	if underline {
		xlsHLine(l, x, x+shaped.Width, y+shaped.Ascent+2, ink)
	}
	if strike {
		xlsHLine(l, x, x+shaped.Width, y+shaped.Ascent*.66, ink)
	}
	if clipped {
		l.Pop()
	}
}

func xlsHLine(l *paint.List, from, to, at float32, ink color.NRGBA) {
	l.Fill(geom.R(from, at-1, to-from, 1), geom.Rad(0), ink)
}

func xlsVLine(l *paint.List, at, from, to float32, ink color.NRGBA) {
	l.Fill(geom.R(at-1, from, 1, to-from), geom.Rad(0), ink)
}

func xlsColor(hex string, fallback color.NRGBA) color.NRGBA {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 8 {
		hex = hex[2:]
	}
	n, err := strconv.ParseUint(hex, 16, 24)
	if len(hex) != 6 || err != nil {
		return fallback
	}
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

func xlsTint(base, tint color.NRGBA, factor float32) color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8(float32(a)*(1-factor) + float32(b)*factor + .5) }
	return color.NRGBA{R: mix(base.R, tint.R), G: mix(base.G, tint.G), B: mix(base.B, tint.B), A: 255}
}

func xlsRawText(cell sheet.Cell) string {
	if cell.Formula != "" {
		return "=" + cell.Formula
	}
	return xlsDisplay(cell.Value, "@")
}

var xlsNumbers = message.NewPrinter(language.SimplifiedChinese)

func xlsDisplay(v sheet.Value, format string) string {
	switch v.Kind {
	case sheet.String, sheet.Error:
		return v.Str
	case sheet.Bool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case sheet.Number:
		return xlsNumber(v.Num, format)
	}
	return ""
}

func xlsNumber(value float64, format string) string {
	if format == "@" {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	if format == "" || format == "General" {
		if value > -1000 && value < 1000 && value == float64(int(value)) {
			return strconv.Itoa(int(value))
		}
		return strings.TrimRight(strings.TrimRight(xlsNumbers.Sprintf("%.4f", value), "0"), ".")
	}
	code, _, _ := strings.Cut(format, ";")
	precision := 0
	if _, decimal, found := strings.Cut(code, "."); found {
		precision = strings.Count(decimal, "0")
		if beforeExponent, _, found := strings.Cut(decimal, "E"); found {
			precision = strings.Count(beforeExponent, "0")
		}
	}
	if strings.ContainsAny(code, "ymdh") && !strings.ContainsAny(code, "0#") {
		if date, err := excelize.ExcelDateToTime(value, false); err == nil {
			if strings.Contains(code, "h") {
				return date.Format("15:04")
			}
			return date.Format("2006/1/2")
		}
	}
	if strings.Contains(code, "E+") {
		return strconv.FormatFloat(value, 'E', precision, 64)
	}
	if strings.Contains(code, "%") {
		prefix := ""
		if strings.HasPrefix(code, "+") && value >= 0 {
			prefix = "+"
		}
		return prefix + strconv.FormatFloat(value*100, 'f', precision, 64) + "%"
	}
	prefix := ""
	if strings.ContainsAny(code, "¥￥") {
		prefix = "¥"
	}
	if strings.Contains(code, ",") {
		return prefix + xlsNumbers.Sprintf("%.*f", precision, value)
	}
	return prefix + strconv.FormatFloat(value, 'f', precision, 64)
}
