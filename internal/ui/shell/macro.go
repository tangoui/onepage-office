package shell

import (
	"context"
	"errors"
	"github.com/tangoui/tango/ui"
	"slices"
	"time"
	"unicode/utf8"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/macro"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/plugin"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type macroEntry struct {
	name, source string
	readOnly     bool
	run          func(context.Context, *macro.Document) (macro.Result, error)
}

type macroRun struct {
	doc      *workspace.Doc
	started  time.Time
	cancel   context.CancelFunc
	managed  bool
	stopping bool
}

type macroShell struct {
	permissions   map[*workspace.Doc]*macro.Permission
	disabled      bool
	open, editing bool
	owner         *workspace.Doc
	entries       []macroEntry
	index         int
	status        string
	run           *macroRun
	showMessage   bool
	editor        *ui.Signal[macroShellEditorValues]
	messageState  *ui.Signal[string]
}

type macroShellEditorValues struct {
	name   string
	source string
}

func (d *macroShell) messageSignal() *ui.Signal[string] {
	return formSignal(&d.messageState)
}

func (d *macroShell) nameSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.editor), func(v *macroShellEditorValues) *string { return &v.name })
}

func (d *macroShell) sourceSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.editor), func(v *macroShellEditorValues) *string { return &v.source })
}

func (s *Shell) SetMacrosDisabled(disabled bool) {
	disabled = disabled || !s.MacrosAllowed()
	s.macros.disabled = disabled
	for _, permission := range s.macros.permissions {
		permission.SetBlocked(disabled)
	}
	if run := s.macros.run; disabled && run != nil && run.managed {
		run.cancel()
		run.stopping = true
	}
}

func (s *Shell) macroPermission(doc *workspace.Doc) *macro.Permission {
	m := &s.macros
	if m.permissions == nil {
		m.permissions = make(map[*workspace.Doc]*macro.Permission)
	}
	if m.permissions[doc] == nil {
		p := new(macro.Permission)
		p.SetBlocked(m.disabled)
		m.permissions[doc] = p
	}
	return m.permissions[doc]
}

type macroStorage interface {
	MacroData() []byte
	HasMacroData() bool
}

func macroStorageFor(tab *workspace.Doc) macroStorage {
	switch d := tab.Payload.(type) {
	case *wordDocument:
		if d.editor != nil {
			return d.editor.Document
		}
	case *xlsDocument:
		if d.book != nil {
			return d.book
		}
	case *pptDocument:
		if d.p != nil {
			return d.p
		}
	}
	return nil
}

func (s *Shell) macroReady() bool { return macroStorageFor(s.ws.Active()) != nil }

func macroWritable(tab *workspace.Doc) bool {
	switch d := tab.Payload.(type) {
	case *wordDocument:
		return d.editor != nil && !d.editor.Document.Settings.ReadOnly
	case *xlsDocument:
		return d.book != nil && !d.calculating
	case *pptDocument:
		return d.p != nil
	}
	return false
}

func writeMacroLibrary(tab *workspace.Doc, data []byte) error {
	if !macroWritable(tab) {
		return macro.ErrBlocked
	}
	switch d := tab.Payload.(type) {
	case *wordDocument:
		d.editor.SetMacroData(data)
		tab.Dirty = d.editor.Dirty()
	case *xlsDocument:
		return d.mutate(sheet.SetMacroData{Data: data})
	case *pptDocument:
		before := d.p.MacroData()
		after := slices.Clone(data)
		d.record(pptHistoryEntry{restore: func() { d.p.SetMacroData(before) }, reverse: func() { d.p.SetMacroData(after) }})
		d.p.SetMacroData(data)
		d.changed(tab)
	}
	return nil
}

func (s *Shell) runManagedMacro(entry macroEntry) error {
	doc := s.macros.owner
	if doc == nil || doc != s.ws.Active() {
		return macro.ErrChanged
	}
	if err := s.macroPermission(doc).Check(); err != nil {
		return err
	}
	run := entry.run
	if run == nil {
		run = func(ctx context.Context, document *macro.Document) (macro.Result, error) {
			return macro.RunJS(ctx, entry.source, document)
		}
	}
	return s.startDocumentScript(doc, true, run)
}

// RunPlugin runs an installed plugin through the same document sandbox as macros.
func (s *Shell) RunPlugin(invocation plugin.Invocation, target *workspace.Doc) error {
	if s.st.Policy().DisablePlugins {
		return macro.ErrBlocked
	}
	if target != s.ws.Active() {
		return macro.ErrChanged
	}
	return s.startDocumentScript(target, false, func(ctx context.Context, document *macro.Document) (macro.Result, error) {
		return macro.RunJS(ctx, invocation.Script, document)
	})
}

func (s *Shell) startDocumentScript(doc *workspace.Doc, managed bool, eval func(context.Context, *macro.Document) (macro.Result, error)) error {
	if s.macros.run != nil {
		return i18n.Error("macro.running")
	}
	if !macroWritable(doc) {
		return i18n.Error("macro.unavailable")
	}
	payload := doc.Payload
	var snapshot *macro.Document
	switch d := payload.(type) {
	case *wordDocument:
		snapshot = macro.FromWord(d.editor.Document)
	case *xlsDocument:
		snapshot = macro.FromWorkbook(d.book)
	case *pptDocument:
		snapshot = macro.FromPresentation(d.p)
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &macroRun{doc: doc, started: time.Now(), cancel: cancel, managed: managed}
	s.macros.run = run
	work := func() {
		result, err := eval(ctx, snapshot)
		finish := func() {
			defer cancel()
			if s.macros.run != run {
				return
			}
			s.macros.run = nil
			if !slices.Contains(s.ws.Docs(), doc) || doc.Payload != payload {
				return
			}
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			if managed && s.macros.disabled {
				err = macro.ErrBlocked
			}
			if err == nil {
				err = applyMacroResult(doc, result)
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					widget.Toast(i18n.T("macro.stopped"))
					return
				}
				s.showMacroMessage(macroError(err))
				return
			}
			if len(result.Messages) == 0 {
				widget.Toast(i18n.T("macro.finished"))
				return
			}
			s.showMacroMessage(joinMacroMessages(result.Messages))
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
	return nil
}

func applyMacroResult(tab *workspace.Doc, r macro.Result) error {
	if !macroWritable(tab) {
		return macro.ErrChanged
	}
	switch d := tab.Payload.(type) {
	case *wordDocument:
		if err := d.editor.ApplyMacroParagraphs(r.Paragraphs); err != nil {
			return err
		}
		tab.Dirty = d.editor.Dirty()
	case *xlsDocument:
		if err := r.ApplyWorkbook(d.book); err != nil {
			return err
		}
		tab.Dirty = d.book.Dirty()
		if len(r.Cells) > 0 {
			refs := make([]sheet.Ref, len(r.Cells))
			for i, edit := range r.Cells {
				refs[i] = edit.Ref
			}
			d.recalc(refs)
		}
	case *pptDocument:
		return d.applyMacroShapes(tab, r.Shapes)
	}
	return nil
}

func (d *pptDocument) applyMacroShapes(tab *workspace.Doc, edits []macro.ShapeChange) error {
	if len(edits) == 0 {
		return nil
	}
	shapes := make([]*pptx.SpShape, len(edits))
	for i, e := range edits {
		if e.Slide < 0 || e.Slide >= len(d.p.Slides) {
			return macro.ErrChanged
		}
		for _, item := range d.p.Slides[e.Slide].Shapes {
			if shape, ok := item.(*pptx.SpShape); ok && shape.ID == e.ID {
				shapes[i] = shape
				break
			}
		}
		if shapes[i] == nil || shapes[i].Text.PlainText() != e.Before {
			return macro.ErrChanged
		}
	}
	d.recordDeck()
	d.edit = nil
	for i, e := range edits {
		shape := shapes[i]
		if shape.Text == nil {
			shape.Text = &dml.TextBody{}
		}
		if len(shape.Text.Paras) == 0 {
			shape.Text.Paras = []dml.Para{{}}
		}
		last := len(shape.Text.Paras) - 1
		length := 0
		for _, run := range shape.Text.Paras[last].Runs {
			if run.Kind == "br" {
				length++
			} else {
				length += utf8.RuneCountInString(run.Text)
			}
		}
		replacePPTText(shape.Text, pptTextPos{}, pptTextPos{last, length}, e.Text)
		d.autofit(shape)
		slide := d.p.Slides[e.Slide]
		slide.Touch()
		delete(d.thumbs, slide)
		d.versions[slide]++
	}
	d.changed(tab)
	return nil
}
