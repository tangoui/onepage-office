package shell

import (
	"bytes"
	"context"
	"github.com/tangoui/tango/ui"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/mailmerge"
	"onepage-office/internal/core/ooxml/docx"
)

func TestMailMergeOutputsPDF(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	d.Settle()
	view := s.activeDocument()
	view.editor.InsertInline(docx.NewMergeField("Name", docx.RunProps{}))
	view.merge = wordMailMerge{data: &mailmerge.Recipients{
		Fields: []string{"Name"}, Records: []map[string]string{{"Name": "Ada"}},
	}, matches: []int{0}, form: ui.NewSignal(wordMailMergeFormValues{open: true})}
	path := filepath.Join(t.TempDir(), "merged.pdf")
	s.pdf.output = func(_, _ string, folder bool) (string, error) {
		if folder {
			t.Fatal("PDF output should request a file")
		}
		return path, nil
	}
	s.finishWordMailMerge(view, 2)
	pdf, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("merged PDF: %v", err)
	}
	out, err := view.editor.Document.MergeRecords(context.Background(), view.merge.data.Records)
	if err != nil || out.Body[0].(*docx.Paragraph).Text() != "Ada" {
		t.Fatalf("PDF source did not resolve the merge field: %v", err)
	}
}
