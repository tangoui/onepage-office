package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
)

func TestPDFRemoveEncryptionDropdown(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "protected.pdf")
	data, err := os.ReadFile(pdfFixture("encrypted"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path})
	d := driverFor(s)
	if !s.pdf.passwordOpen {
		t.Fatal("the encrypted file did not request a password")
	}
	s.pdf.passwordSignal().Set("fixture-owner")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("shell.protection.open"))
	v := s.activePDF()
	if v == nil || !v.Session.Security().Encrypted {
		t.Fatal("failed to open the encrypted fixture")
	}
	click(t, d, a11y.RoleTab, "保护")
	click(t, d, a11y.RoleButton, "加密")
	assertPDFMenuOrder(t, d, "设置打开密码…", "---", "移除加密", "设置编辑和打印权限…")
	click(t, d, a11y.RoleMenuItem, "移除加密")
	click(t, d, a11y.RoleButton, i18n.T("pdf.dropdown.removeEncryption"))
	if v.Session.Security().Encrypted {
		t.Fatal("the open PDF is still encrypted")
	}
	pdf, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if engine.SecurityOf(doc).Encrypted {
		t.Fatal("the saved PDF is still encrypted")
	}
}

func TestPDFProtectionDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "保护")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", i18n.T("pdf.m6.sign")))
	assertPDFMenuOrder(t, d, "添加数字签名")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	click(t, d, a11y.RoleButton, "密文")
	assertPDFMenuOrder(t, d, "页面密文", "文档属性密文", "---", "标记区域")
}
