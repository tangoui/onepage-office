package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/ribbon"
)

func TestCapturePDFDropdowns(t *testing.T) {
	dir := os.Getenv("ONEPAGE_PDF_DROPDOWN_CAPTURE")
	if dir == "" {
		t.Skip("explicit offline dropdown capture")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	dump := inspectPDFDropdowns(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(dump), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestPDFDropdownInventory(t *testing.T) {
	want, err := os.ReadFile("testdata/pdf-dropdowns-zh-CN.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := inspectPDFDropdowns(t, "")
	if got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range min(len(gotLines), len(wantLines)) {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("menu inventory line %d = %q, want %q", i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("menu inventory has %d lines, want %d", len(gotLines), len(wantLines))
	}
}

func inspectPDFDropdowns(t *testing.T, dir string) string {
	t.Helper()
	s := openPDFParityFixture(t)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1960, Height: 940, Accessibility: true})
	d.Settle()
	inventory := os.Getenv("ONEPAGE_RIBBON_AUDIT")
	var samples []perfmeasure.Row
	var dump strings.Builder
	menus := 0
	for i, tab := range s.wordTabs(s.ws.Active()) {
		tabName := i18n.T(tab.Name)
		click(t, d, a11y.RoleTab, tabName)
		base := fmt.Sprintf("%02d-%s", i+1, tabName)
		if dir != "" {
			savePDFDropdownPNG(t, d, filepath.Join(dir, base))
		}
		fmt.Fprintf(&dump, "## %s\n", tabName)
		for _, item := range pdfDropdownButtons(tab.Items) {
			menus++
			name := item.Label
			hit := name
			if item.Kind == ribbon.Tiny || item.ID == "pdf-split" {
				hit = i18n.T("ribbon.label.options", "label", name)
			}
			started := time.Now()
			click(t, d, a11y.RoleButton, hit)
			elapsed := time.Since(started)
			roots := d.A11yFindAll(a11y.RoleMenu, "")
			if len(roots) != 1 {
				t.Fatalf("%s › %s opened %d menu panels, want 1", tabName, name, len(roots))
			}
			if inventory != "" {
				samples = append(samples, perfmeasure.Row{Case: tabName, Metric: name, Time: perfmeasure.Summarize([]time.Duration{elapsed})})
			}
			fmt.Fprintf(&dump, "### %s▾\n", name)
			path := ""
			if dir != "" {
				path = filepath.Join(dir, fmt.Sprintf("%s-%02d", base, menus))
			}
			capturePDFMenu(t, d, roots[0].ID, "", path, &dump)
			d.Key(input.KeyEscape, 0)
			d.Settle()
		}
		fmt.Fprintln(&dump)
	}
	if menus == 0 {
		t.Fatal("PDF ribbon has no dropdowns")
	}
	if inventory != "" {
		if err := perfmeasure.Write(inventory, "pdf-dropdowns", samples); err != nil {
			t.Fatal(err)
		}
	}
	return strings.TrimRight(dump.String(), "\n") + "\n"
}

func pdfDropdownButtons(items []ribbon.Item) []ribbon.Item {
	var out []ribbon.Item
	for _, item := range items {
		if item.Dropdown || item.Kind == ribbon.Select {
			out = append(out, item)
		}
		out = append(out, pdfDropdownButtons(item.Children)...)
	}
	return out
}

func openPDFSubmenu(t *testing.T, d *ui.Driver, label string) a11y.NodeID {
	t.Helper()
	row, ok := d.A11yFind(a11y.RoleMenuItem, label)
	if !ok {
		t.Fatalf("submenu trigger %q missing", label)
	}
	if err := d.PerformAction(row.ID, a11y.Expand, ""); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	child := d.AccessibilityTree().Node(row.ID).Controls
	if child == 0 {
		t.Fatalf("submenu %q did not open", label)
	}
	return child
}

func capturePDFMenu(t *testing.T, d *ui.Driver, panel a11y.NodeID, indent, path string, dump *strings.Builder) {
	t.Helper()
	if path != "" {
		savePDFDropdownPNG(t, d, path)
	}
	tree := d.AccessibilityTree()
	for i, row := range pdfMenuRows(tree, panel) {
		switch row.Role {
		case a11y.RoleGroup:
			fmt.Fprintln(dump, indent+"  ["+row.Name+"]")
		case a11y.RoleSeparator:
			fmt.Fprintln(dump, indent+"  ---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			marker := ""
			if row.States.Has(a11y.Disabled) {
				marker = " [禁用]"
			}
			fmt.Fprintf(dump, "%s  - %s%s\n", indent, row.Name, marker)
			if row.States.Has(a11y.HasPopup) {
				if err := d.PerformAction(row.ID, a11y.Expand, ""); err != nil {
					t.Fatal(err)
				}
				d.Settle()
				child := d.AccessibilityTree().Node(row.ID).Controls
				if child == 0 {
					t.Fatalf("submenu %q did not open", row.Name)
				}
				childPath := ""
				if path != "" {
					childPath = fmt.Sprintf("%s-%d", path, i+1)
				}
				capturePDFMenu(t, d, child, indent+"  ", childPath, dump)
				d.Key(input.KeyLeft, 0)
				d.Settle()
			}
		}
	}
}

func savePDFDropdownPNG(t *testing.T, d *ui.Driver, path string) {
	t.Helper()
	if err := d.SavePNG(path + ".png"); err != nil {
		t.Fatal(err)
	}
}

func pdfMenuRows(tree *a11y.Tree, panel a11y.NodeID) []*a11y.Node {
	var rows []*a11y.Node
	for _, id := range tree.Node(panel).Children {
		row := tree.Node(id)
		rows = append(rows, row)
		if row.Role == a11y.RoleGroup {
			rows = append(rows, pdfMenuRows(tree, id)...)
		}
	}
	return rows
}

func TestPDFHomeReadingDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "背景色")
	assertPDFMenuOrder(t, d, "默认", "日间模式", "夜间模式", "护眼绿", "羊皮纸")
	click(t, d, a11y.RoleMenuItem, "夜间模式")
	if !s.activePDF().reader.night || s.activePDF().Session.Dirty() {
		t.Fatal("night mode must change only the page view")
	}
	click(t, d, a11y.RoleButton, "自动滚动")
	assertPDFMenuOrder(t, d, "-2×", "-1×", "+1×", "+2×", "---", "停止滚动")
}

func assertPDFMenuOrder(t *testing.T, d *ui.Driver, want ...string) {
	t.Helper()
	panel, ok := d.A11yFind(a11y.RoleMenu, "")
	if !ok {
		t.Fatal("menu did not open")
	}
	var got []string
	for _, row := range pdfMenuRows(d.AccessibilityTree(), panel.ID) {
		switch row.Role {
		case a11y.RoleSeparator:
			got = append(got, "---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			got = append(got, row.Name)
		}
	}
	start := 0
	for _, item := range got {
		if start < len(want) && item == want[start] {
			start++
		}
	}
	if start != len(want) {
		t.Fatalf("menu rows = %q, missing ordered rows %q", got, want[start:])
	}
}

func TestPDFCommentsDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "批注")
	click(t, d, a11y.RoleButton, "添加批注")
	assertPDFMenuOrder(t, d, "高亮", "区域高亮", "画笔", "打字机", "文本框", "形状", "便签", "下划线", "删除线")
	submenu := openPDFSubmenu(t, d, "区域高亮")
	var labels []string
	for _, row := range pdfMenuRows(d.AccessibilityTree(), submenu) {
		labels = append(labels, row.Name)
	}
	for _, name := range []string{"其他颜色", "吸管"} {
		if !slices.Contains(labels, name) {
			t.Errorf("area highlight submenu lacks %q", name)
		}
	}
	click(t, d, a11y.RoleMenuItem, "使用此批注工具")
	if pdfTool(s.activePDF()) != "areaHighlight" {
		t.Fatal("area highlight tool did not activate")
	}
	click(t, d, a11y.RoleButton, "批注管理")
	assertPDFMenuOrder(t, d, "显示批注", "筛选批注", "导出批注", "导入批注")
	click(t, d, a11y.RoleMenuItem, "显示批注")
	if !s.activePDF().HideAnnots {
		t.Fatal("annotations are still visible")
	}
	click(t, d, a11y.RoleButton, "自动滚动")
	assertPDFMenuOrder(t, d, "-2×", "-1×", "+1×", "+2×")
}

func TestPDFEditContentDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "添加图片"))
	assertPDFMenuOrder(t, d, "插入本地图片")
	click(t, d, a11y.RoleMenuItem, "插入本地图片")
	if pdfTool(s.activePDF()) != "img" {
		t.Fatal("image tool did not activate")
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "插入表格"))
	assertPDFMenuOrder(t, d, "插入表格")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "文档处理")
	assertPDFMenuOrder(t, d, "合并 PDF", "拆分 PDF")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "页码"))
	assertPDFMenuOrder(t, d, "添加页码", "更新页码", "删除页码")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "页眉页脚")
	assertPDFMenuOrder(t, d, "添加页眉页脚", "更新页眉页脚", "删除页眉页脚")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "背景")
	assertPDFMenuOrder(t, d, "添加背景", "更新背景", "删除背景")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "水印")
	assertPDFMenuOrder(t, d, "更新水印", "删除水印", "内部资料", "机密", "草稿")
}

func TestPDFLinkDropdownRemovesOnlyLinks(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	for _, typ := range []string{"link", "note"} {
		s.addPDFAnnot(v, pdfAnnotation{0, engine.Annot{
			Type: typ, URI: "https://example.com",
			Rect: engine.Rect{Min: engine.Point{X: 40, Y: 35}, Max: engine.Point{X: 100, Y: 65}},
		}})
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "添加链接"))
	assertPDFMenuOrder(t, d, "添加或编辑链接", "删除全部链接")
	click(t, d, a11y.RoleMenuItem, "删除全部链接")
	click(t, d, a11y.RoleButton, "删除")
	annotations, err := v.Session.Doc().Annotations(t.Context(), 0)
	if err != nil || len(annotations) != 1 || annotations[0].Type != "note" {
		t.Fatalf("remaining annotations = %v (%v)", annotations, err)
	}
}
