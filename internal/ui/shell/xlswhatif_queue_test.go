package shell

import (
	"testing"
	"time"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSWhatIfCompletesQueuedInputBeforeSaving(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		first        float64
	}{{"goal found", "B1", 5}, {"invalid target", "C1", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(t, kind.XLS)
			tab := s.ws.Active()
			x := newXLSDocument(tab, sheet.NewWorkbook())
			tab.Payload = x
			t.Cleanup(func() { s.releaseXLS(tab) })
			ws := x.book.ActiveSheet()
			if err := x.mutate(sheet.SetCalculationMode{Mode: "manual"}, sheet.SetCells{
				Sheet: ws.Name(), Cells: [][]sheet.Cell{{
					{Value: sheet.Value{Kind: sheet.Number, Num: 2}},
					{Formula: "A1*2"},
				}},
			}); err != nil {
				t.Fatal(err)
			}

			posted := make(chan func(), 1)
			x.calcPost = func(fn func()) { posted <- fn }
			if err := x.applyXLSWhatIf(&xlsWhatIf{
				action: "x:goal-seek", worksheet: ws.Name(), target: tc.target, input: "A1", goal: "10",
			}); err != nil {
				t.Fatal(err)
			}
			if err := x.setCellInput(ws.Name(), sheet.Ref{Row: 1, Col: 0}, "27"); err != nil {
				t.Fatal(err)
			}
			saved := false
			x.afterCalc = func() {
				saved = true
				if got := ws.Cell(1, 0).Value.Num; got != 27 {
					t.Errorf("save saw queued input %g, want 27", got)
				}
			}
			select {
			case finish := <-posted:
				finish()
			case <-time.After(5 * time.Second):
				t.Fatal("what-if worker did not finish")
			}
			if got := ws.Cell(0, 0).Value.Num; got < tc.first-1e-7 || got > tc.first+1e-7 {
				t.Errorf("goal seek left A1 = %g, want %g", got, tc.first)
			}
			if !saved || len(x.pendingEdits) != 0 {
				t.Fatalf("save called = %v, pending edits = %d", saved, len(x.pendingEdits))
			}
		})
	}
}
