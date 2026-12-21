package shell

import (
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/pdf/engine"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestFindAndApplyRedactFromRibbon(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "保护")
	click(t, d, a11y.RoleButton, "密文")
	click(t, d, a11y.RoleMenuItem, "查找并涂黑…")
	v := s.activePDF()
	ui.Field(v.redact.querySignal(), func(v *engine.RedactQuery) *string { return &v.Keyword }).Set("page 1")
	click(t, d, a11y.RoleButton, "全部涂黑")
	if len(s.pdfRedactionRegions(v)[0]) != 1 {
		t.Fatal("the query should mark the matching region on page 1")
	}
	click(t, d, a11y.RoleButton, "密文")
	click(t, d, a11y.RoleMenuItem, "应用全部密文")
	click(t, d, a11y.RoleButton, "应用")
	p, err := v.Session.Doc().Text(t.Context(), 0)
	if err != nil || strings.Contains(string(p.Runes), "page 1") {
		t.Fatalf("text after redaction = %q, %v", string(p.Runes), err)
	}
}
