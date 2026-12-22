package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"onepage-office/internal/ui/widget"

	"onepage-office/internal/core/sheet"
)

const (
	xlsBarSize  = 12
	xlsBarThumb = 24 // minimum thumb length
)

// xlsBarDrag keeps a scrollbar thumb drag. The scroll range is frozen for
// the drag so the thumb does not jump as the range grows under it.
type xlsBarDrag struct {
	row   bool
	grab  float32
	total int
}

// xlsBarModel describes one scrollbar in unfrozen tracks: the first shown
// track, how many are shown, and the scroll range. Like a spreadsheet, the
// range is the used area or the current position, plus one screen.
func xlsBarModel(ws *sheet.Sheet, v *xlsSheetView, row bool) (first, visible, total int) {
	usedRows, usedCols := ws.Bounds()
	used, frozen, index, limit := usedCols, v.FrozenCols, v.ScrollCol, sheet.MaxCols
	if row {
		used, frozen, index, limit = usedRows, v.FrozenRows, v.ScrollRow, sheet.MaxRows
	}
	visible = max(1, v.grid.Scrolled(row))
	first = max(0, index-frozen)
	total = max(used-frozen, first+visible) + visible
	if d := v.bar; d != nil && d.row == row {
		total = d.total
	}
	return first, visible, max(1, min(total, limit-frozen))
}

// xlsThumb returns the thumb's start and length along a track of length n.
func xlsThumb(n float32, first, visible, total int) (pos, size float32) {
	size = min(n, max(xlsBarThumb, n*float32(visible)/float32(total)))
	if span := total - visible; span > 0 {
		pos = (n - size) * min(1, float32(first)/float32(span))
	}
	return pos, size
}

func (s *Shell) drawXLSScrollbar(c *ui.Context, x *xlsDocument, row bool) {
	ws, v := x.current()
	formSignal(&v.viewportRevision).Get(c)
	p := s.palette()
	// Pointer-only: keyboard and assistive users scroll by moving the
	// active cell, which the grid already exposes.
	size := []layout.Option{layout.H(xlsBarSize), layout.Grow(1), layout.MinW(0)}
	if row {
		size = []layout.Option{layout.W(xlsBarSize), layout.Shrink(0)}
	}
	box := ui.Div(c, size...).Bg(p.Panel2)
	first, visible, total := xlsBarModel(ws, v, row)
	hit := box.Interact(input.CursorDefault)
	r := box.Rect()
	along, length := r.X, r.W
	if row {
		along, length = r.Y, r.H
	}
	length -= 4
	pos, thumb := xlsThumb(length, first, visible, total)
	pointer, _ := c.Pointer()
	at := pointer.X
	if row {
		at = pointer.Y
	}
	at -= along + 2
	frozen := v.FrozenCols
	if row {
		frozen = v.FrozenRows
	}
	switch {
	case hit.PressedNow && at >= pos && at < pos+thumb:
		v.bar = &xlsBarDrag{row: row, grab: at - pos, total: total}
	case hit.PressedNow:
		page := max(1, visible-1)
		if at < pos {
			page = -page
		}
		before := v.scrollPosition()
		v.ScrollTo(row, frozen+max(0, first+page))
		v.publishScroll(before)
	case hit.Pressed() && v.bar != nil && v.bar.row == row:
		if span := length - thumb; span > 0 {
			frac := max(0, min(1, (at-v.bar.grab)/span))
			target := frozen + int(frac*float32(total-visible)+.5)
			if target != frozen+first {
				before := v.scrollPosition()
				v.ScrollTo(row, target)
				v.publishScroll(before)
			}
		}
	case !hit.Pressed() && v.bar != nil && v.bar.row == row:
		v.bar = nil
		widget.Changed(c)
	}
	ink := p.Ink4
	if hit.Hovered() || v.bar != nil && v.bar.row == row {
		ink = p.Ink3
	}
	box.Paint(func(l *paint.List, b geom.Rect) {
		bar := b.Inset(geom.All(2))
		if row {
			bar = geom.R(bar.X+1, bar.Y+pos, bar.W-2, thumb)
		} else {
			bar = geom.R(bar.X+pos, bar.Y+1, thumb, bar.H-2)
		}
		l.Fill(bar, geom.Rad(4), ink)
	})
}
