package widget

import (
	"os"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
)

func menuDriver(items []MenuItem) *ui.Driver {
	first := true
	d := ui.NewDriver(func(c *ui.Context) {
		BeginFrame(c, nil)
		if first {
			first = false
			OpenMenu(c, "测试菜单", items, geom.Pt(20, 20))
		}
		DrawPopups(c)
	}, ui.DriverOptions{Width: 400, Height: 270, Accessibility: true})
	d.Settle()
	return d
}

func TestMenuKeyboard(t *testing.T) {
	called := false
	d := menuDriver([]MenuItem{
		{Label: "打开"},
		{Label: "新建", Sub: func() []MenuItem {
			return []MenuItem{{Label: "文字文档", Run: func() { called = true }}}
		}},
	})
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyRight, 0)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "文字文档"); !ok {
		t.Fatal("submenu did not open")
	}
	d.Key(input.KeyEnter, 0)
	if !called {
		t.Fatal("Enter did not run submenu item")
	}
}

func TestMenuDisabledSkipped(t *testing.T) {
	called := ""
	d := menuDriver([]MenuItem{
		{Label: "打开", Run: func() { called = "打开" }},
		{Label: "打印", Disabled: true, Run: func() { called = "打印" }},
		{Separator: true},
		{Label: "设置", Run: func() { called = "设置" }},
	})
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyEnter, 0)
	if called != "设置" {
		t.Errorf("down twice then Enter ran %q, want 设置", called)
	}
}

func TestMenuEscapeClosesAllLevels(t *testing.T) {
	d := menuDriver([]MenuItem{{Label: "新建", Sub: func() []MenuItem {
		return []MenuItem{{Label: "文字文档"}}
	}}})
	d.Key(input.KeyDown, 0)
	d.Key(input.KeyRight, 0)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "文字文档"); !ok {
		t.Fatal("submenu did not open")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "文字文档"); ok {
		t.Error("Escape left submenu open")
	}
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "新建"); ok {
		t.Error("Escape left the root menu open")
	}
}

func TestStagedItemTip(t *testing.T) {
	d := menuDriver([]MenuItem{{Label: "修订", Stage: "M3"}})
	n, ok := d.A11yFind(a11y.RoleMenuItem, "修订")
	if !ok || n.States&a11y.Disabled == 0 {
		t.Fatal("staged menu item is not marked disabled")
	}
	d.Move(geom.Pt(n.Bounds.X+5, n.Bounds.Y+10))
	d.Advance(610 * time.Millisecond)
	d.Settle()
	if _, ok := d.FindText("将在 M3 提供"); !ok {
		t.Fatal("staged tooltip is missing its phase")
	}
}

func TestDialogEscCloses(t *testing.T) {
	open := true
	called := false
	spec := DialogSpec{Title: "设置", OnOK: func() bool { called = true; return true }}
	d := ui.NewDriver(func(c *ui.Context) {
		BeginFrame(c, nil)
		Dialog(c, &spec, &open)
	}, ui.DriverOptions{Accessibility: true})
	d.Settle()
	d.Key(input.KeyEscape, 0)
	if open || called {
		t.Errorf("Escape yielded open=%v and OnOK called=%v", open, called)
	}
}

func TestMain(m *testing.M) {
	i18n.SetLocale("zh-CN")
	os.Exit(m.Run())
}

func TestModalFieldCloseSharesState(t *testing.T) {
	type form struct {
		open bool
	}
	state := ui.NewSignal(form{open: true})
	open := ui.Field(state, func(v *form) *bool { return &v.open })
	d := ui.NewDriver(func(c *ui.Context) {
		BeginFrame(c, nil)
		Modal(c, open, "设置").Body(func() { ui.Text(c, "内容") })
	}, ui.DriverOptions{Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, "设置"); !ok {
		t.Fatal("dialog did not open")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	if state.Peek().open || open.Peek() {
		t.Fatal("Escape did not close the application form")
	}
	if _, ok := d.A11yFind(a11y.RoleDialog, "设置"); ok {
		t.Fatal("dialog remained visible")
	}
}
