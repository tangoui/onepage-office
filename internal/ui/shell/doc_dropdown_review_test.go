package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordReviewDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.compare"))
	for _, key := range []string{"ribbon.toolbar.compare", "doc.dropdown.compareOther"} {
		if _, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T(key)); !ok {
			t.Fatalf("comparison menu lacks %q", key)
		}
	}
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.compare"))
	if !v.review.compare.open {
		t.Fatal("comparison menu did not open its dialog")
	}
	v.review.compare.open = false
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.trackChanges"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.changeAuthor"))
	v.review.authorName = "Editor"
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if v.editor.Document.RevisionAuthor() != "Editor" {
		t.Fatal("revision user name did not change")
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.documentView"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.twoPages"))
	if !v.wordViewFlags.twoPages {
		t.Fatal("two page view did not activate")
	}
}

func TestWordCompareShowsSourceDocuments(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	s.activeDocument().editor.Paste("Original source")
	revised := docx.New()
	revised.ReplaceBlocks(0, 0, []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Revised source"}}}})
	file := filepath.Join(t.TempDir(), "revised.docx")
	if err := revised.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.compare"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.compare"))
	s.activeDocument().review.compare.path = file
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.compare"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.compare"))
	sources, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("doc.dropdown.compareSources"))
	if !ok || sources.States.Has(a11y.Disabled) {
		t.Fatal("comparison result lacks its source menu")
	}
	d.Move(center(sources.Bounds))
	d.Settle()
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.compareShowBoth"))
	panes := s.activeDocument().review.sources
	if panes.mode != 3 || panes.original.editor.Document.BodyText() != "Original source" || panes.revised.editor.Document.BodyText() != "Revised source" {
		t.Fatalf("unexpected comparison sources: %d, %q, %q", panes.mode,
			panes.original.editor.Document.BodyText(), panes.revised.editor.Document.BodyText())
	}
	if _, ok := d.A11yFind(a11y.RoleHeading, i18n.T("doc.dropdown.compareOriginal")); !ok {
		t.Fatal("comparison result did not display the original")
	}
	if _, ok := d.A11yFind(a11y.RoleHeading, i18n.T("doc.dropdown.compareRevised")); !ok {
		t.Fatal("comparison result did not display the revised document")
	}
}

func TestWordReviewProofingLanguageRoundTrip(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("zzzxqz")
	v.editor.SelectAll()
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.spelling"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.proofingLanguage"))
	click(t, d, a11y.RoleRadio, i18n.T("doc.dropdown.proofingJapanese"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if len(v.editor.SpellingIssues()) != 0 {
		t.Fatal("English checker still reported issues in text marked Japanese")
	}
	file := filepath.Join(t.TempDir(), "proofing.docx")
	if err := v.editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	opened, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	if opened.BodyText() != "zzzxqz" {
		t.Fatalf("proofing changed document text: %q", opened.BodyText())
	}
	parsed := newWordDocumentFor(opened)
	if len(parsed.editor.SpellingIssues()) != 0 {
		t.Fatal("proofing language was lost after reopening")
	}
}
