package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/docview"
)

func TestSettingsMaskBlocksWordPointer(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	defer d.Runner().Close()
	v := s.activeDocument()
	v.editor.Paste("A line of text with distinct caret positions.")
	s.changed()
	d.Settle()

	at := geom.Pt(390, 305)
	s.settingsOpen = true
	s.changed()
	d.Settle()
	before := v.editor.Selection
	d.Click(at)
	if got := v.editor.Selection; docview.Compare(got.Focus, before.Focus) != 0 {
		t.Errorf("clicking Settings moved the caret from %+v to %+v", before, got)
	}
	if !s.settingsOpen {
		t.Fatal("click inside Settings dismissed it")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	d.Click(at)
	if docview.Compare(v.editor.Selection.Focus, before.Focus) == 0 {
		t.Fatal("same click did not move the caret with Settings closed")
	}
}

func TestSettingsMaskBlocksPPTContextMenu(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	d := driverFor(s)
	defer d.Runner().Close()

	at := geom.Pt(500, 400)
	s.settingsOpen = true
	s.changed()
	d.Settle()
	rightClick := func() {
		d.Inject(input.Pointer{Kind: input.Press, Pos: at, Button: input.ButtonRight})
		d.Inject(input.Pointer{Kind: input.Release, Pos: at, Button: input.ButtonRight})
		d.Settle()
	}
	rightClick()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("ribbon.toolbar.paste")); ok {
		t.Error("stage opened a context menu behind Settings")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	rightClick()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("ribbon.toolbar.paste")); !ok {
		t.Error("stage context menu did not open with Settings closed")
	}
}

func TestOpeningSettingsFinishesPPTShapeDrag(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	d := driverFor(s)
	defer d.Runner().Close()

	start := geom.Pt(460, 285)
	d.Inject(input.Pointer{Kind: input.Press, Pos: start, Button: input.ButtonLeft})
	d.Settle()
	if v.drag.mode != "move" || len(v.view().Selected) != 1 {
		t.Fatalf("expected a shape drag, mode=%q selection=%v", v.drag.mode, v.view().Selected)
	}
	id := v.view().Selected[0]
	before := v.view().Frame(id)
	d.Move(geom.Pt(start.X+42, start.Y+25))
	moved := v.view().Frame(id)
	if moved == before {
		t.Fatal("drag did not move the shape")
	}

	if err := s.reg.Run("settings"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	d.Inject(input.Pointer{Kind: input.Release, Pos: start, Button: input.ButtonLeft})
	d.Settle()
	if !tab.Dirty {
		t.Fatal("opening Settings dropped the shape movement's save marker")
	}
	if v.drag.mode != "" || v.view().Frame(id) != moved {
		t.Fatal("modal opening should finish the drag at the last position")
	}
}
