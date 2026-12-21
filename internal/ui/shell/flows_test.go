package shell

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/store"
	"onepage-office/internal/ui/theme"
)

func TestFileMenuItems(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	items := s.fileMenuItems()
	want := [][3]string{
		{"新建", "new", ""}, {"打开…", "open", "⌘O"}, {"最近使用", "clock", ""}, {},
		{"保存", "save", "⌘S"}, {"另存为…", "saveas", "⌘⇧S"}, {"导出", "share", ""}, {},
		{"打印预览", "eye", ""}, {"打印…", "print", "⌘P"}, {"页面设置…", "margin", ""}, {},
		{"历史版本", "clock", ""}, {"文档加密…", "lock", ""}, {"文档属性", "info", ""}, {},
		{"设置", "gear", "⌘,"}, {"截图与识字", "crop", ""}, {"关闭", "close", "⌘W"},
	}
	var got [][3]string
	for _, item := range items {
		got = append(got, [3]string{item.Label, item.Icon, item.Shortcut})
	}
	if !slices.Equal(got, want) {
		t.Errorf("file menu = %v, want %v", got, want)
	}
	for _, i := range []int{0, 1, 2, 16, 18} {
		if items[i].Stage != "" || items[i].Disabled || items[i].Run == nil && items[i].Sub == nil {
			t.Errorf("%q is unavailable", items[i].Label)
		}
	}
	for i, label := range []string{"文字文档", "表格", "演示"} {
		if item := items[0].Sub()[i]; item.Label != label || item.Run == nil || item.Stage != "" {
			t.Errorf("new %q is unavailable", label)
		}
	}
}

func TestPaletteRunsCommand(t *testing.T) {
	s := newTestShell(t, kind.Home)
	d := driverFor(s)
	d.Key(input.KeyK, input.ModMeta)
	d.Settle()
	d.Type("设置")
	d.Key(input.KeyEnter, 0)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, "设置"); !ok {
		t.Fatal("command palette did not open settings")
	}
}

func TestPaletteSeparatesOpenFilesFromRecents(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "closed.docx")
	if err := docx.New().Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf"), path})
	s.ws.Close(s.ws.Active().ID)
	var open, recent int
	for _, item := range s.paletteItems() {
		if item.title == "simple.pdf" {
			open++
		}
		if item.title == "closed.docx" {
			recent++
		}
	}
	if open != 1 || recent != 1 {
		t.Fatalf("palette lists open.pdf %d times and closed.docx %d times", open, recent)
	}
}

func TestHomeFilter(t *testing.T) {
	s := newTestShell(t, kind.Home)
	for _, name := range []string{"a.pdf", "b.docx", "c.docx"} {
		if err := s.st.AddRecent(filepath.Join(t.TempDir(), name)); err != nil {
			t.Fatal(err)
		}
	}
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "文字")
	if files := s.homeRecents(); len(files) != 2 || files[0].Kind != kind.DOC || files[1].Kind != kind.DOC {
		t.Fatalf("filtered recent files = %v", files)
	}
}

func TestOpenPathsMixed(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf"), "b.bin", xlsFixture()})
	if len(s.ws.Docs()) != 3 || len(s.st.Recents(kind.Home)) != 2 {
		t.Fatalf("opened %d tabs, %d recents", len(s.ws.Docs()), len(s.st.Recents(kind.Home)))
	}
	d := driverFor(s)
	if _, ok := d.A11yFind(a11y.RoleStatus, "暂不支持此格式：b.bin"); !ok {
		t.Fatal("missing unsupported-format toast")
	}
}

func TestSettingsThemePersist(t *testing.T) {
	s := newTestShell(t, kind.Home)
	dir := t.TempDir()
	s.st, _ = store.Open(dir)
	d := driverFor(s)
	d.Key(input.KeyComma, input.ModMeta)
	d.Settle()
	click(t, d, a11y.RoleButton, "外观")
	for _, step := range []struct {
		label, setting string
		palette        theme.Palette
	}{
		{"深色", "dark", theme.Dark()},
		{"浅色", "light", theme.Light()},
		{"高对比度", "highContrast", theme.HighContrast()},
		{"浅色", "light", theme.Light()},
		{"跟随系统", "system", theme.Light()},
	} {
		click(t, d, a11y.RoleButton, step.label)
		reopened, warnings := store.Open(dir)
		if len(warnings) != 0 || reopened.Settings().Theme != step.setting || s.palette() != step.palette {
			t.Errorf("after %q: stored=%q warnings=%v app color=%v, want %q and %v", step.label, reopened.Settings().Theme, warnings, s.palette().App, step.setting, step.palette.App)
		}
	}
	d.SetTheme(darkTangoTheme())
	d.Settle()
	if s.palette() != theme.Dark() {
		t.Errorf("follow system after a system theme change: app color=%v, want dark", s.palette().App)
	}
}

func TestHomeThemeToggleLeavesHighContrast(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.SetTheme("highContrast")
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "深浅色")
	if got := s.st.Settings().Theme; got != "light" || s.palette() != theme.Light() {
		t.Errorf("theme toggle from high contrast: stored=%q app color=%v, want light", got, s.palette().App)
	}
}

func TestShortcuts(t *testing.T) {
	s := newTestShell(t, kind.Home)
	opened := 0
	s.opener = func(kind.Kind) ([]string, error) {
		opened++
		return []string{pdfFixture("simple"), xlsFixture()}, nil
	}
	d := driverFor(s)
	d.Key(input.KeyO, input.ModMeta)
	if opened != 1 || s.ws.Active().Kind != kind.XLS {
		t.Fatalf("open shortcut result %d, kind %v", opened, s.ws.Active().Kind)
	}
	d.Key(input.KeyW, input.ModMeta)
	if s.ws.Active().Kind != kind.PDF {
		t.Fatal("close shortcut did not close XLS")
	}
	d.Key(input.KeyTab, input.ModCtrl)
	if s.ws.Active().Kind != kind.Home {
		t.Fatal("Ctrl+Tab did not wrap to home")
	}
	d.Key(input.KeyTab, input.ModCtrl)
	for _, tt := range []struct {
		key  input.Key
		want int
	}{{input.KeyEqual, 110}, {input.KeyMinus, 100}, {input.KeyMinus, 90}, {input.Key0, 100}} {
		d.Key(tt.key, input.ModMeta)
		if got := s.ws.Active().Zoom; got != tt.want {
			t.Errorf("zoom after %v = %d, want %d", tt.key, got, tt.want)
		}
	}
	s.opener = func(kind.Kind) ([]string, error) { return nil, dialog.ErrCanceled }
	d.Key(input.KeyO, input.ModMeta)
	d.Key(input.KeyComma, input.ModMeta)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, "设置"); !ok {
		t.Error("settings shortcut did not open dialog")
	}
}

func driverFor(s *Shell) *ui.Driver {
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	return d
}

type clickDriver interface {
	A11yFind(a11y.Role, string) (*a11y.Node, bool)
	Click(geom.Point)
	Settle() *image.RGBA
}

func click(t *testing.T, d clickDriver, role a11y.Role, name string) {
	t.Helper()
	n, ok := d.A11yFind(role, name)
	if !ok {
		t.Fatalf("%s %q not found", role, name)
	}
	d.Click(center(n.Bounds))
	d.Settle()
}
