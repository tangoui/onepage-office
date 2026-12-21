package shell

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/odf"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/textformat"
)

func TestOpenDocumentFormats(t *testing.T) {
	s := newTestShell(t, kind.Home)
	dir := t.TempDir()
	ctx := context.Background()
	word := docx.New()
	word.ReplaceBlocks(0, len(word.Body), []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "ODT export text"}}}})
	book := sheet.NewWorkbook()
	defer book.Close()
	if err := book.ImportCell(book.ActiveSheet(), 0, 0, sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: 42}}); err != nil {
		t.Fatal(err)
	}
	deck := pptx.New()
	deck.Slides[0].AddShape(&pptx.SpShape{Geom: "rect", Xfrm: dml.Xfrm{ExtCX: 4500000, ExtCY: 900000},
		Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: "ODP export text", SizeHundredthPt: 1800}}}}}})
	for _, format := range []struct {
		name     string
		kind     kind.Kind
		wantText string
		save     func(string) error
	}{
		{"letter.odt", kind.DOC, "ODT export text", func(p string) error { return odf.SaveText(ctx, p, word) }},
		{"book.ods", kind.XLS, "42", func(p string) error { return odf.SaveSheet(ctx, p, book) }},
		{"slides.odp", kind.PPT, "ODP export text", func(p string) error { return odf.SavePresentation(ctx, p, deck) }},
	} {
		t.Run(format.name, func(t *testing.T) {
			path := filepath.Join(dir, format.name)
			if err := format.save(path); err != nil {
				t.Fatal(err)
			}
			s.OpenPaths([]string{path})
			active := s.ws.Active()
			if active.Path != path || active.Kind != format.kind || active.Payload == nil {
				t.Fatalf("active tab = %#v", active)
			}
			s.saveActiveDocument(false)
			pdf := filepath.Join(dir, format.name+".pdf")
			s.pdf.output = func(_, _ string, _ bool) (string, error) { return pdf, nil }
			for _, menu := range s.fileMenuItems() {
				if menu.Label == "导出" && menu.Stage == "" {
					for _, item := range menu.Sub() {
						if item.Label == "导出为 PDF" && item.Run != nil {
							item.Run()
						}
					}
				}
			}
			data, err := os.ReadFile(pdf)
			if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Fatalf("PDF export: %v, %d bytes", err, len(data))
			}
			saveAsPDF := filepath.Join(dir, "saveas-"+format.name+".pdf")
			pick := func(string) (string, error) { return saveAsPDF, nil }
			s.docSave.pick, s.xlsOutput, s.pptSave.pick = pick, pick, pick
			s.saveActiveDocument(true)
			if active.Path != path {
				t.Fatalf("PDF export changed the active document path to %q", active.Path)
			}
			for _, output := range []string{pdf, saveAsPDF} {
				eng, err := sharedPDFEngine()
				if err != nil {
					t.Fatal(err)
				}
				exported, err := eng.Open(ctx, output, "")
				if err != nil {
					t.Fatal(err)
				}
				page, err := exported.Text(ctx, 0)
				exported.Close()
				if err != nil || !strings.Contains(strings.ReplaceAll(string(page.Runes), "\u00a0", " "), format.wantText) {
					t.Fatalf("exported text in %s = %q, %v", output, string(page.Runes), err)
				}
			}
			switch format.kind {
			case kind.DOC:
				if _, err := odf.OpenText(ctx, path); err != nil {
					t.Fatal(err)
				}
			case kind.XLS:
				out, err := odf.OpenSheet(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				out.Close()
			case kind.PPT:
				if _, err := odf.OpenPresentation(ctx, path); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestSniffMislabeledDoc(t *testing.T) {
	s := newTestShell(t, kind.Home)
	dir := t.TempDir()
	for _, fixture := range []struct{ filename, source, text, ext string }{
		{"rich.doc", `{\rtf1\ansi Rich text}`, "Rich text", ".rtf"},
		{"web.doc", `<html><body><p>Web text</p></body></html>`, "Web text", ".html"},
		{"fragment.doc", `<!-- exported --><h1>Heading</h1>`, "Heading", ".html"},
		{"plain.doc", "Plain text", "Plain text", ".txt"},
	} {
		path := filepath.Join(dir, fixture.filename)
		if err := os.WriteFile(path, []byte(fixture.source), 0600); err != nil {
			t.Fatal(err)
		}
		s.OpenPaths([]string{path})
		view := s.activeDocument()
		if view == nil || view.editor == nil {
			t.Fatalf("mislabeled %s was not opened", fixture.filename)
		}
		if got := view.editor.Document.Body[0].(*docx.Paragraph).Text(); got != fixture.text {
			t.Fatalf("imported %q; want %q", got, fixture.text)
		}
		s.docSave.pick = func(name string) (string, error) {
			if filepath.Ext(name) != fixture.ext {
				t.Errorf("save name %q; want extension %q", name, fixture.ext)
			}
			return filepath.Join(dir, name), nil
		}
		s.saveActiveDocument(false)
		if fixture.ext == ".txt" {
			state := s.docSave.text
			if !state.open || state.doc != s.ws.Active() || state.encodingSignal().Peek() != string(textformat.UTF8) {
				t.Fatalf("TXT save did not offer encoding selection: %+v", state)
			}
			if !s.finishWordSave(state.doc, view, state.path, textformat.Encoding(state.encodingSignal().Peek()), false) {
				t.Fatal("saving as TXT failed")
			}
			s.docSave.text = wordTextSave{}
		}
		if s.ws.Active().Path == path || filepath.Ext(s.ws.Active().Path) != fixture.ext {
			t.Fatalf("save replaced mislabeled source: %q", s.ws.Active().Path)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != fixture.source {
			t.Fatalf("original input changed: %q, %v", data, err)
		}
	}
}

func TestOfdViewerReadOnly(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "pdf", "testdata", "simple.pdf")})
	in := s.activePDF()
	if in == nil {
		t.Fatal("fixture PDF did not open")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "fixture.ofd")
	s.ofdOutput = func(string) (string, error) { return target, nil }
	s.exportPDFAsOFD(in)
	s.OpenPaths([]string{target})
	view := s.activePDF()
	if view == nil || view.fixed == nil || s.ws.Active().Path != target {
		t.Fatal("OFD did not open in the fixed-layout viewer")
	}
	if enabled, _, _ := s.reg.State("save"); enabled {
		t.Fatal("read-only OFD exposes in-place save")
	}
	if enabled, _, _ := s.reg.State("pd:pg:del"); enabled {
		t.Fatal("read-only OFD exposes page deletion")
	}
	if !view.Session.ReadOnly() {
		t.Fatal("the OFD session permits changes")
	}
	if _, err := s.buildPrintPDF(context.Background(), view, []int{1}, false, false); err != nil {
		t.Fatalf("OFD print PDF: %v", err)
	}
	out := filepath.Join(dir, "fixture.pdf")
	s.pdf.output = func(_, _ string, _ bool) (string, error) { return out, nil }
	s.saveActiveDocument(true)
	if b, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("OFD export produced %d PDF bytes: %v", len(b), err)
	}
	if view.Session.Dirty() || s.ws.Active().Path != target {
		t.Fatal("OFD export changed its source tab")
	}
}
