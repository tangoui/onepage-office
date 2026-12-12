package shell

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/store"
)

func TestRibbonLabelsFitInEnglish(t *testing.T) {
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(previous) })
	i18n.SetLocale("en")
	for k, command := range map[kind.Kind]string{
		kind.DOC: "Paste", kind.XLS: "Paste", kind.PPT: "Paste", kind.PDF: "Select",
	} {
		s := newTestShell(t, k)
		d := driverFor(s)
		if _, ok := d.A11yFind(a11y.RoleTab, "Home"); !ok {
			t.Errorf("%s ribbon does not have an English Home tab", k.Label())
		}
		if n, ok := d.A11yFind(a11y.RoleButton, command); !ok || n.Bounds.W > 136 {
			t.Errorf("%s ribbon button %q missing or too wide: %v", k.Label(), command, n)
		}
	}
	if strings.HasPrefix(i18n.T("ribbon.label.options", "label", "Example"), "ribbon.") {
		t.Error("split ribbon buttons lack a translated accessible name")
	}
}

func TestSwitchLocaleRedraws(t *testing.T) {
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(previous) })
	i18n.SetLocale("zh-CN")
	s := newTestShell(t, kind.Home)
	s.openSettings(0)
	d := driverFor(s)
	click(t, d, a11y.RoleCombobox, "语言")
	click(t, d, a11y.RoleOption, "English")
	if _, ok := d.A11yFind(a11y.RoleDialog, "Settings"); !ok {
		t.Fatalf("settings did not redraw in English:\n%s", d.AccessibilityTree().Dump())
	}
	if _, ok := d.A11yFind(a11y.RoleCombobox, "Language"); !ok {
		t.Fatal("language control did not redraw in English")
	}
	reopened, warnings := store.Open(s.st.DataDir())
	if len(warnings) != 0 || reopened.Settings().Locale != "en" {
		t.Fatalf("stored locale = %q, warnings = %v", reopened.Settings().Locale, warnings)
	}
}

func TestMain(m *testing.M) {
	i18n.SetLocale("zh-CN")
	if mode := os.Getenv("ONEPAGE_NATIVE_STRESS_MODE"); mode != "" {
		if err := runNativeStressChild(os.Getenv("ONEPAGE_NATIVE_STRESS_PATH"), mode, os.Getenv("ONEPAGE_NATIVE_STRESS_DATA")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
