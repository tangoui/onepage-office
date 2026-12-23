package shell

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/ribbon"
)

func TestWordDropdownAudit(t *testing.T) {
	dir := os.Getenv("ONEPAGE_DOC_DROPDOWN_AUDIT")
	menuDir := filepath.Join(dir, "menus")
	tabDir := filepath.Join(dir, "ribbon")
	if dir != "" {
		for _, folder := range []string{menuDir, tabDir} {
			if err := os.MkdirAll(folder, 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := newTestShell(t, kind.DOC)
	s.opener = func(kind.Kind) ([]string, error) { return nil, nil }
	s.pptWindows.arrangePPT = func(*workspace.Doc, string) {}
	s.capture.source = func(context.Context, string) (image.Image, error) {
		return image.NewRGBA(image.Rect(0, 0, 20, 20)), nil
	}
	s.capture.excludeSource = s.capture.source
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 1100, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activeDocument()
	v.review.sources.original = v
	v.editor.InsertTable(3, 3, false)
	if !s.insertWordIcon(v, "star") {
		t.Fatal("could not initialize picture tools")
	}
	s.changed()
	d.Settle()
	var output strings.Builder
	output.WriteString("# 一页办公文字功能区菜单\n")
	for _, tab := range s.wordTabs(s.ws.Active()) {
		tabID := strings.TrimPrefix(tab.Name, "ribbon.tab.")
		fmt.Fprintf(&output, "\n## %s [%s]\n", i18n.T(tab.Name), tabID)
		for i, name := range wordAuditDropdowns(tab.Items) {
			v.insert.tablePicker = false
			d.Key(input.KeyEscape, 0)
			d.Settle()
			clickWordAuditTab(t, d, tab)
			fmt.Fprintf(&output, "### %s\n", name)
			trigger, ok := d.A11yFind(a11y.RoleButton, name)
			if !ok {
				if more, found := d.A11yFind(a11y.RoleButton, i18n.T("ribbonview.moreCommands")); found {
					d.Click(center(more.Bounds))
					d.Settle()
					trigger, ok = d.A11yFind(a11y.RoleButton, name)
				}
			}
			if !ok {
				t.Errorf("%s dropdown %q was not exposed", tabID, name)
				continue
			}
			d.Click(center(trigger.Bounds))
			d.Settle()
			if menus := d.A11yFindAll(a11y.RoleMenu, ""); len(menus) > 0 {
				if dir != "" {
					saveWordAuditPNG(t, d, filepath.Join(menuDir, fmt.Sprintf("%s-%02d.png", tabID, i+1)))
				}
				wordAuditMenu(t, d, menus[0].ID, &output, 1)
			} else if v.insert.tablePicker {
				output.WriteString("  [插入表格网格]\n")
			} else {
				t.Errorf("%s dropdown %q did not open a readable menu", tabID, name)
			}
			d.Key(input.KeyEscape, 0)
			d.Key(input.KeyEscape, 0)
			d.Settle()
		}
		if dir != "" {
			clickWordAuditTab(t, d, tab)
			saveWordAuditPNG(t, d, filepath.Join(tabDir, tabID+".png"))
		}
	}
	if dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(output.String()), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile("testdata/word_dropdowns.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Ignore the date and time examples generated from the current clock.
	dates := regexp.MustCompile(`(?m)^    - (?:\d{4}/\d{2}/\d{2}(?: \d{2}:\d{2})?|\d{2}:\d{2})$`)
	actual := strings.Split(dates.ReplaceAllString(output.String(), "    - [日期或时间示例]"), "\n")
	expected := strings.Split(string(want), "\n")
	for i := range min(len(actual), len(expected)) {
		if actual[i] != expected[i] {
			t.Fatalf("menu inventory line %d = %q, want %q", i+1, actual[i], expected[i])
		}
	}
	if len(actual) != len(expected) {
		t.Fatalf("menu inventory has %d lines, want %d", len(actual), len(expected))
	}
}

func clickWordAuditTab(t *testing.T, d *ui.Driver, tab ribbon.Tab) {
	t.Helper()
	// Avoid the ribbon's double-click shortcut for collapsing the active tab.
	d.Advance(time.Second)
	click(t, d, a11y.RoleTab, i18n.T(tab.Name))
}

func saveWordAuditPNG(t *testing.T, d *ui.Driver, path string) {
	t.Helper()
	if err := d.SavePNG(path); err != nil {
		t.Fatal(err)
	}
}

func wordAuditDropdowns(items []ribbon.Item) []string {
	var labels []string
	for _, item := range items {
		switch {
		case item.Kind == ribbon.Gallery:
			labels = append(labels, i18n.T("word.commands.moreStyles"))
		case item.Kind == ribbon.Tiny && (item.Dropdown || item.Action == "exec:underline"):
			labels = append(labels, i18n.T("ribbon.label.options", "label", item.Label))
		case item.Dropdown || item.Kind == ribbon.Select:
			labels = append(labels, item.Label)
		}
		labels = append(labels, wordAuditDropdowns(item.Children)...)
	}
	return labels
}

func wordAuditMenu(t *testing.T, d *ui.Driver, id a11y.NodeID, output *strings.Builder, depth int) {
	t.Helper()
	menu := d.AccessibilityTree().Node(id)
	if menu == nil {
		return
	}
	for _, childID := range menu.Children {
		child := d.AccessibilityTree().Node(childID)
		if child == nil {
			continue
		}
		indent := strings.Repeat("  ", depth)
		switch child.Role {
		case a11y.RoleSeparator:
			fmt.Fprintln(output, indent+"---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			fmt.Fprintf(output, "%s- %s", indent, child.Name)
			if child.States.Has(a11y.Disabled) {
				output.WriteString(" [禁用]")
			}
			fmt.Fprintln(output)
			if child.States.Has(a11y.HasPopup) && !child.States.Has(a11y.Disabled) {
				d.Move(center(child.Bounds))
				d.Settle()
				if opened := d.AccessibilityTree().Node(childID); opened != nil && opened.Controls != 0 && opened.Controls != id {
					wordAuditMenu(t, d, opened.Controls, output, depth+1)
				}
			}
		default:
			if len(child.Children) > 0 {
				wordAuditMenu(t, d, childID, output, depth)
			}
		}
	}
}
