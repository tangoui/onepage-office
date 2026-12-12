package store

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"onepage-office/internal/core/kind"
)

func TestScreenRecordingSettings(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	initial := s.Settings()
	if initial.ScreenRecordingLimit() != time.Hour || initial.ScreenStopShortcut() != "Ctrl+Shift+F10" {
		t.Fatalf("unexpected defaults: %+v", initial)
	}
	initial.ScreenRecordingMinutes, initial.ScreenRecordingShortcut = 15, "Ctrl+Shift+F9"
	if err := s.SaveSettings(initial); err != nil {
		t.Fatal(err)
	}
	loaded, warnings := Open(dir)
	if got := loaded.Settings(); len(warnings) != 0 || got.ScreenRecordingLimit() != 15*time.Minute || got.ScreenStopShortcut() != "Ctrl+Shift+F9" {
		t.Fatalf("settings %+v, warnings %v", got, warnings)
	}
}

func TestRecentsDedupAndOrder(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	for i := range 53 {
		s.AddRecent(filepath.Join(dir, fmt.Sprintf("%d.pdf", i)))
	}
	old := filepath.Join(dir, "12.pdf")
	s.SetStarred(old, true)
	s.AddRecent(old)
	s, warnings := Open(dir)
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	recent := s.Recents(kind.Home)
	if len(recent) != 50 || recent[0].Path != old || !recent[0].Starred {
		t.Fatalf("want 50 files with %s first and starred, got %v", old, recent)
	}
	for _, other := range recent[1:] {
		if other.Path == old {
			t.Error("duplicate recent file")
		}
	}
}

func TestRecentsMarksMissing(t *testing.T) {
	dir := t.TempDir()
	found := filepath.Join(dir, "present.docx")
	if err := os.WriteFile(found, []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	s, _ := Open(dir)
	s.AddRecent(found)
	s.AddRecent(filepath.Join(dir, "missing.docx"))
	docs := s.Recents(kind.DOC)
	if len(docs) != 2 || !docs[0].Missing || docs[1].Missing {
		t.Fatalf("wrong missing flags: %v", docs)
	}
}

func TestLoadCorruptSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	s, warnings := Open(dir)
	if len(warnings) != 1 || !reflect.DeepEqual(s.Settings(), Settings{Theme: "system", Chrome: "auto"}) {
		t.Fatalf("Settings = %+v, warnings = %v", s.Settings(), warnings)
	}
	if b, err := os.ReadFile(path + ".bak"); err != nil || string(b) != "{" {
		t.Fatalf("backup = %q, error = %v", b, err)
	}
	if _, warnings = Open(dir); len(warnings) != 0 {
		t.Fatalf("corruption reported twice: %v", warnings)
	}
}

func TestAtomicSave(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	for _, theme := range []string{"light", "dark"} {
		if err := s.SaveSettings(Settings{Theme: theme, Chrome: "mac"}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected output files: %v", entries)
	}
	loaded, warnings := Open(dir)
	if len(warnings) > 0 || loaded.Settings().Theme != "dark" {
		t.Fatalf("saved settings = %+v, warnings = %v", loaded.Settings(), warnings)
	}
}
