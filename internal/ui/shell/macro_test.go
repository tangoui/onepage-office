package shell

import (
	"errors"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/macro"
	"onepage-office/internal/core/ooxml/docx"
)

func TestDocumentMacroRequiresConsentAndHonorsPolicy(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driver := driverFor(s)
	s.openMacroManager()
	state := &s.macros
	state.nameSignal().Set("Example")
	state.sourceSignal().Set(`ActiveDocument.Paragraphs(1).Range.Text = "Hello";`)
	if !s.saveMacroEditor() {
		t.Fatal(state.status)
	}
	if err := s.runManagedMacro(state.entries[0]); !errors.Is(err, macro.ErrDisabled) {
		t.Fatalf("error = %v", err)
	}
	state.open = false
	s.changed()
	driver.Settle()
	click(t, driver, a11y.RoleButton, i18n.T("macro.enable"))
	state.open = false
	s.SetMacrosDisabled(true)
	if err := s.runManagedMacro(state.entries[0]); !errors.Is(err, macro.ErrBlocked) {
		t.Fatalf("error = %v", err)
	}
	s.SetMacrosDisabled(false)
	if err := s.runManagedMacro(state.entries[0]); !errors.Is(err, macro.ErrDisabled) {
		t.Fatalf("policy change retained permission: %v", err)
	}
}

func TestWordMacroCommitsOneHistoryStep(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driverFor(s)
	d := s.activeDocument().editor
	source := `ActiveDocument.Paragraphs(1).Range.Text = "Hello";`
	s.openMacroManager()
	entry := macroEntry{name: "Example", source: source}
	s.macroPermission(s.ws.Active()).Enable()
	if err := s.runManagedMacro(entry); err != nil {
		t.Fatal(err)
	}
	p := d.Document.Body[0].(*docx.Paragraph)
	if p.Text() != "Hello" || !d.Undo() || p.Text() != "" || d.Undo() {
		t.Fatalf("history or text: %q", p.Text())
	}
}

func TestMacroManagerControlsAreNamed(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driver := driverFor(s)
	s.openMacroManager()
	s.beginMacroEditor(-1)
	s.changed()
	driver.Settle()
	for _, key := range []string{"macro.name", "macro.source"} {
		if _, found := driver.A11yFind(a11y.RoleTextbox, i18n.T(key)); !found {
			t.Errorf("missing %s textbox", key)
		}
	}
	if _, found := driver.A11yFind(a11y.RoleDialog, i18n.T("macro.manager")); !found {
		t.Error("missing manager dialog")
	}
}

func TestDisabledMacroPermissionsAreTabScoped(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driver := driverFor(s)
	first := s.ws.Active()
	p := s.macroPermission(first)
	p.Enable()
	s.ws.New(kind.DOC)
	s.changed()
	driver.Settle()
	if s.macroPermission(s.ws.Active()).Check() == nil {
		t.Fatal("second tab was enabled")
	}
	id := first.ID
	s.ws.ForceClose(id)
	s.changed()
	driver.Settle()
	if slices.Contains(s.ws.Docs(), first) || s.macros.permissions[first] != nil {
		t.Fatal("closed tab's permission retained")
	}
}

func TestWorkbookMacroRecalculatesFormula(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	driverFor(s)
	x := s.activeXLS()
	s.macroPermission(s.ws.Active()).Enable()
	s.openMacroManager()
	entry := macroEntry{name: "Recalculate", source: `Range("A1").Value = 3; Range("A2").Formula = "=2*A1";`}
	if err := s.runManagedMacro(entry); err != nil {
		t.Fatal(err)
	}
	if got := x.book.ActiveSheet().Cell(1, 0).Value.Num; got != 6 {
		t.Fatalf("formula value = %v", got)
	}
}
