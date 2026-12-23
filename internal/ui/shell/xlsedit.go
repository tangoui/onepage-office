package shell

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/editor"
	"github.com/tangoui/tango/ui/editor/buffer"
	editortheme "github.com/tangoui/tango/ui/editor/theme"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/sheet/formula"
	"onepage-office/internal/ui/sheetview"
	"onepage-office/internal/ui/widget"
)

type xlsEditing struct {
	cell, bar         *editor.State
	sheetName         string
	position, pointed sheet.Ref
	point             sheetview.ReferenceEdit
	refs              []sheetview.ColoredRef
	decorated         string
	keys              []input.KeyEvent
	fromBar, focus    bool
	replacing         bool
	composing         bool
	hasFocus          bool
	editorID          ui.ID
	editorRect        geom.Rect
	completionIndex   int
	dismissed         string
	textRevision      *ui.Signal[struct{}]
	refsRevision      *ui.Signal[struct{}]
	unsubscribe       func()
}

type xlsPendingEdit struct {
	sheetName string
	position  sheet.Ref
	value     string
}

func (e *xlsEditing) activeEditor() *editor.State {
	if e.fromBar {
		return e.bar
	}
	return e.cell
}

func (x *xlsDocument) closeEdit() {
	e := x.edit
	x.edit = nil
	if e.unsubscribe != nil {
		e.unsubscribe()
	}
	e.cell.Close()
	e.bar.Close()
	formSignal(&x.editRevision).Notify()
}

func (x *xlsDocument) warmXLSEditor(c *ui.Context) {
	family := c.Theme.FontFamily
	if family == "" {
		family = "system-ui"
	}
	if family == x.editorFont {
		return
	}
	x.editorFont = family
	// The base theme loads Tango's editor language and theme data on the
	// first call. Resolve the UI font and its CJK fallback before typing.
	editortheme.Base("vs")
	options := c.TextOpts(text.Options{NoWrap: true})
	for _, size := range []float32{12.8, 13} {
		style := c.TextStyle(size, text.Regular)
		style.FontFamily = family
		text.Measure(i18n.T("sheet.edit.a1Sum12"), style, options)
		style.Mono = true
		style.LineHeight = 22
		text.Measure(i18n.T("sheet.edit.a1Sum12"), style, options)
	}
}

func (s *Shell) beginXLSEdit(c *ui.Context, x *xlsDocument, initial *string, fromBar bool) {
	if x.edit != nil {
		x.edit.fromBar, x.edit.focus = fromBar, true
		formSignal(&x.editRevision).Notify()
		return
	}
	ws, v := x.current()
	position := v.Active()
	if merge, ok := v.grid.MergeAt(position.Row, position.Col); ok {
		position = merge.Start
	}
	if ws.Protected() && x.book.Style(ws.Cell(position.Row, position.Col).StyleID).Locked {
		widget.Toast(i18n.T("sheet.edit.theWorksheetIsProtectedLockedCellsCanT"))
		return
	}
	value := sheetview.EditText(ws.Cell(position.Row, position.Col), initial)
	model := editor.NewModel("", value, nil)
	t := editortheme.Base("vs")
	if s.palette().Panel.R < 100 {
		t = editortheme.Base("vs-dark")
	}
	cell, bar := editor.NewView(model, t), editor.NewView(model, t)
	for _, state := range []*editor.State{cell, bar} {
		state.Options = editor.Options{
			FontSize: 13, LineHeight: 22, LineNumbers: editor.LineNumbersOff, LineDecorationsWidth: 5,
			CursorWidth: 1, NoScrollBeyondLastLine: true, FontFamily: x.editorFont,
			MatchBrackets: editor.MatchBracketsNever, RenderLineHighlight: editor.RenderLineHighlightNone,
		}
		state.MoveCaret(len(value), false)
	}
	x.edit = &xlsEditing{
		cell: cell, bar: bar, sheetName: ws.Name(), position: position, pointed: position,
		fromBar: fromBar, focus: true, replacing: initial != nil,
	}
	revision := formSignal(&x.edit.textRevision)
	x.edit.unsubscribe = model.Subscribe(func(editor.ModelChange) { revision.Notify() })
	before := v.scrollPosition()
	v.Reveal(position)
	v.publishScroll(before)
	formSignal(&x.editRevision).Notify()
}

func (s *Shell) finishXLSEdit(c *ui.Context, x *xlsDocument, commit bool) {
	e := x.edit
	if e == nil {
		return
	}
	if commit {
		value := e.cell.Snapshot().String()
		if err := x.setCellInput(e.sheetName, e.position, value); err != nil {
			widget.Toast(err.Error())
			return
		}
	}
	x.closeEdit()
	c.SetFocus(x.gridID)
	if commit {
		widget.Changed(c)
	}
}

func (x *xlsDocument) setCellInput(name string, at sheet.Ref, value string) error {
	if x.calculating {
		x.pendingEdits = append(x.pendingEdits, xlsPendingEdit{name, at, value})
		return nil
	}
	ws := x.book.Sheet(name)
	if ws == nil {
		return i18n.Error("sheet.edit.worksheetDeleted")
	}
	prior := ws.Cell(at.Row, at.Col)
	if ws.Protected() && x.book.Style(prior.StyleID).Locked {
		return i18n.Error("sheet.edit.theWorksheetIsProtectedLockedCellsCanT")
	}
	if value == sheetview.EditText(prior, nil) {
		return nil
	}
	names := []string{name}
	if x.groupSheets {
		names = x.sheetNames()
	}
	var ops []sheet.Op
	for _, target := range names {
		targetSheet := x.book.Sheet(target)
		prior := targetSheet.Cell(at.Row, at.Col)
		if targetSheet.Protected() && x.book.Style(prior.StyleID).Locked {
			return fmt.Errorf(i18n.T("sheet.edit.worksheetIsProtectedLockedCellsCanTBe"), target)
		}
		cell, format := sheetview.ParseEntry(value, prior)
		if err := x.book.ValidateInput(target, at, cell); err != nil {
			return err
		}
		ops = append(ops, sheet.SetCells{Sheet: target, At: at, Cells: [][]sheet.Cell{{cell}}})
		if format != nil {
			ops = append(ops, sheet.SetStyle{Sheet: target, Rng: sheet.Range{Start: at, End: at}, Patch: sheet.StylePatch{NumFmt: format}})
		}
	}
	if err := x.mutate(ops...); err != nil {
		return err
	}
	if expression, ok := strings.CutPrefix(strings.TrimSpace(value), "="); ok {
		if name, _, found := strings.Cut(expression, "("); found {
			x.recordXLSFunction(strings.TrimSpace(name))
		}
	}
	refs := make([]sheet.Ref, 0, len(names))
	for _, target := range names {
		at.Sheet = target
		refs = append(refs, at)
	}
	x.recalc(refs)
	return nil
}

func (x *xlsDocument) recalc(dirty []sheet.Ref) {
	if x.calculating {
		x.calcAgain = true
		return
	}
	if !x.book.ManualCalculation() {
		x.calculate(dirty, "")
	}
}

func (x *xlsDocument) calculate(dirty []sheet.Ref, scope string) {
	x.calculating = true
	run := func() (string, error) {
		var err error
		if scope == "" {
			err = x.book.Recalc(context.Background(), dirty)
		} else {
			err = x.book.RecalcSheet(context.Background(), scope)
		}
		cycles := x.book.CircularRefs()
		if len(cycles) == 0 {
			return "", err
		}
		first := cycles[0]
		first.Sheet = ""
		return i18n.T("sheet.edit.circularReference") + sheet.FormatRef(first), err
	}
	finish := func(status string, err error) {
		if x.book == nil {
			return
		}
		x.calculating = false
		x.calcStatus = status
		x.updateSelection()
		xlsToast(err)
		x.finishXLSWork()
	}
	if x.calcPost == nil {
		finish(run())
		return
	}
	wait := make(chan struct{})
	x.calcWait = wait
	go func() {
		status, err := run()
		close(wait)
		x.calcPost(func() { finish(status, err) })
	}()
}

func (x *xlsDocument) finishXLSWork() {
	for len(x.pendingEdits) > 0 && !x.calculating {
		next := x.pendingEdits[0]
		x.pendingEdits = x.pendingEdits[1:]
		xlsToast(x.setCellInput(next.sheetName, next.position, next.value))
	}
	if x.calcAgain && !x.calculating {
		x.calcAgain = false
		x.recalc(nil)
	}
	if !x.calculating && len(x.pendingEdits) == 0 && x.afterCalc != nil {
		finishSave := x.afterCalc
		x.afterCalc = nil
		finishSave()
	}
}

func (x *xlsDocument) inputStatus() string {
	if e := x.edit; e != nil {
		if e.replacing {
			return i18n.T("pdf.sign.type")
		}
		return i18n.T("word.review.edit")
	}
	if x.calcStatus != "" {
		return x.calcStatus
	}
	return i18n.T("statusbar.ready")
}

func (x *xlsDocument) captureEditKey(key input.KeyEvent) (captured, editing bool) {
	e := x.edit
	if e == nil || e.editorID == 0 || !e.hasFocus || x.functions.open {
		return false, false
	}
	switch key.Key {
	case input.KeyEnter, input.KeyTab, input.KeyEscape:
		captured = !e.composing && !xlsModifier(key.Mods)
	case input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown:
		state := e.activeEditor()
		value, caret := state.Snapshot().String(), state.Primary().Head
		_, matches := sheetview.FunctionMatches(value, caret)
		captured = !e.composing && (e.point.CanInsert(value, caret) ||
			(len(matches) > 0 && e.dismissed != value && (key.Key == input.KeyUp || key.Key == input.KeyDown)))
	}
	if captured && key.Down {
		e.keys = append(e.keys, key)
		formSignal(&x.editKeysRevision).Notify()
	}
	return captured, true
}

func (s *Shell) xlsEditCommands(c *ui.Context, x *xlsDocument) {
	e := x.edit
	if e == nil || len(e.keys) == 0 {
		return
	}
	for _, key := range e.keys {
		state := e.activeEditor()
		value, caret := state.Snapshot().String(), state.Primary().Head
		start, matches := sheetview.FunctionMatches(value, caret)
		if len(matches) > 0 && e.dismissed != value {
			e.completionIndex = min(e.completionIndex, len(matches)-1)
			switch key.Key {
			case input.KeyUp:
				e.completionIndex = (e.completionIndex + len(matches) - 1) % len(matches)
				continue
			case input.KeyDown:
				e.completionIndex = (e.completionIndex + 1) % len(matches)
				continue
			case input.KeyEnter, input.KeyTab:
				e.complete(start, matches[e.completionIndex].Name)
				continue
			case input.KeyEscape:
				e.dismissed = value
				continue
			}
		}
		switch key.Key {
		case input.KeyEnter, input.KeyTab:
			if key.Mods.Has(input.ModAlt) && key.Key == input.KeyEnter {
				state.Insert("\n")
				continue
			}
			s.finishXLSEdit(c, x, true)
			if x.edit == nil {
				ws, view := x.current()
				view.Cycle(ws, key.Key == input.KeyEnter, key.Mods.Has(input.ModShift))
				before := view.scrollPosition()
				view.Reveal(view.Active())
				view.publishScroll(before)
				x.updateSelection()
			}
		case input.KeyEscape:
			s.finishXLSEdit(c, x, false)
		default:
			ws, view := x.current()
			var ref sheetview.Selection
			_ = ref.GoTo(ws, sheet.FormatRef(e.pointed))
			switch key.Key {
			case input.KeyLeft:
				ref.Move(ws, 0, -1, false, false)
			case input.KeyRight:
				ref.Move(ws, 0, 1, false, false)
			case input.KeyUp:
				ref.Move(ws, -1, 0, false, false)
			case input.KeyDown:
				ref.Move(ws, 1, 0, false, false)
			}
			e.pointed = ref.Active()
			e.insertRef(ws.Name(), ref.Primary())
			before := view.scrollPosition()
			view.Reveal(e.pointed)
			view.publishScroll(before)
		}
	}
	e.keys = e.keys[:0]
	formSignal(&x.editRevision).Notify()
}

func (e *xlsEditing) replace(value string, caret int) {
	state := e.activeEditor()
	_ = state.Edit([]buffer.Edit{{Start: 0, End: state.Snapshot().Len(), Text: value}}, buffer.Selection{Anchor: caret, Head: caret})
}

func (e *xlsEditing) complete(start int, name string) {
	state := e.activeEditor()
	value, caret := sheetview.AcceptFunction(state.Snapshot().String(), start, state.Primary().Head, name)
	e.replace(value, caret)
}

func (e *xlsEditing) insertRef(name string, target sheet.Range) bool {
	state := e.activeEditor()
	value, caret, ok := e.point.Insert(state.Snapshot().String(), state.Primary().Head, e.sheetName, name, target)
	if ok {
		e.replace(value, caret)
	}
	return ok
}

func (e *xlsEditing) decorate() {
	value := e.cell.Snapshot().String()
	if value == e.decorated {
		return
	}
	e.decorated = value
	refs := sheetview.ColoredRefs(value)
	if !slices.Equal(e.refs, refs) {
		e.refs = refs
		formSignal(&e.refsRevision).Notify()
	}
	ds := make([]editor.Decoration, 0, len(e.refs))
	for _, ref := range e.refs {
		ds = append(ds, editor.Decoration{Start: ref.Start, End: ref.End,
			Options: &editor.DecorationOptions{Inline: &editor.InlineStyle{Color: ref.Color}}})
	}
	e.cell.Model.SetDecorations("formula-references", ds)
}

func (s *Shell) drawXLSFormulaField(c *ui.Context, x *xlsDocument, ws *sheet.Sheet, view *xlsSheetView) {
	formSignal(&x.editRevision).Get(c)
	if e := x.edit; e != nil {
		formSignal(&e.textRevision).Get(c)
	}
	p := s.palette()
	if e := x.edit; e != nil && e.fromBar {
		s.drawXLSEditor(c, x, true, layout.H(24), layout.Grow(1), layout.MinW(0))
		return
	}
	active := view.Active()
	value := sheetview.EditText(ws.Cell(active.Row, active.Col), nil)
	if x.edit != nil {
		value = x.edit.cell.Snapshot().String()
	}
	box := ui.Row(c, func() { label(c, value, 12.8, p.Ink).FontFamily(x.editorFont) },
		layout.H(24), layout.Grow(1), layout.MinW(0), layout.PadVH(0, 6), layout.Middle()).Clip()
	if buttonHit(c, box, i18n.T("ribbon.toolbar.formulaBar"), false, p.Panel).Clicked {
		s.beginXLSEdit(c, x, nil, true)
	}
}

func (s *Shell) drawXLSCellEditor(c *ui.Context, x *xlsDocument, ws *sheet.Sheet, v *xlsSheetView) {
	formSignal(&x.editRevision).Get(c)
	e := x.edit
	if e == nil || e.fromBar || !strings.EqualFold(e.sheetName, ws.Name()) {
		return
	}
	formSignal(&e.textRevision).Get(c)
	request := v.grid.RectOf(e.position.Row, e.position.Col)
	if request.Empty() {
		return
	}
	value := e.cell.Snapshot().String()
	shaped := text.Measure(value, c.TextStyle(13, text.Regular), c.TextOpts(text.Options{NoWrap: true}))
	w := min(max(request.W, shaped.W+25), min(700, v.grid.Viewport.W-request.X))
	h := max(request.H, shaped.H+3)
	s.drawXLSEditor(c, x, false, layout.Abs(request.X, request.Y, layout.Unset, layout.Unset), layout.Size(w, h))
}

func (s *Shell) drawXLSEditor(c *ui.Context, x *xlsDocument, fromBar bool, opts ...layout.Option) {
	e := x.edit
	e.decorate()
	w := editor.View(c, e.activeEditor()).Layout(opts...)
	box := w.Box()
	name := i18n.T("sheet.edit.cellEditing")
	if fromBar {
		name = i18n.T("ribbon.toolbar.formulaBar")
	} else {
		accent := s.palette().XLS
		box.PaintOver(func(l *paint.List, r geom.Rect) {
			l.Stroke(r.Inset(geom.All(.5)), geom.Rad(0), 1.5, accent)
		})
	}
	box.Semantics(a11y.RoleTextbox, name)
	e.editorID = box.ID()
	e.editorRect = box.Rect()
	if e.focus {
		c.SetFocus(box.ID())
		e.focus = false
	}
	e.hasFocus = c.Focused() == box.ID()
	composition, _ := c.CompositionFor(box.ID())
	e.composing = composition != ""
	c.CaptureTab(box.ID())
	c.ClaimEscape(box.ID())
	if !x.functions.open {
		s.drawXLSAssist(c, x, w)
	}
}

func (s *Shell) drawXLSAssist(c *ui.Context, x *xlsDocument, w *editor.ViewW) {
	e := x.edit
	state := e.activeEditor()
	caret := state.Primary().Head
	value := state.Snapshot().String()
	start, matches := sheetview.FunctionMatches(value, caret)
	if len(matches) > 0 && value != e.dismissed {
		p := s.palette()
		e.completionIndex = min(e.completionIndex, len(matches)-1)
		ui.Overlay(c, ui.OverlayOptions{Anchor: w.Box().ID(), Place: ui.BottomStart, Offset: 3}, func() {
			ui.Scroll(c, func() {
				for i, fn := range matches {
					ui.Key(c, fn.Name, func() {
						ink := p.Ink
						if i == e.completionIndex {
							ink = p.XLS
						}
						row := ui.Row(c, func() {
							label(c, fn.Name, 12.5, ink).FontFamily("monospace").Strong().
								Layout(layout.MinW(74), layout.Shrink(0))
							label(c, fn.Desc, 11, p.Ink3).Ellipsis().Layout(layout.MinW(0))
						}, layout.H(29), layout.Gap(10), layout.Middle(), layout.PadVH(0, 8)).Radius(5)
						if i == e.completionIndex {
							row.Bg(p.KindSoft(x.doc.Kind))
						}
						row.Semantics(a11y.RoleOption, fn.Name)
						if row.Interact(input.CursorPointer).Clicked {
							e.complete(start, fn.Name)
							c.SetFocus(e.editorID)
						}
					})
				}
			}, layout.H(float32(min(len(matches), 8)*29)), layout.W(272), layout.Gap(0))
		}, layout.Pad(4)).Bg(p.Panel).Radius(8).Shadow(paperShadow()).Semantics(a11y.RoleListbox, i18n.T("sheet.edit.formulaAutocomplete"))
		return
	}
	if fn, _, ok := sheetview.FunctionAt(value, caret); ok {
		p := s.palette()
		w.MountContent(caret, ui.BottomStart, func() {
			ui.Row(c, func() {
				label(c, fn.Name+"("+fn.Signature+")", 12, p.Ink2).FontFamily("monospace")
				link := ui.Row(c, func() { label(c, i18n.T("sheet.edit.functionDescription"), 12, p.XLS) }, layout.PadVH(3, 5))
				if buttonHit(c, link, i18n.T("sheet.edit.functionDescription"), false, p.Hover).Clicked {
					x.openFunctions(fn.Name)
				}
			}, layout.Middle(), layout.PadVH(3, 8)).Bg(p.Panel).Border(1, p.Line).Radius(6)
		})
	}
}

func paintXLSReferences(l *paint.List, x *xlsDocument, g sheetview.Grid, name string) {
	if x.edit == nil {
		return
	}
	for _, ref := range x.edit.refs {
		target := ref.Range.Start.Sheet
		if target == "" {
			target = x.edit.sheetName
		}
		if !strings.EqualFold(target, name) {
			continue
		}
		if rect := g.RangeRect(ref.Range); !rect.Empty() {
			tint := ref.Color
			tint.A = 26
			l.Fill(rect, geom.Rad(0), tint)
			l.Stroke(rect.Inset(geom.All(.5)), geom.Rad(0), 1.5, ref.Color)
			l.Fill(geom.R(rect.Right()-2, rect.Bottom()-2, 5, 5), geom.Rad(0), ref.Color)
		}
	}
}

type xlsFunctions struct {
	open       bool
	category   string
	selected   string
	queryState *ui.Signal[string]
}

func (d *xlsFunctions) querySignal() *ui.Signal[string] {
	return formSignal(&d.queryState)
}

func (x *xlsDocument) openFunctions(name string) {
	if name == "" {
		name = "SUM"
	}
	x.functions = xlsFunctions{open: true, category: i18n.T("home.all"), selected: name}
}

var xlsFunctionsList = formula.Functions()

func (s *Shell) drawXLSFunctions(c *ui.Context, x *xlsDocument) {
	if !x.functions.open {
		return
	}
	f := &x.functions
	p := s.palette()
	categories := []string{i18n.T("home.all"), i18n.T("palette.common"), i18n.T("ribbon.toolbar.financial"), i18n.T("ribbon.toolbar.logical"), i18n.T("ribbon.toolbar.text"), i18n.T("ribbon.toolbar.dateTime"), i18n.T("ribbon.toolbar.lookupReference"), i18n.T("sheet.edit.math"), i18n.T("sheet.edit.statistical")}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.insertFunction"), Width: 460, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, i18n.T("sheet.edit.searchForAFunction"), 12.5, p.Ink2).Layout(layout.W(85))
					if ui.Input(c, f.querySignal()).A11yLabel(i18n.T("sheet.edit.searchForAFunction")).Placeholder(i18n.T("sheet.edit.enterAFunctionNameOrWhatItDoes")).
						Layout(layout.Grow(1), layout.MinW(0)).Changed() {
						query := strings.TrimSpace(f.querySignal().Peek())
						for _, fn := range xlsFunctionsList {
							if strings.HasPrefix(fn.Name, strings.ToUpper(query)) || strings.Contains(fn.Desc, query) {
								f.category, f.selected = i18n.T("home.all"), fn.Name
								break
							}
						}
					}
				}, layout.Gap(12), layout.Middle())
				s.xlsFieldValue(c, i18n.T("sheet.edit.selectACategory"), func() string { return f.category }, func(next string) { f.category = next }, ui.Opts(categories...))
				ui.Scroll(c, func() {
					for _, fn := range xlsFunctionsList {
						if f.category != i18n.T("home.all") && f.category != i18n.T(fn.Category) {
							continue
						}
						ui.Key(c, fn.Name, func() {
							box := ui.Row(c, func() { label(c, fn.Name, 12.5, p.Ink).FontFamily("monospace") },
								layout.H(23), layout.PadVH(0, 8), layout.Middle()).Radius(4)
							if f.selected == fn.Name {
								box.Bg(p.KindSoft(x.doc.Kind))
							}
							if buttonHit(c, box, fn.Name, false, p.Hover).Clicked {
								f.selected = fn.Name
							}
						})
					}
				}, layout.H(180), layout.Pad(3)).Border(1, p.Line).Radius(6)
				if i := slices.IndexFunc(xlsFunctionsList, func(fn formula.FuncInfo) bool { return fn.Name == f.selected }); i >= 0 {
					fn := xlsFunctionsList[i]
					label(c, fn.Name+"("+fn.Signature+")", 12.5, p.Ink).Strong()
					ui.Text(c, fn.Desc).Size(12.5).Color(p.Ink2)
				}
			}, layout.Pad(16), layout.Gap(7), layout.Stretch())
		},
		OnOK: func() bool {
			x.recordXLSFunction(f.selected)
			if x.edit == nil {
				value := "=" + f.selected + "("
				s.beginXLSEdit(c, x, &value, false)
			} else {
				x.edit.activeEditor().Insert(f.selected + "(")
				x.edit.focus = true
			}
			return true
		},
	}, &f.open)
}
