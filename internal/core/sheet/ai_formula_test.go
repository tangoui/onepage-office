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
