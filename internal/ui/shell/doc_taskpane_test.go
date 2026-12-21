package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestWordTaskPaneAppliesStyle(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.taskPane"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.heading1"))
	if got := s.activeDocument().editor.CurrentParagraph().StyleID; got != "Heading1" {
		t.Fatalf("task pane applied %q", got)
	}
	v := s.activeDocument()
	v.editor.Paste("Review this text")
	v.editor.SelectAll()
	comment := v.editor.AddComment("Editor", "Confirm the title")
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.reviewPane"))
	click(t, d, a11y.RoleButton, i18n.T("word.review.edit"))
	if !v.review.commentOpen || v.review.commentID != comment {
		t.Fatal("task pane did not open the comment editor")
	}
	v.review.commentOpen = false
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.taskPane"))
	if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("doc.parity.reviewPane")); ok {
		t.Fatal("task pane did not close")
	}
}
