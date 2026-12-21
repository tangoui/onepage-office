package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestFormulaErrorsDisplay(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	driver := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	if err := x.setCellInput("Sheet1", sheet.Ref{}, "=1/0"); err != nil {
		t.Fatal(err)
	}
	if got := x.book.ActiveSheet().Cell(0, 0).Value; got.Kind != sheet.Error || got.Str != "#DIV/0!" {
		t.Fatalf("division result = %+v", got)
	}
	if err := x.setCellInput("Sheet1", sheet.Ref{}, "=A1"); err != nil {
		t.Fatal(err)
	}
	s.changed()
	driver.Settle()
	if _, ok := driver.FindText("循环引用：A1"); !ok {
		t.Fatal("missing cycle status")
	}
}

func TestXLSFormulaEditorUsesInterfaceFont(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleButton, "编辑栏")
	if x.edit == nil {
		t.Fatal("formula bar did not get focus")
	}
	want := x.edit.cell.Options.FontFamily
	if got := x.edit.bar.Options.FontFamily; got != want || got == "monospace" {
		t.Fatalf("formula bar uses %q, want interface font %q", got, want)
	}
}

func TestIMECompositionInCell(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	driver := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	grid, ok := driver.A11yFind(a11y.RoleGrid, "工作表网格")
	if !ok {
		t.Fatal("grid not found")
	}
	driver.Click(geom.Pt(grid.Bounds.X+58, grid.Bounds.Y+34))
	driver.Inject(input.Composition{Text: "zhong", Cursor: 5})
	driver.Settle()
	if x.edit == nil {
		t.Fatal("IME did not open the cell editor")
	}
	active, caret := driver.TextInputActive()
	if !active || caret.X < grid.Bounds.X+42 || caret.Y < grid.Bounds.Y+25 {
		t.Fatalf("cell candidate caret = %+v, active = %v", caret, active)
	}
	driver.Type("中国")
	driver.Key(input.KeyEnter, 0)
	driver.Settle()
	if got := x.book.ActiveSheet().Cell(0, 0).Value.Str; got != "中国" {
		t.Fatalf("IME commit = %q", got)
	}
}
