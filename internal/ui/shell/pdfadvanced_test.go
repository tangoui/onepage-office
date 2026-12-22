package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestPDFProtectionDialogs(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "保护")
	click(t, d, a11y.RoleButton, "清除隐私")
	if _, ok := d.A11yFind(a11y.RoleDialog, "清除隐私信息"); !ok {
		t.Fatal("privacy command did not open its dialog")
	}
	click(t, d, a11y.RoleButton, "取消")
	click(t, d, a11y.RoleButton, "验证签名")
	if _, ok := d.A11yFind(a11y.RoleDialog, "签名面板"); !ok {
		t.Fatal("signature command did not open its dialog")
	}
	if _, ok := d.FindText("这个文件还没有数字签名。"); !ok {
		t.Fatal("signature panel should say the fixture is unsigned")
	}
}

func TestPDFPageNumberDialog(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, "页码")
	if _, ok := d.A11yFind(a11y.RoleDialog, "页眉页脚"); !ok {
		t.Fatal("page-number command did not open its dialog")
	}
}

func TestPDFToolPasswordRetriesWithoutOpeningDocument(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.openPDFTools("split")
	d := driverFor(s)
	s.addPDFToolFiles([]string{pdfFixture("encrypted")})
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleDialog, "输入密码"); !ok {
		t.Fatal("encrypted tools input should request a password")
	}
	s.pdf.tools.passwordSignal().Set("incorrect")
	click(t, d, a11y.RoleButton, "打开")
	if !s.pdf.tools.passwordOpen {
		t.Fatal("invalid password closed the prompt")
	}
	s.pdf.tools.passwordSignal().Set("fixture-owner")
	click(t, d, a11y.RoleButton, "打开")
	if s.pdf.tools.passwordOpen || len(s.currentPDFToolFiles()) != 1 || s.activePDF() != nil {
		t.Fatal("valid password should attach the file to the tools page")
	}
}

func TestPDFToolMergeRangesFollowReorderedRows(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.openPDFTools("merge")
	path := pdfFixture("simple")
	s.addPDFToolFiles([]string{path, path})
	d := driverFor(s)
	t.Cleanup(d.Runner().Close)

	label := i18n.T("pdf.toolpage.pageRanges")
	semanticType(t, d, label, "1")
	before := d.A11yFindAll(a11y.RoleTextbox, label)
	if len(before) != 2 || before[0].Value != "1" || before[1].Value != i18n.T("home.all") {
		t.Fatalf("page ranges before reorder = %+v", before)
	}
	first, second := before[0].ID, before[1].ID

	s.movePDFToolFile(0, 1)
	s.changed()
	d.Settle()
	after := d.A11yFindAll(a11y.RoleTextbox, label)
	if len(after) != 2 || after[0].ID != second || after[1].ID != first {
		t.Fatalf("page range controls lost their row identity: %+v", after)
	}
	if after[0].Value != i18n.T("home.all") || after[1].Value != "1" {
		t.Fatalf("page ranges after reorder = %q, %q", after[0].Value, after[1].Value)
	}
}
