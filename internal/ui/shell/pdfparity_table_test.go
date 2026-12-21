package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
)

func TestPDFParityEditTableAfterReopen(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "插入")
	click(t, d, a11y.RoleButton, "插入表格")
	d.Drag(geom.Pt(560, 340), geom.Pt(810, 460))
	d.Settle()
	click(t, d, a11y.RoleTextbox, "内容")
	d.Type("Initial")
	d.Settle()
	click(t, d, a11y.RoleTextbox, "列数")
	d.Key(input.KeyA, input.ModCtrl|input.ModMeta)
	d.Type("2")
	d.Settle()
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "11-table.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(t, d, a11y.RoleButton, "确定")
	original := s.activePDF()
	if original.contentDialog.open {
		t.Fatalf("insert dialog did not close: %+v", original.contentDialog.table)
	}
	tables, err := engine.PDFTables(t.Context(), original.Session.Doc(), 0)
	if err != nil || len(tables) != 1 {
		t.Fatalf("inserted tables = %+v, %v", tables, err)
	}
	out := filepath.Join(t.TempDir(), "table.pdf")
	if err := s.activePDF().Session.WriteCopy(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	reopened := newTestShell(t, kind.Home)
	reopened.OpenPaths([]string{out})
	d = driverFor(reopened)
	v := reopened.activePDF()
	page := v.Layout.Pages[0]
	origin := geom.Pt(580, 359)
	d.Inject(input.Pointer{Kind: input.Move, Pos: origin})
	d.Inject(input.Pointer{Kind: input.Press, Pos: origin, Button: input.ButtonLeft, Clicks: 2})
	d.Inject(input.Pointer{Kind: input.Release, Pos: origin, Button: input.ButtonLeft, Clicks: 2})
	d.Settle()
	if !v.contentDialog.open || v.contentDialog.table.cellSignal().Peek().Text != "Initial" || v.contentDialog.table.cellSignal().Peek().ColumnSpan != 2 {
		t.Fatalf("reopened table editor = %+v, page = %+v", v.contentDialog, page)
	}
	click(t, d, a11y.RoleTextbox, "内容")
	d.Key(input.KeyEnd, 0)
	d.Type(" revised")
	d.Settle()
	click(t, d, a11y.RoleButton, "在上方插入行")
	click(t, d, a11y.RoleButton, "删除列")
	click(t, d, a11y.RoleButton, "确定")
	dest := filepath.Join(t.TempDir(), "revised.pdf")
	if err := v.Session.WriteCopy(t.Context(), dest); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := eng.Open(t.Context(), dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	tables, err = engine.PDFTables(t.Context(), doc, 0)
	if err != nil || len(tables) != 1 || tables[0].Rows != 4 || tables[0].Columns != 2 || len(tables[0].Cells) != 1 ||
		tables[0].Cells[0].Text != "Initial revised" || tables[0].Cells[0].ColumnSpan != 1 {
		t.Fatalf("saved tables = %+v, %v", tables, err)
	}
}
