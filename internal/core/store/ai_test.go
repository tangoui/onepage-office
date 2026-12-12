package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/policy"
)

func TestAISettingsUpgradeAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"Theme":"dark","Locale":"ja","HistoryLimitMB":50,"OpenLastFile":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	st, warnings := Open(dir)
	before := st.Settings()
	if len(warnings) != 0 || before.Theme != "dark" || before.Locale != "ja" ||
		before.HistoryLimitMB != 50 || !before.OpenLastFile || len(before.AI.Providers) != 0 {
		t.Fatalf("legacy settings = %+v (%v)", before, warnings)
	}
	if err := st.UpdateAI(func(v *AISettings) error {
		v.Providers = []ai.Provider{{ID: "p1", Name: "Personal", Kind: "openai", Endpoint: "https://example.test/v1", Model: "model", ContextTokens: 8192}}
		v.DefaultID, v.TrustedIDs = "p1", []string{"p1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	view := st.Settings()
	view.AI.Providers[0].Name = "modified snapshot"
	view.AI.TrustedIDs[0] = "modified snapshot"
	if err := st.SaveSettings(view); err != nil {
		t.Fatal(err)
	}
	reopened, warnings := Open(dir)
	got := reopened.Settings()
	if len(warnings) != 0 || got.AI.Providers[0].Name != "Personal" ||
		got.AI.DefaultID != "p1" || got.AI.TrustedIDs[0] != "p1" || got.Theme != before.Theme ||
		got.Locale != before.Locale || got.HistoryLimitMB != before.HistoryLimitMB || got.OpenLastFile != before.OpenLastFile {
		t.Fatalf("reopened settings = %+v (%v)", got, warnings)
	}
}

func TestAISettingsPolicyAndFailedSave(t *testing.T) {
	locked, _ := OpenWithPolicy(t.TempDir(), policy.Rules{DisableAI: true})
	err := locked.UpdateAI(func(*AISettings) error {
		t.Fatal("AI update ran under managed policy")
		return nil
	})
	if !errors.Is(err, ErrAIDisabled) {
		t.Fatalf("policy error = %v", err)
	}
	dir := t.TempDir()
	st, _ := Open(dir)
	if err := os.Mkdir(filepath.Join(dir, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateAI(func(v *AISettings) error {
		v.DefaultID = "new"
		return nil
	}); err == nil || st.Settings().AI.DefaultID != "" {
		t.Fatalf("failed save published state: %v", err)
	}
}
