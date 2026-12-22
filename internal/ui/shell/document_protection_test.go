package shell

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
)

func TestOfficeProtectionThroughOpenAndSave(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "password.docx")
	d := docx.New()
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path})
	tab := s.ws.Active()
	if err := s.applyDocumentProtection(&documentProtection{doc: tab, openPassword: ui.NewSignal("test password")}); err != nil {
		t.Fatal(err)
	}
	s.finishClose(tab)
	s.OpenPaths([]string{path})
	if !s.lockedOffice.open || len(s.lockedOffice.paths) != 1 || s.ws.Active().Kind != kind.Home {
		t.Fatal("open did not require the password")
	}
	if err := s.openProtectedOffice(path, "incorrect"); !errors.Is(err, agile.ErrPassword) {
		t.Fatalf("bad password: %v", err)
	}
	if err := s.openProtectedOffice(path, "test password"); err != nil {
		t.Fatal(err)
	}
	word := s.activeDocument()
	want := opc.Properties{Title: "测试"}
	if err := word.editor.Document.SetProperties(want); err != nil {
		t.Fatal(err)
	}
	s.saveActiveDocument(false)
	if _, err := docx.Open(t.Context(), path); !errors.Is(err, agile.ErrPassword) {
		t.Fatalf("ordinary save dropped the password: %v", err)
	}
	reopened, err := docx.OpenWithPassword(t.Context(), path, "test password")
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Properties()
	if err != nil || got != want {
		t.Fatalf("saved properties = %+v, %v", got, err)
	}
}
