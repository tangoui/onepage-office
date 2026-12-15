package sheet

import (
	"errors"
	"testing"
)

func TestAIFormulaPreview(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	at := Ref{Col: 2}
	if err := book.Do(SetCells{Sheet: "Sheet1", Cells: [][]Cell{{
		{Value: Value{Kind: Number, Num: 8}},
		{Value: Value{Kind: Number, Num: 4}},
	}}}); err != nil {
		t.Fatal(err)
	}
	input := book.AISource()
	for formula, want := range map[string]string{
		"=SUM(A1:B1)":              "12",
		"=SUM(A:A)":                "8",
		"=IF(A1>B1,\"A1\",\"B1\")": "A1",
		"=\"[book.xlsx] x | y\"":   "[book.xlsx] x | y",
	} {
		got, err := input.PreviewFormula(t.Context(), "Sheet1", at, formula)
		if err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", formula, got, err, want)
		}
	}
	if cell := book.ActiveSheet().Cell(at.Row, at.Col); cell != (Cell{}) {
		t.Fatalf("preview changed the source cell: %+v", cell)
	}

	for _, formula := range []string{
		"1", "=", `=REPT("x",1000000000)`, `=IF(TRUE,REPT("x",1000000000),0)`,
		"=SEQUENCE(1000000,16384)", "=TRANSPOSE(A1:B1)", "=FILTER(A1:B1,A1:B1>0)",
		"=sum(A1,", "=1+", "=1)", "=\"unclosed", "=1+(*2)", "=SUM A1",
		"=SUM(C1:C2)", "=MissingName", `='[book.xlsx]Sheet1'!A1`,
		`=SUM([1]Sheet1!A1)`, "=foo|'bar'!A1", "=MyMacro()",
		`=IFERROR(MyMacro(),1)`, `=SUM(_xlfn.WEBSERVICE("https://example.test"))`,
		`=HYPERLINK("https://example.test","x")`, `=INDIRECT(A1)`,
		`=_xlfn.CALL("x")`, `=RUN("x")`, `=REGISTER.ID("x")`,
		"=SUM(ARRAY(1))", "=SUM(ARRAYROW(1))",
	} {
		if _, err := input.PreviewFormula(t.Context(), "Sheet1", at, formula); !errors.Is(err, ErrAIFormula) {
			t.Errorf("%s: expected a formula validation error, got %v", formula, err)
		}
	}
	if err := book.Do(SetCells{Sheet: "Sheet1", At: at, Cells: [][]Cell{{{Formula: "1+2"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := input.PreviewFormula(t.Context(), "Sheet1", at, "=1"); !errors.Is(err, ErrAISourceChanged) {
		t.Fatalf("obsolete source: %v", err)
	}
}

func TestAIFormulaPreviewBoundsAndRecalc(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	if err := book.Do(SetCells{Sheet: "Sheet1", Cells: [][]Cell{{
		{Value: Value{Kind: Number, Num: 8}},
		{Formula: "A1+1", Value: Value{Kind: Number, Num: 99}},
	}}}); err != nil {
		t.Fatal(err)
	}
	source := book.AISource()
	for _, tc := range []struct {
		at   Ref
		expr string
	}{
		{Ref{}, "=B1+1"}, // B1 already depends on A1.
		{Ref{Row: MaxRows - 1, Col: MaxCols - 1}, "=1"},
		{Ref{Col: 2}, "=SUM(A1:B1048575)"},
	} {
		if _, err := source.PreviewFormula(t.Context(), "Sheet1", tc.at, tc.expr); !errors.Is(err, ErrAIFormula) {
			t.Errorf("%s succeeded or returned the wrong error: %v", tc.expr, err)
		}
	}
	at := Ref{Col: 2}
	got, err := source.PreviewFormula(t.Context(), "Sheet1", at, "=B1+1")
	if err != nil || got != "10" {
		t.Fatalf("preview used stale cached value: %q, %v", got, err)
	}
	if err := book.Do(SetCells{Sheet: "Sheet1", At: at, Cells: [][]Cell{{{Formula: "B1+1"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := book.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if v := book.ActiveSheet().Cell(0, 2).Value; v.Kind != Number || v.Num != 10 {
		t.Fatalf("recalculation differs from preview: %+v", v)
	}
}

func TestAISourceBoundsAfterClearingLastCell(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	at := Ref{Row: 25}
	for _, cell := range []Cell{{Value: Value{Kind: Number, Num: 1}}, {}} {
		if err := book.Do(SetCells{Sheet: "Sheet1", At: at, Cells: [][]Cell{{cell}}}); err != nil {
			t.Fatal(err)
		}
	}
	ws := book.ActiveSheet()
	if ws.boundsValid {
		t.Fatal("test expected dirty bounds")
	}
	rows, _, err := book.AISource().Bounds(t.Context(), "Sheet1")
	if err != nil || rows != 26 || ws.boundsValid {
		t.Fatalf("AI bounds unexpectedly scanned or mutated the sheet: %d, %v", rows, err)
	}
}
