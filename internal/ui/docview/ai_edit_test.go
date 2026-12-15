package docview

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestAITextWritebackUndo(t *testing.T) {
	document := docx.New()
	document.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{
		&docx.Run{Text: "one", Props: docx.RunProps{Bold: true}},
		&docx.Run{Text: " two", Props: docx.RunProps{Italic: true}},
		&docx.Run{Text: " three"},
	}})
	path := filepath.Join(t.TempDir(), "document.docx")
	snapshot := func() []byte {
		t.Helper()
		if err := document.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		result, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := snapshot()
	var err error
	document, err = docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	e := New(document, fixedWidth{}, layout.Options{})
	start, end := Pos{[]int{0}, 3}, Pos{[]int{0}, 7}
	for _, tc := range []struct {
		target     Selection
		text, want string
	}{
		{Selection{start, end}, " replacement", "one replacement three"},
		{Selection{end, end}, "\ninserted", "one two\ninserted three"},
	} {
		rev := e.Revision()
		if !e.ApplyTextAt(rev, tc.target, tc.text) {
			t.Fatal("writeback did not apply")
		}
		e.SelectAll()
		if got := e.SelectedText(); got != tc.want {
			t.Fatalf("text = %q, want %q", got, tc.want)
		}
		if !tc.target.Empty() {
			runs := e.Paragraph(start).Inlines
			replacement := runs[1].(*docx.Run)
			if replacement.Props.Bold || !replacement.Props.Italic {
				t.Fatalf("replacement formatting = %+v", replacement.Props)
			}
		}
		if e.ApplyTextAt(rev, tc.target, "stale") {
			t.Fatal("stale revision accepted")
		}
		if !e.Undo() || e.Undo() || !bytes.Equal(snapshot(), before) {
			t.Fatal("one undo did not restore the original DOCX bytes")
		}
	}
}

func TestAIReplaceUsesFieldResultFormatting(t *testing.T) {
	d := docx.New()
	d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{
		&docx.Field{Inlines: []docx.Inline{&docx.Run{Text: "field", Props: docx.RunProps{Bold: true}}}},
	}})
	e := New(d, fixedWidth{}, layout.Options{})
	if !e.ApplyTextAt(e.Revision(), e.BodyRange(), "replacement") {
		t.Fatal("field writeback failed")
	}
	run, ok := e.Paragraph(at(0, 0)).Inlines[0].(*docx.Run)
	if !ok || !run.Props.Bold {
		t.Fatalf("replacement did not keep the field's character format: %#v", run)
	}
}

func TestAIInsertAtStartPrecedesTable(t *testing.T) {
	e := editor("after table")
	tbl := &docx.Table{Rows: []docx.Row{{Cells: []docx.TableCell{{Blocks: []docx.Block{
		&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "cell"}}},
	}}}}}}
	e.Document.ReplaceBlocks(0, 0, []docx.Block{tbl})
	e = New(e.Document, fixedWidth{}, layout.Options{})
	if !e.InsertTextAtStart(e.Revision(), "summary") {
		t.Fatal("could not insert summary before table")
	}
	p, ok := e.Document.Body[0].(*docx.Paragraph)
	if !ok || p.Text() != "summary" || e.Document.Body[1] != tbl {
		t.Fatal("summary did not precede the table")
	}
	if !e.Undo() || e.Undo() || e.Document.Body[0] != tbl {
		t.Fatal("single undo did not restore leading table")
	}
}
