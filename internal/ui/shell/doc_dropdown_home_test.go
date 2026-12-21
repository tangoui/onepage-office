package shell

import (
	"context"
	"image"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestWordHomeDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	e := s.activeDocument().editor
	e.Paste("Chapter")
	e.ApplyStyle("Heading1")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.select"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.selectAll"))
	if e.SelectedText() != "Chapter" {
		t.Fatal("select all did not select the text")
	}
	click(t, d, a11y.RoleButton, i18n.T("word.commands.moreStyles"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.clearStyle"))
	if e.CurrentParagraph().StyleID != "" {
		t.Fatal("paragraph style was not cleared")
	}
}

func TestWordHomeParagraphAndSettingsMenus(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activeDocument()
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.paragraphLayout"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.increaseIndent"))
	if got := v.editor.CurrentParagraph().IndentLeftTwips; got != 360 {
		t.Fatalf("paragraph indent = %d", got)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.paragraphLayout"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.commands.tabs"))
	if !v.format.paraOpen {
		t.Fatal("tabs did not open paragraph settings")
	}
	v.format.paraOpen = false
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("shell.commands.settings"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.font"))
	if !v.format.fontOpen {
		t.Fatal("font settings did not open")
	}
}

func TestWordHomeScreenOCRMenu(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	s.capture.source = func(context.Context, string) (image.Image, error) {
		return image.NewRGBA(image.Rect(0, 0, 20, 20)), nil
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.textIdentification"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.screenOCR"))
	if s.capture.snapshot == nil || !s.capture.open {
		t.Fatal("screen OCR did not start a desktop snapshot")
	}
	if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("capture.ocr")); !ok {
		t.Fatal("screenshot did not expose OCR")
	}
}
