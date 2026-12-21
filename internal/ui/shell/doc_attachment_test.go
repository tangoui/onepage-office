package shell

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordAttachmentRibbon(t *testing.T) {
	dir := t.TempDir()
	source, output := filepath.Join(dir, "sample.txt"), filepath.Join(dir, "extracted.txt")
	body := []byte("attachment payload\n")
	if err := os.WriteFile(source, body, 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.DOC)
	s.docSave.attachmentPick = func() (string, error) { return source, nil }
	s.docSave.attachmentSave = func(name string) (string, error) {
		if name != "sample.txt" {
			t.Errorf("default extraction filename = %q", name)
		}
		return output, nil
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.attachment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.addAttachment"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.addAttachment"))
	v := s.activeDocument()
	file := filepath.Join(dir, "attached.docx")
	if err := v.editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	v = newWordDocumentFor(disk)
	s.ws.Active().Payload = v
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.attachment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.addAttachment"))
	click(t, d, a11y.RoleButton, i18n.T("word.save.saveAs"))
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("extracted data = %q, error = %v", got, err)
	}
}
