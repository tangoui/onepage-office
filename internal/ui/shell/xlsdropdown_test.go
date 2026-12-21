package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/ribbon"
)

func TestXLSDropdownInventory(t *testing.T) {
	dir := os.Getenv("ONEPAGE_XLS_DROPDOWN_DIR")
	tabDir := os.Getenv("ONEPAGE_XLS_RIBBON_DIR")
	for _, output := range []string{dir, tabDir} {
		if output != "" {
			if err := os.MkdirAll(output, 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	var report strings.Builder
	for _, tab := range ribbon.For(kind.XLS) {
		fmt.Fprintf(&report, "## %s\n", i18n.T(tab.Name))
		if tabDir != "" {
			s := newTestShell(t, kind.XLS)
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 2100, Height: 960, Accessibility: true})
			d.Settle()
			click(t, d, a11y.RoleTab, i18n.T(tab.Name))
			if err := d.SavePNG(filepath.Join(tabDir, filepath.Ext(tab.Name)[1:]+".png")); err != nil {
				t.Fatal(err)
			}
			d.Runner().Close()
			if err := s.activeXLS().book.Close(); err != nil {
				t.Fatal(err)
			}
		}
		var items []ribbon.Item
		var collect func([]ribbon.Item)
		collect = func(nodes []ribbon.Item) {
			for _, node := range nodes {
				if node.Dropdown || node.Kind == ribbon.Select {
					items = append(items, node)
				}
				collect(node.Children)
			}
		}
		collect(tab.Items)
		for index, item := range items {
			fmt.Fprintf(&report, "### %s\n", item.Label)
			s := newTestShell(t, kind.XLS)
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 2100, Height: 960, Accessibility: true})
			d.Settle()
			click(t, d, a11y.RoleTab, i18n.T(tab.Name))
			resources := s.activeXLS()
			switch item.Label {
			case i18n.T("slides.parity.arrangeWindows"):
				s.xlsArrangeAvailable = func() bool { return true }
				s.xlsArrangeWindows = func(xlsWindowLayout) {}
				s.changed()
				d.Settle()
			case i18n.T("sheet.parity.refreshAll"):
				ws := resources.book.ActiveSheet()
				if err := resources.mutate(sheet.WriteQuery{Sheet: ws.Name(),
					Binding: sheet.QueryBinding{ID: "sample"},
					Rows:    [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: "Sample"}}}},
				}); err != nil {
					t.Fatal(err)
				}
				s.changed()
				d.Settle()
			}
			if item.Label == i18n.T("sheet.unhide") {
				if err := resources.mutate(sheet.AddSheet{Name: "Hidden"}, sheet.SetSheetVisible{Name: "Hidden"}); err != nil {
					t.Fatal(err)
				}
				s.changed()
				d.Settle()
			}
			if item.Label == i18n.T("sheet.parity.pasteName") {
				if err := resources.mutate(sheet.EditDefinedName{After: &sheet.DefinedName{Name: "Sample", Ref: "Sheet1!$A$1"}}); err != nil {
					t.Fatal(err)
				}
				s.changed()
				d.Settle()
			}
			opener := item.Label
			if item.Kind == ribbon.Tiny && item.Dropdown {
				opener = i18n.T("ribbon.label.options", "label", item.Label)
			}
			n, found := d.A11yFind(a11y.RoleButton, opener)
			switch {
			case !found:
				report.WriteString("  [入口不可见]\n")
			case n.States.Has(a11y.Disabled):
				report.WriteString("  [入口置灰]\n")
			default:
				d.Click(center(n.Bounds))
				d.Settle()
				if rows := xlsVisibleMenuRows(d); len(rows) > 0 {
					xlsWriteMenuRows(d, &report, rows, 1)
				} else {
					report.WriteString("  [无菜单项，可能为专用面板]\n")
				}
				if dir != "" {
					d.Move(center(n.Bounds))
					d.Settle()
					filename := fmt.Sprintf("%s-%02d.png", filepath.Ext(tab.Name)[1:], index+1)
					if err := d.SavePNG(filepath.Join(dir, filename)); err != nil {
						t.Fatal(err)
					}
				}
			}
			d.Runner().Close()
			if err := s.activeXLS().book.Close(); err != nil {
				t.Fatal(err)
			}
		}
		report.WriteByte('\n')
	}
	got := strings.TrimRight(report.String(), "\n") + "\n"
	if dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(got), 0644); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("ONEPAGE_XLS_UPDATE_MENU_FIXTURE") == "1" {
			return
		}
	}
	want, err := os.ReadFile("testdata/xls_dropdowns.txt")
	if err != nil {
		t.Fatal(err)
	}
	actual, expected := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	if len(actual) != len(expected) {
		t.Errorf("XLS menu inventory has %d lines, expected %d", len(actual), len(expected))
	}
	for i := range min(len(actual), len(expected)) {
		if actual[i] != expected[i] {
			t.Fatalf("XLS menu inventory line %d = %q, want %q", i+1, actual[i], expected[i])
		}
	}
}

func xlsVisibleMenuRows(d *ui.Driver) []*a11y.Node {
	tree := d.AccessibilityTree()
	var entries []*a11y.Node
	tree.Walk(func(node *a11y.Node, _ int) bool {
		if tree.Ancestor(node.ID, a11y.RoleMenu) == nil {
			return true
		}
		switch node.Role {
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio, a11y.RoleSeparator:
			entries = append(entries, node)
		}
		return true
	})
	return entries
}

func xlsWriteMenuRows(d *ui.Driver, report *strings.Builder, rows []*a11y.Node, depth int) {
	for _, row := range rows {
		prefix := strings.Repeat("  ", depth)
		if row.Role == a11y.RoleSeparator {
			fmt.Fprintln(report, prefix+"---")
			continue
		}
		suffix := ""
		if row.States.Has(a11y.Disabled) {
			suffix = " [置灰]"
		}
		fmt.Fprintf(report, "%s- %s%s\n", prefix, row.Name, suffix)
		if !row.States.Has(a11y.HasPopup) {
			continue
		}
		owner := d.AccessibilityTree().Ancestor(row.ID, a11y.RoleMenu)
		d.Move(center(row.Bounds))
		d.Settle()
		var children []*a11y.Node
		menus := d.A11yFindAll(a11y.RoleMenu, "")
		for i, menu := range menus {
			if owner == nil || menu.ID != owner.ID || i+1 == len(menus) {
				continue
			}
			for _, current := range xlsVisibleMenuRows(d) {
				parent := d.AccessibilityTree().Ancestor(current.ID, a11y.RoleMenu)
				if parent != nil && parent.ID == menus[i+1].ID {
					children = append(children, current)
				}
			}
			break
		}
		if len(children) > 0 && depth < 6 {
			xlsWriteMenuRows(d, report, children, depth+1)
		}
	}
}

func TestXLSDataDuplicateDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	for i, input := range []string{"Pear", "pear", "Apple"} {
		if err := x.setCellInput(ws.Name(), sheet.Ref{Row: i}, input); err != nil {
			t.Fatal(err)
		}
	}
	if err := view.GoTo(ws, "A1:A4"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "重复项")
	var got []string
	for _, row := range xlsVisibleMenuRows(d) {
		if row.Role != a11y.RoleSeparator {
			got = append(got, row.Name)
		}
	}
	want := []string{"设置高亮重复项", "清除高亮重复项", "统计重复次数", "拒绝录入重复项", "清除拒绝录入限制", "删除重复项"}
	if !slices.Equal(got, want) {
		t.Fatalf("menu = %q, want %q", got, want)
	}
	click(t, d, a11y.RoleMenuItem, want[0])
	if _, _, marked := ws.CondStyle(0, 0); !marked {
		t.Fatal("duplicate did not get a conditional style")
	}
	click(t, d, a11y.RoleButton, "重复项")
	click(t, d, a11y.RoleMenuItem, want[1])
	if _, _, marked := ws.CondStyle(0, 0); marked {
		t.Fatal("duplicate highlight remained")
	}
	click(t, d, a11y.RoleButton, "重复项")
	click(t, d, a11y.RoleMenuItem, want[2])
	if counts := x.advanced.duplicateCounts.counts; len(counts) != 1 || counts[0].Count != 2 {
		t.Fatalf("counts = %+v", counts)
	}
	click(t, d, a11y.RoleButton, i18n.T("shell.commands.close"))
	click(t, d, a11y.RoleButton, "重复项")
	click(t, d, a11y.RoleMenuItem, want[3])
	if err := x.setCellInput(ws.Name(), sheet.Ref{Row: 3}, "PEAR"); err == nil {
		rule, found, readErr := x.book.ValidationAt(ws.Name(), sheet.Ref{Row: 3})
		t.Fatalf("restriction accepted a duplicate, range %v, rule %+v, found %v, err %v, calculation %v", view.Primary(), rule, found, readErr, x.calculating)
	}
	click(t, d, a11y.RoleButton, "重复项")
	click(t, d, a11y.RoleMenuItem, want[4])
	if err := x.setCellInput(ws.Name(), sheet.Ref{Row: 3}, "PEAR"); err != nil {
		t.Fatal(err)
	}
}

func TestXLSAdvancedFilterDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	for address, value := range map[string]string{"A1": "Region", "A2": "North", "A3": "South", "C1": "Region", "C2": "North"} {
		at, err := sheet.ParseRef(address)
		if err != nil {
			t.Fatal(err)
		}
		if err := x.setCellInput(ws.Name(), at, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := view.GoTo(ws, "A1:A3"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "筛选")
	click(t, d, a11y.RoleMenuItem, "高级筛选")
	setXLSDataText(t, d, "条件区域", "C1:C2")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if !ws.RowVisible(1) || ws.RowVisible(2) {
		t.Fatal("criteria did not filter the worksheet")
	}
	click(t, d, a11y.RoleButton, "全部显示")
	if !ws.RowVisible(2) {
		t.Fatal("show all did not restore the filtered row")
	}
}

func TestXLSPageDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "页边距")
	click(t, d, a11y.RoleMenuItem, "自定义页边距…")
	setXLSDataText(t, d, i18n.T("word.view.left"), "0.42")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if ws.PrintSettings().Margins.Left != .42 {
		t.Fatal("custom margins were not applied")
	}
	click(t, d, a11y.RoleButton, "打印区域")
	click(t, d, a11y.RoleMenuItem, "设置打印区域")
	if err := v.GoTo(ws, "C3:D4"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "打印区域")
	click(t, d, a11y.RoleMenuItem, "添加打印区域")
	click(t, d, a11y.RoleButton, "插入分页符")
	click(t, d, a11y.RoleButton, "分页")
	click(t, d, a11y.RoleMenuItem, "重置所有分页符")
	click(t, d, a11y.RoleButton, "打印缩放")
	click(t, d, a11y.RoleMenuItem, "自定义缩放…")
	setXLSDataText(t, d, "缩放比例（%）", "72")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	settings := ws.PrintSettings()
	if len(settings.Areas) != 2 || len(settings.RowBreaks) != 0 || settings.Scale != 72 {
		t.Fatalf("print settings = %+v", settings)
	}
}

func TestXLSPageWatermarkDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "水印")
	click(t, d, a11y.RoleMenuItem, "插入水印…")
	setXLSDataText(t, d, i18n.T("ribbon.toolbar.text"), "Draft")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	ws := x.book.ActiveSheet()
	if ws.Background() == nil {
		t.Fatal("the watermark image was not inserted")
	}
	click(t, d, a11y.RoleButton, "水印")
	click(t, d, a11y.RoleMenuItem, "删除水印")
	if ws.Background() != nil {
		t.Fatal("the watermark image was not removed")
	}
}

func TestXLSFormulaDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	if err := x.setCellInput(ws.Name(), sheet.Ref{}, "=B1+1"); err != nil {
		t.Fatal(err)
	}
	if err := x.setCellInput(ws.Name(), sheet.Ref{Col: 1}, "=A1+1"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "公式")
	click(t, d, a11y.RoleButton, "错误检查")
	click(t, d, a11y.RoleMenuItem, "循环引用")
	if len(x.advanced.calcDiagnostic.cycles) != 2 {
		t.Fatalf("cycles = %v", x.advanced.calcDiagnostic.cycles)
	}
	click(t, d, a11y.RoleButton, i18n.T("shell.commands.close"))
	v.precedentTrace = []sheet.Range{xlsRange(0, 1, 0, 1)}
	v.dependentTrace = []sheet.Range{xlsRange(1, 0, 1, 0)}
	click(t, d, a11y.RoleButton, "清除追踪")
	click(t, d, a11y.RoleMenuItem, "移去引用箭头")
	if len(v.precedentTrace) != 0 || len(v.dependentTrace) != 1 {
		t.Fatal("removing precedent arrows affected dependent arrows")
	}
	click(t, d, a11y.RoleButton, "计算选项")
	click(t, d, a11y.RoleMenuItem, "自动计算（模拟运算表除外）")
	if x.book.CalculationMode() != "autoNoTable" {
		t.Fatal("incorrect calculation mode")
	}
}

func TestXLSPrintScalePresetDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "打印缩放")
	node, ok := d.A11yFind(a11y.RoleMenuItem, "75%")
	if !ok {
		t.Fatal("75% print scale missing")
	}
	d.Click(center(node.Bounds))
	d.Settle()
	settings := x.book.ActiveSheet().PrintSettings()
	if settings.Scale != 75 || settings.Fit {
		t.Fatalf("print scale = %d, fit = %v", settings.Scale, settings.Fit)
	}
	path := filepath.Join(t.TempDir(), "scale.xlsx")
	if err := x.book.WriteCopy(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := sheet.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.ActiveSheet().PrintSettings().Scale != 75 {
		t.Fatal("print scale did not survive reopening")
	}
}

func TestXLSOutlineSettingsDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "设置")
	click(t, d, a11y.RoleMenuItem, "分级设置…")
	click(t, d, a11y.RoleCheckbox, "汇总列在明细右侧")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if x.book.ActiveSheet().OutlineSummary().Right {
		t.Fatal("summary column did not move to the left")
	}
}
