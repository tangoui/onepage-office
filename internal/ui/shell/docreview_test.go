package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestAcceptRejectFromUI(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.SetTrackChanges(true)
	v.editor.Type("修订", v.blinkStart)
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, "接受修订")
	if len(v.editor.Document.Revisions()) != 0 || v.editor.Paragraph(v.editor.Selection.Focus).Text() != "修订" {
		t.Fatal("accept button did not apply the revision")
	}
	v.editor.Type("删除", v.blinkStart)
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, "拒绝修订")
	if len(v.editor.Document.Revisions()) != 0 || v.editor.Paragraph(v.editor.Selection.Focus).Text() != "修订" {
		t.Fatal("reject button did not remove the insertion")
	}
}

func TestCommentsPanel(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("会员")
	v.editor.SelectAll()
	id := v.editor.AddComment("陈静", "建议保留会员编号")
	s.changed()
	d.Settle()
	click(t, d, a11y.RoleButton, "建议保留会员编号")
	if v.review.commentID != id || v.editor.SelectedText() != "会员" {
		t.Fatal("comment card did not select its text")
	}
}
