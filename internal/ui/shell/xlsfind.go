package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type xlsFind struct {
	open, focus bool
	position    sheet.Ref
	matched     bool
	form        *ui.Signal[xlsFindFormValues]
}

type xlsFindFormValues struct {
	mode        string
	query       string
	replacement string
}

func (d *xlsFind) modeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsFindFormValues) *string { return &v.mode })
}

func (d *xlsFind) querySignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsFindFormValues) *string { return &v.query })
}

func (d *xlsFind) replacementSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *xlsFindFormValues) *string { return &v.replacement })
}

func (x *xlsDocument) openFind(mode string) {
	{
		var nextOpen bool
		var nextFocus bool
		var nextMode string
		nextOpen, nextFocus, nextMode = true, true, mode
		x.find.open = nextOpen
		x.find.focus = nextFocus
		x.find.modeSignal().Set(nextMode)
	}
}

func (s *Shell) drawXLSFind(c *ui.Context, x *xlsDocument) {
	d := &x.find
	if !d.open {
		return
	}
	p := s.palette()
	ui.Row(c, func() {
		ui.Select(c, d.modeSignal(), ui.Opts(i18n.T("ribbon.toolbar.find"), i18n.T("word.review.replace"), i18n.T("word.review.goTo"))).A11yLabel(i18n.T("ribbon.toolbar.findAndReplace")).Layout(layout.W(85)).Changed()
		field := ui.Input(c, d.querySignal()).A11yLabel(d.modeSignal().Peek()).Placeholder(d.modeSignal().Peek()).Layout(layout.W(170))
		field.Changed()
		if d.focus {
			field.Focus().SelectAll()
			d.focus = false
		}
		if d.modeSignal().Peek() == i18n.T("word.review.replace") {
			ui.Input(c, d.replacementSignal()).A11yLabel(i18n.T("word.spelling.replaceWith")).Placeholder(i18n.T("word.spelling.replaceWith")).Layout(layout.W(150)).Changed()
			if s.xlsDialogButton(c, i18n.T("word.review.replace"), false, false) {
				xlsToast(x.replaceFound(false))
			}
			if s.xlsDialogButton(c, i18n.T("word.review.replaceAll"), false, false) {
				xlsToast(x.replaceFound(true))
			}
		}
		if d.modeSignal().Peek() == i18n.T("word.review.goTo") {
			if s.xlsDialogButton(c, i18n.T("sheet.find.goTo"), true, false) || field.Submitted() {
				ws, v := x.current()
				if err := v.GoTo(ws, d.querySignal().Peek()); err != nil {
					xlsToast(err)
				} else {
					v.Reveal(v.Active())
					x.updateSelection()
				}
			}
		} else {
			if s.xlsDialogButton(c, i18n.T("pdf.find.previous"), false, false) {
				xlsToast(x.findNext(true))
			}
			if s.xlsDialogButton(c, i18n.T("pdf.find.next"), false, false) || field.Submitted() {
				xlsToast(x.findNext(false))
			}
		}
		if s.xlsDialogButton(c, i18n.T("shell.commands.close"), false, false) {
			d.open, d.matched = false, false
			c.SetFocus(x.gridID)
		}
	}, layout.H(39), layout.Middle(), layout.Gap(6), layout.Padding(geom.Insets{Left: 8, Right: 8})).Bg(p.Panel)
}

func (x *xlsDocument) findNext(previous bool) error {
	d := &x.find
	if d.querySignal().Peek() == "" {
		return nil
	}
	ws, v := x.current()
	pos := v.Active()
	if d.matched {
		pos = d.position
	}
	needle := strings.ToLower(d.querySignal().Peek())
	first, last, before, after := sheet.Ref{}, sheet.Ref{}, sheet.Ref{}, sheet.Ref{}
	any, hasBefore, hasAfter := false, false, false
	ws.Iter(xlsRange(0, 0, sheet.MaxRows-1, sheet.MaxCols-1), func(row, col int, cell sheet.Cell) bool {
		if !ws.RowVisible(row) || ws.Hidden(false, col) || !strings.Contains(strings.ToLower(xlsCellText(cell.Value)), needle) {
			return true
		}
		ref := sheet.Ref{Row: row, Col: col}
		if !any {
			first = ref
		}
		any, last = true, ref
		if row < pos.Row || row == pos.Row && col < pos.Col {
			before, hasBefore = ref, true
		}
		if !hasAfter && (row > pos.Row || row == pos.Row && col > pos.Col) {
			after, hasAfter = ref, true
		}
		return !hasAfter || previous
	})
	if !any {
		d.matched = false
		return i18n.Error("sheet.find.noMatchesFound")
	}
	next := first
	if previous {
		next = last
		if hasBefore {
			next = before
		}
	} else if hasAfter {
		next = after
	}
	d.position, d.matched = next, true
	_ = v.GoTo(ws, sheet.FormatRef(next))
	v.Reveal(next)
	x.updateSelection()
	return nil
}

func (x *xlsDocument) replaceFound(all bool) error {
	d := &x.find
	if d.querySignal().Peek() == "" {
		return nil
	}
	ws, _ := x.current()
	var ops []sheet.Op
	apply := func(r, c int, cell sheet.Cell) bool {
		value := xlsCellText(cell.Value)
		i := strings.Index(strings.ToLower(value), strings.ToLower(d.querySignal().Peek()))
		if i >= 0 && i+len(d.querySignal().Peek()) <= len(value) {
			value = value[:i] + d.replacementSignal().Peek() + value[i+len(d.querySignal().Peek()):]
			cell.Formula = ""
			cell.Value = sheet.Value{Kind: sheet.String, Str: value}
			ops = append(ops, sheet.SetCells{Sheet: ws.Name(), At: sheet.Ref{Row: r, Col: c}, Cells: [][]sheet.Cell{{cell}}})
		}
		return true
	}
	if all {
		ws.Iter(xlsRange(0, 0, sheet.MaxRows-1, sheet.MaxCols-1), apply)
	} else {
		if !d.matched {
			if err := x.findNext(false); err != nil {
				return err
			}
		}
		at := d.position
		apply(at.Row, at.Col, ws.Cell(at.Row, at.Col))
	}
	if len(ops) == 0 {
		return i18n.Error("sheet.find.noMatchesFound")
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}
