package shell

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSRibbonPrintLayout(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	if err := x.setCellInput(ws.Name(), sheet.Ref{}, "Print area"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "页边距")
	click(t, d, a11y.RoleMenuItem, "窄")
	click(t, d, a11y.RoleButton, "纸张方向")
	click(t, d, a11y.RoleMenuItem, "横向")
	click(t, d, a11y.RoleButton, "纸张大小")
	click(t, d, a11y.RoleMenuItem, i18n.T("sheet.ribbon.letter"))
	click(t, d, a11y.RoleButton, "打印区域")
	click(t, d, a11y.RoleMenuItem, "设置打印区域")
	click(t, d, a11y.RoleButton, "打印网格线")
	click(t, d, a11y.RoleButton, "打印行列标题")
	if err := v.GoTo(ws, "B3"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "分页")
	click(t, d, a11y.RoleMenuItem, "插入分页符")
	click(t, d, a11y.RoleButton, "打印预览")
	if pages := x.printView.pages; len(pages) != 1 || pages[0].width != 1056 || pages[0].height != 816 || len(pages[0].rows) != 1 {
		t.Fatalf("preview did not use the selected print area and orientation: %+v", pages)
	}
	path := filepath.Join(t.TempDir(), "layout.xlsx")
	if err := x.book.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := sheet.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	p := reopened.ActiveSheet().PrintSettings()
	if !p.Landscape || !p.Grid || !p.Headings || p.PaperSize != 1 || p.Margins.Left != .25 || len(p.Areas) != 1 ||
		len(p.RowBreaks) != 1 || p.RowBreaks[0] != 2 || len(p.ColumnBreaks) != 1 || p.ColumnBreaks[0] != 1 {
		t.Fatalf("saved print settings = %+v", p)
	}
	if !x.book.Undo() || len(x.book.ActiveSheet().PrintSettings().RowBreaks) != 0 {
		t.Fatal("undo did not remove manual break")
	}
	x.printView.open = false
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, "打印缩放")
	click(t, d, a11y.RoleMenuItem, i18n.T(xlsFitPage))
	click(t, d, a11y.RoleButton, "打印区域")
	click(t, d, a11y.RoleMenuItem, "取消打印区域")
	p = x.book.ActiveSheet().PrintSettings()
	if !p.Fit || p.FitWidth != 1 || p.FitHeight != 1 || len(p.Areas) != 0 {
		t.Fatalf("print scaling or area reset failed: %+v", p)
	}
}

func TestXLSRibbonClearAndCellStyles(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, _ := x.current()
	if err := x.setCellInput(ws.Name(), sheet.Ref{}, "Value"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "单元格样式")
	click(t, d, a11y.RoleMenuItem, "良好")
	if x.activeStyle().Fill != "E2F0D9" {
		t.Fatal("preset did not apply")
	}
	click(t, d, a11y.RoleButton, "清除")
	click(t, d, a11y.RoleMenuItem, "清除内容")
	if ws.Cell(0, 0).Value.Kind != sheet.Empty || x.activeStyle().Fill != "E2F0D9" {
		t.Fatal("clear contents did not preserve cell style")
	}
}

func TestXLSRibbonLocalTools(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "工具")
	click(t, d, a11y.RoleButton, "宏管理器")
	if !s.macros.open {
		t.Fatal("macro manager did not open")
	}
}

func TestXLSRibbonViewAndFunctionMenus(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "视图")
	click(t, d, a11y.RoleButton, "显示比例")
	click(t, d, a11y.RoleMenuItem, "150%")
	if x.doc.Zoom != 150 {
		t.Fatalf("zoom = %d", x.doc.Zoom)
	}
	click(t, d, a11y.RoleButton, "100%")
	if x.doc.Zoom != 100 {
		t.Fatalf("reset zoom = %d", x.doc.Zoom)
	}
	click(t, d, a11y.RoleTab, "公式")
	click(t, d, a11y.RoleButton, "数学")
	if _, ok := d.A11yFind(a11y.RoleMenuItem, "ROUND"); !ok {
		t.Fatal("Math menu is missing ROUND")
	}
}

func TestXLSRibbonTextToColumns(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: `a,"b,c",004`}}}})
	ws, _ := x.current()
	if err := x.splitTextColumns(xlsRange(0, 0, 0, 0), ',', false); err != nil {
		t.Fatal(err)
	}
	for col, want := range []string{"a", "b,c", "004"} {
		if got := ws.Cell(0, col).Value.Str; got != want {
			t.Errorf("column %d = %q, want %q", col, got, want)
		}
	}
	if !x.book.Undo() {
		t.Fatal("could not undo")
	}
	if got := ws.Cell(0, 0).Value.Str; got != `a,"b,c",004` {
		t.Fatalf("undo = %q", got)
	}
}

func TestXLSRibbonTextToColumnsRefusesOverlap(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{
		{Value: sheet.Value{Kind: sheet.String, Str: "a;b"}},
		{Value: sheet.Value{Kind: sheet.String, Str: "existing"}},
	}})
	ws, _ := x.current()
	rng := xlsRange(0, 0, 0, 0)
	if err := x.splitTextColumns(rng, ';', false); err == nil || ws.Cell(0, 0).Value.Str != "a;b" || ws.Cell(0, 1).Value.Str != "existing" {
		t.Fatal("overlap changed cells without authorization")
	}
	if err := x.splitTextColumns(rng, ';', true); err != nil || ws.Cell(0, 1).Value.Str != "b" {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
}

func TestXLSRibbonTraceReferences(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{
		{Value: sheet.Value{Kind: sheet.Number, Num: 1}},
		{Formula: "SUM(A1:A3)"},
	}})
	ws, v := x.current()
	if err := x.traceXLSReferences(false); err != nil || len(v.dependentTrace) != 1 || v.dependentTrace[0] != xlsRange(0, 1, 0, 1) {
		t.Fatalf("dependents = %v, err = %v", v.dependentTrace, err)
	}
	if err := v.GoTo(ws, "B1"); err != nil {
		t.Fatal(err)
	}
	if err := x.traceXLSReferences(true); err != nil || len(v.precedentTrace) != 1 || v.precedentTrace[0] != xlsRange(0, 0, 2, 0) {
		t.Fatalf("precedents = %v, err = %v", v.precedentTrace, err)
	}
	if err := x.mutate(sheet.AddSheet{Name: "Hidden"}, sheet.SetSheetVisible{Name: "Hidden"}); err != nil {
		t.Fatal(err)
	}
	ref := sheet.Ref{Sheet: "Hidden"}
	if err := x.goToTrace(sheet.Range{Start: ref, End: ref}); err == nil || x.book.ActiveSheet().Name() != "Sheet1" {
		t.Fatalf("hidden sheet became active: %v", err)
	}
}
