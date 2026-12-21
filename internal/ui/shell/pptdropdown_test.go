package shell

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/slideview"
)

// TestPPTDropdownInventory opens each ribbon control with the headless Driver.
// Set ONEPAGE_PPT_DROPDOWN_CAPTURE_DIR to export the inventory and screenshots.
func TestPPTDropdownInventory(t *testing.T) {
	previous := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(previous) })
	dir := os.Getenv("ONEPAGE_PPT_DROPDOWN_CAPTURE_DIR")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	v.view().SelectAll()
	v.current().Transition = &pptx.Transition{Kind: "wipe", DurMs: 500}
	v.current().Timing = &pptx.Timing{Effects: []pptx.Effect{{Shape: v.view().Selected[0], Kind: "entr", Preset: "1"}}}
	s.pptClipboard = pptClipboardState{slide: v.current(), shapes: v.view().Copy()}
	if err := v.current().AddComment("Editor", "Check this slide", 100, 100, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	scale := float32(.5)
	if dir != "" {
		scale = .75
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 2250, Height: 920, Scale: scale, Accessibility: true})
	d.Settle()

	var inventory strings.Builder
	record := func(rt ribbon.Tab) {
		t.Helper()
		tabName := strings.TrimPrefix(rt.Name, "ribbon.tab.")
		click(t, d, a11y.RoleTab, i18n.T(rt.Name))
		fmt.Fprintf(&inventory, "## %s (%s)\n", tabName, i18n.T(rt.Name))
		savePPTDropdownScreenshot(t, d, dir, tabName+".png")
		for i, name := range pptDropdownControlNames(rt.Items) {
			fmt.Fprintf(&inventory, "### %s ▾\n", name)
			before := d.AccessibilityTree()
			click(t, d, a11y.RoleButton, name)
			file := fmt.Sprintf("%s-%02d", tabName, i+1)
			savePPTDropdownScreenshot(t, d, dir, file+".png")
			if menus := d.A11yFindAll(a11y.RoleMenu, ""); len(menus) != 0 {
				child := 0
				readPPTDropdown(d, &inventory, menus[0], 1, func() {
					child++
					savePPTDropdownScreenshot(t, d, dir, fmt.Sprintf("%s-sub-%02d.png", file, child))
				})
			} else if v.dialog.gallery != "" {
				for _, node := range d.A11yFindAll(a11y.RoleButton, "") {
					if before.Node(node.ID) == nil {
						fmt.Fprintf(&inventory, "  - %s\n", node.Name)
					}
				}
			} else {
				t.Errorf("%s / %s did not open a dropdown", tabName, name)
				fmt.Fprintln(&inventory, "  (未打开下拉)")
			}
			d.Key(input.KeyEscape, 0)
			d.Settle()
			// A gallery closes when a point outside its anchor is pressed.
			if v.dialog.gallery != "" {
				click(t, d, a11y.RoleTab, i18n.T(rt.Name))
			}
		}
		fmt.Fprintln(&inventory)
	}
	for _, rt := range ribbon.For(kind.PPT) {
		record(rt)
	}
	recordContext := func(name string) {
		t.Helper()
		s.changed()
		d.Settle()
		for _, rt := range s.pptTabs(tab) {
			if rt.Name == "ribbon.tab."+name {
				record(rt)
				return
			}
		}
		t.Fatalf("fixture did not enable %s", name)
	}
	v.insertText("Text", false)
	recordContext("drawingTools")
	if !v.startText(v.view().Selected[0], slideview.Point{}, false) {
		t.Fatal("open text edit")
	}
	recordContext("textTools")
	v.edit = nil
	v.insertTable(2, 2)
	recordContext("tableTools")
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if !v.insertImage(pic.Bytes()) {
		t.Fatal("insert fixture picture")
	}
	recordContext("pictureTools")

	if dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(strings.TrimRight(inventory.String(), "\n")+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile("testdata/ppt-dropdowns.txt")
	if err != nil {
		t.Fatal(err)
	}
	actual := strings.Split(strings.TrimRight(inventory.String(), "\n")+"\n", "\n")
	for i, want := range strings.Split(string(golden), "\n") {
		if i >= len(actual) || actual[i] != want {
			got := "<end of inventory>"
			if i < len(actual) {
				got = actual[i]
			}
			t.Fatalf("PPT dropdown inventory line %d = %q, want %q", i+1, got, want)
		}
	}
	if len(actual) != len(strings.Split(string(golden), "\n")) {
		t.Fatal("PPT dropdown inventory has unexpected trailing rows")
	}
}

func pptDropdownControlNames(items []ribbon.Item) []string {
	var names []string
	for _, item := range items {
		switch {
		case item.Kind == ribbon.Gallery:
			key := map[string]string{"p:theme": "themeGallery", "p:trans": "transitionGallery", "p:anim": "effectGallery"}[item.Action]
			if key != "" {
				names = append(names, i18n.T("slides.parity."+key))
			}
		case item.Kind == ribbon.Tiny && item.Dropdown:
			names = append(names, i18n.T("ribbon.label.options", "label", item.Label))
		case item.Dropdown || item.Kind == ribbon.Select:
			names = append(names, item.Label)
		}
		names = append(names, pptDropdownControlNames(item.Children)...)
	}
	return names
}

func readPPTDropdown(d *ui.Driver, out *strings.Builder, menu *a11y.Node, depth int, capture func()) {
	tree := d.AccessibilityTree()
	for _, id := range menu.Children {
		node := tree.Node(id)
		if node == nil {
			continue
		}
		indent := strings.Repeat("  ", depth)
		switch node.Role {
		case a11y.RoleSeparator:
			fmt.Fprintln(out, indent+"---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio, a11y.RoleGroup:
			fmt.Fprintf(out, "%s- %s\n", indent, node.Name)
			if node.Role == a11y.RoleGroup {
				readPPTDropdown(d, out, node, depth+1, capture)
			} else if node.States.Has(a11y.HasPopup) {
				d.Move(center(node.Bounds))
				d.Settle()
				for _, candidate := range d.A11yFindAll(a11y.RoleMenu, "") {
					if candidate.ID != menu.ID && candidate.Bounds.Y >= node.Bounds.Y-8 &&
						(candidate.Bounds.X >= node.Bounds.X+node.Bounds.W-8 || candidate.Bounds.X+candidate.Bounds.W <= node.Bounds.X+8) {
						capture()
						readPPTDropdown(d, out, candidate, depth+1, capture)
						break
					}
				}
			}
		}
	}
}

func savePPTDropdownScreenshot(t *testing.T, d *ui.Driver, dir, name string) {
	t.Helper()
	if dir != "" {
		if err := d.SavePNG(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}
