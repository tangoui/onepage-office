package shell

import (
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/ribbon"
)

func TestXLSRibbonDropdownRunsAction(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleButton, "字号")
	click(t, d, a11y.RoleMenuItem, "14")
	if got := x.activeStyle().Font.Size; got != 14 {
		t.Fatalf("ribbon font size = %v", got)
	}
	click(t, d, a11y.RoleButton, "排序")
	click(t, d, a11y.RoleMenuItem, "自定义排序…")
	if !x.sort.open {
		t.Fatal("ribbon did not open sort dialog")
	}
}

func TestEveryXlsCommandWired(t *testing.T) {
	for _, action := range ribbon.Actions(kind.XLS) {
		if !(strings.HasPrefix(action, "x:") || strings.HasPrefix(action, "flag:x") || action == "brush" || action == "fr:find") {
			continue
		}
		t.Run(action, func(t *testing.T) {
			s := newTestShell(t, kind.XLS)
			d := s.ws.Active()
			x := testXLS(t, [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 2}}}, {{Value: sheet.Value{Kind: sheet.Number, Num: 1}}}})
			x.doc = d
			d.Payload = x
			if err := x.applyStyle(sheet.StylePatch{FontSize: xlsPtr(12.0)}); err != nil {
				t.Fatal(err)
			}
			if action == "x:clear" && x.applyStyle(sheet.StylePatch{Bold: xlsPtr(true)}) != nil {
				t.Fatal("could not prepare format to clear")
			}
			x.colorFill, x.colorInk = "1F9D55", "E5484D"
			if action == "x:recalc" || action == "x:recalc-sheet" {
				if err := x.mutate(sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Col: 1}, Cells: [][]sheet.Cell{{{Formula: "A1*2"}}}}); err != nil {
					t.Fatal(err)
				}
			}
			if action == "x:slicer" {
				if err := x.mutate(sheet.InsertTable{Sheet: "Sheet1", Range: xlsRange(0, 0, 1, 0)}); err != nil {
					t.Fatal(err)
				}
			}
			if action == "x:show-all" || action == "x:reapply-filter" {
				if err := x.mutate(sheet.SetFilter{Sheet: "Sheet1", Rng: xlsRange(0, 0, 1, 0), Col: 0, Allowed: []string{"2"}}); err != nil {
					t.Fatal(err)
				}
			}
			if strings.HasPrefix(action, "x:note:") {
				at := sheet.Ref{}
				if action != "x:note:delete" {
					at.Row = 1
				}
				if err := x.mutate(sheet.SetSheetNote{Sheet: "Sheet1", At: at, Text: "Note"}); err != nil {
					t.Fatal(err)
				}
			}
			if action == "x:trace:clear" {
				_, view := x.current()
				view.precedentTrace = []sheet.Range{xlsRange(0, 0, 0, 0)}
				view.dependentTrace = []sheet.Range{xlsRange(0, 0, 0, 0)}
			}
			if action == "x:insert-page-break" {
				ws, view := x.current()
				if err := view.GoTo(ws, "B2"); err != nil {
					t.Fatal(err)
				}
			}
			if action == "x:evaluate-formula" {
				if err := x.setCellInput("Sheet1", sheet.Ref{}, "=1+2"); err != nil {
					t.Fatal(err)
				}
			}
			_, _, stage := s.reg.State(action)
			if stage != "" {
				t.Fatalf("unexpected stage %q", stage)
			}
			if err := s.reg.Run(action); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(action, "x:chart:") {
				if len(x.book.Charts("Sheet1")) != 1 {
					t.Fatal("chart command did not insert a chart")
				}
				return
			}
			ws, view := x.current()
			style := x.activeStyle()
			_, filtered := ws.FilterRange()
			frozenRows, _ := ws.Freeze()
			result := map[string]bool{
				"x:font": style.Font.Name == "微软雅黑", "x:size": style.Font.Size == 11,
				"x:grow": style.Font.Size == 13, "x:shrink": style.Font.Size == 11,
				"x:bold": style.Font.Bold, "x:italic": style.Font.Italic, "x:u": style.Font.Underline == "single",
				"x:fill": style.Fill == "1F9D55", "x:color": strings.HasSuffix(style.Font.Color, "E5484D"),
				"x:border:all": style.Border[0].Style != 0, "x:clear": !style.Font.Bold,
				"x:al:l": style.HAlign == "left", "x:al:c": style.HAlign == "center", "x:al:r": style.HAlign == "right",
				"x:indent:1": style.Indent == 1, "x:indent:-1": style.Indent == 0, "x:wrap": style.Wrap,
				"x:merge:center": len(ws.Merges()) == 0,
				"x:fmt":          style.NumFmt == "General", "x:fmt:cur": style.NumFmt == "¥#,##0.00",
				"x:fmt:pct": style.NumFmt == "0.0%", "x:fmt:num": style.NumFmt == "#,##0",
				"x:dp:1": style.NumFmt == "0.0", "x:dp:-1": style.NumFmt == "0",
				"x:fmtdlg:0": x.format.open && x.format.tab == 0, "x:fmtdlg:1": x.format.open && x.format.tab == 1,
				"x:fmtdlg:2": x.format.open && x.format.tab == 2, "x:cond": x.conditions.open,
				"x:pivot": x.advanced.pivot.openSignal().Peek(), "x:validation": x.advanced.validation.openSignal().Peek(),
				"x:table":       x.advanced.organize.openSignal().Peek() && x.advanced.organize.command == "x:table",
				"x:sparkline":   x.advanced.organize.openSignal().Peek() && x.advanced.organize.command == "x:sparkline",
				"x:slicer":      x.advanced.organize.openSignal().Peek() && x.advanced.organize.command == "x:slicer",
				"x:duplicates":  x.advanced.organize.openSignal().Peek() && x.advanced.organize.command == "x:duplicates",
				"x:goal-seek":   x.advanced.whatIf.openSignal().Peek() && x.advanced.whatIf.action == "x:goal-seek",
				"x:text-import": x.advanced.external.openSignal().Peek() && x.advanced.external.action == "x:text-import",
				"x:sum":         x.pendingFormula == "=SUM(", "x:insfx": x.functions.open, "x:filter": filtered,
				"x:sort": x.sort.open, "x:recalc": ws.Cell(0, 1).Value.Num == 4, "x:showf": view.showFormulas,
				"flag:xgrid": view.hideGrid, "flag:xfbar": x.hideFormulaBar, "flag:xfreeze": frozenRows == 1,
				"brush": x.painter != nil, "fr:find": x.find.open,
				"x:strike": style.Font.Strike, "x:va:top": style.VAlign == "top", "x:va:center": style.VAlign == "center", "x:va:bottom": style.VAlign == "bottom",
				"x:print-preview":     x.printView.open && len(x.printView.pages) > 0,
				"x:insert-page-break": len(ws.PrintSettings().RowBreaks) == 1,
				"x:page-break-view":   view.pageBreakPreview,
				"x:show-all-notes":    view.showNotes,
				"x:reading-mode":      view.reading,
				"x:create-names":      x.advanced.formulaTools.openSignal().Peek(),
				"x:evaluate-formula":  x.advanced.formulaTools.evaluation.Cell.Value.Num == 3,
				"x:formula-errors":    x.advanced.formulaTools.openSignal().Peek(),
				"x:recalc-sheet":      ws.Cell(0, 1).Value.Num == 4,
				"x:print-grid":        ws.PrintSettings().Grid, "x:print-headings": ws.PrintSettings().Headings,
				"x:define-name":      x.advanced.names.openSignal().Peek() && x.advanced.names.value.Ref != "",
				"x:trace:precedents": x.traceDialog.open && x.traceDialog.title == "sheet.ribbon.precedents",
				"x:trace:dependents": x.traceDialog.open && x.traceDialog.title == "sheet.ribbon.dependents",
				"x:trace:clear":      len(view.precedentTrace) == 0 && len(view.dependentTrace) == 0,
				"x:show-all":         filtered && !ws.FilteredColumn(0) && ws.RowVisible(1),
				"x:reapply-filter":   filtered && ws.FilteredColumn(0) && !ws.RowVisible(1),
				"x:data-compare":     x.advanced.dataTools.openSignal().Peek(),
				"x:consolidate":      x.advanced.dataTools.openSignal().Peek(),
				"x:dropdown-list":    x.advanced.dataTools.openSignal().Peek(),
				"x:data-record":      x.advanced.record.openSignal().Peek(),
				"x:subtotal":         x.advanced.subtotal.openSignal().Peek(),
				"x:data-manager":     x.advanced.external.openSignal().Peek() && x.advanced.external.action == "x:data-manager",
				"x:split-text":       x.textColumns.openSignal().Peek(),
				"x:note:new":         x.objectDialog.open && x.objectDialog.at.Row == 0,
				"x:note:delete":      x.book.SheetNote(ws.Name(), sheet.Ref{}) == "",
				"x:note:prev":        view.Active().Row == 1 && x.objectDialog.valueSignal().Peek() == "Note",
				"x:note:next":        view.Active().Row == 1 && x.objectDialog.valueSignal().Peek() == "Note",
				"x:lock-cell":        !style.Locked, "flag:xheadings": view.HideHeaders,
			}
			if ok := result[action]; !ok {
				t.Errorf("command did not produce its expected state, style %+v", style)
			}
		})
	}
}

func TestSortWithMergesRefused(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{
		{{Value: sheet.Value{Kind: sheet.Number, Num: 3}}},
		{{Value: sheet.Value{Kind: sheet.Number, Num: 1}}},
		{{Value: sheet.Value{Kind: sheet.Number, Num: 2}}},
	})
	rng := xlsRange(0, 0, 2, 1)
	if err := x.mutate(sheet.Merge{Sheet: "Sheet1", Rng: xlsRange(0, 0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	if err := x.sortRegion(rng, false, []sheet.SortKey{{Col: 0}}); err == nil || err.Error() != "此操作要求合并单元格大小相同" {
		t.Fatalf("sort error = %v", err)
	}
	if got := x.book.ActiveSheet().Cell(0, 0).Value.Num; got != 3 {
		t.Fatalf("sort altered A1 = %v", got)
	}
}

func TestFilterPanel(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{
		{{Value: sheet.Value{Kind: sheet.String, Str: "地区"}}},
		{{Value: sheet.Value{Kind: sheet.String, Str: "华东"}}},
		{{Value: sheet.Value{Kind: sheet.String, Str: "华南"}}},
	})
	if err := x.toggleFilter(); err != nil {
		t.Fatal(err)
	}
	choices := x.filterChoices(0, "南")
	if len(choices) != 1 || choices[0].label != "华南" || choices[0].count != 1 {
		t.Fatalf("filter choices = %+v", choices)
	}
	if err := x.setFilter(0, []string{"华南"}); err != nil {
		t.Fatal(err)
	}
	ws := x.book.ActiveSheet()
	if ws.RowVisible(1) || !ws.RowVisible(2) {
		t.Fatal("filter did not update the grid")
	}
}

func TestCondFormatPaint(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 8}}}})
	if err := x.addCondition(xlsRange(0, 0, 0, 0), sheet.CondRule{
		Kind: sheet.CondGreater, First: sheet.Value{Kind: sheet.Number, Num: 5},
		Style: sheet.StylePatch{Fill: xlsPtr("FFC7CE")},
	}); err != nil {
		t.Fatal(err)
	}
	ws := x.book.ActiveSheet()
	style, _ := x.styleAt(ws, 0, 0, ws.Cell(0, 0))
	if style.Fill != "FFC7CE" {
		t.Fatalf("conditional fill = %q", style.Fill)
	}
}

func TestCellDialogApplies(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 8}}}})
	x.openFormat(0)
	x.format.form.Update(func(d xlsCellForm) xlsCellForm {
		d.style.Font.Bold, d.style.Fill, d.style.Wrap = true, "E9F5EE", true
		return d
	})
	if err := x.applyCellFormat(); err != nil {
		t.Fatal(err)
	}
	cell := x.book.ActiveSheet().Cell(0, 0)
	style := x.book.Style(cell.StyleID)
	if !style.Font.Bold || style.Fill != "E9F5EE" || !style.Wrap {
		t.Fatalf("saved format = %+v", style)
	}
}

func TestFormatPainter(t *testing.T) {
	x := testXLS(t, [][]sheet.Cell{{
		{Value: sheet.Value{Kind: sheet.String, Str: "from"}},
		{Value: sheet.Value{Kind: sheet.String, Str: "target"}},
	}})
	if err := x.applyStyle(sheet.StylePatch{Bold: xlsPtr(true)}); err != nil {
		t.Fatal(err)
	}
	x.armPainter()
	ws, v := x.current()
	_ = v.GoTo(ws, "B1")
	if err := x.applyPainter(); err != nil {
		t.Fatal(err)
	}
	b := ws.Cell(0, 1)
	if b.Value.Str != "target" || !x.book.Style(b.StyleID).Font.Bold || x.painter != nil {
		t.Fatalf("painted B1 = %+v", b)
	}
}
