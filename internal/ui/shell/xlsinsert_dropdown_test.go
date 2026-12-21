package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSInsertDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "插入")
	click(t, d, a11y.RoleButton, "迷你图")
	click(t, d, a11y.RoleMenuItem, "盈亏")
	if state := x.advanced.organize; !state.openSignal().Peek() || state.choice != string(sheet.SparklineWinLoss) {
		t.Fatalf("sparkline dialog = %+v", state)
	}
	click(t, d, a11y.RoleButton, "取消")
	click(t, d, a11y.RoleButton, "文本框")
	click(t, d, a11y.RoleMenuItem, "竖排文本框")
	setXLSDataText(t, d, "文本框", "竖排")
	click(t, d, a11y.RoleButton, "确定")
	items := x.book.DrawingObjects(x.book.ActiveSheet().Name())
	if len(items) != 1 || !items[0].Vertical || items[0].Text != "竖排" {
		t.Fatalf("vertical text box = %+v", items)
	}
}
