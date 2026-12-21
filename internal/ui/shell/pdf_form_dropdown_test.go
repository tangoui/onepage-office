package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
)

func TestPDFFormDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "表单编辑")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "添加域"))
	assertPDFMenuOrder(t, d, "文本框", "复选框", "单选按钮组", "下拉框", "列表框", "按钮")
	click(t, d, a11y.RoleMenuItem, "复选框")
	v := s.activePDF()
	s.finishPDFFieldSelection(v, &pdfGesture{tool: pdfTool(v), start: engine.Point{X: 80, Y: 80}})
	if !v.formEditor.open || v.formEditor.fieldTypeSignal().Peek() != "checkbox" {
		t.Fatal("form field placement did not open the selected field type")
	}
	v.formEditor.open = false
	d.Settle()
	for _, label := range []string{"字体颜色", "域背景色", "边框"} {
		open := label
		if label != "域背景色" {
			open = i18n.T("ribbon.label.options", "label", label)
		}
		click(t, d, a11y.RoleButton, open)
		assertPDFMenuOrder(t, d, "其他颜色", "吸管")
		d.Key(input.KeyEscape, 0)
		d.Settle()
	}
	click(t, d, a11y.RoleButton, "退出编辑")
	click(t, d, a11y.RoleMenuItem, "退出编辑")
	if s.ws.Active().RibbonTab != "ribbon.tab.home" || pdfTool(v) != "select" {
		t.Fatal("form editor did not return to the home tab")
	}
}
