package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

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
