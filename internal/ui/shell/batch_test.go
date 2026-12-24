package shell

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
)

func TestBatchProgressUpdatesOnFirstFrame(t *testing.T) {
	draw := func(done *ui.Signal[int]) *ui.Driver {
		s := &Shell{}
		d := ui.NewDriver(func(c *ui.Context) {
			batch := &batchView{busy: true}
			batch.progress.Done, batch.progress.Total = done.Get(c), 10
			s.drawBatchProgress(c, batch)
		}, ui.DriverOptions{
			Width: 420, Height: 120, Theme: NewTangoTheme(false, nil),
			Animations: true, Accessibility: true,
		})
		t.Cleanup(d.Runner().Close)
		d.Frame()
		return d
	}

	done := ui.NewSignal(2)
	driver := draw(done)
	target := draw(ui.NewSignal(7))
	done.Set(7)
	if got := driver.Frame(); !bytes.Equal(got.Pix, target.Image().Pix) {
		t.Error("progress fill did not reach 70% on the first frame")
	}
	title := fmt.Sprintf(i18n.T("batch.progress"), 7, 10)
	node, ok := driver.A11yFind(a11y.RoleProgressBar, title)
	if !ok || node.ValueNow != 70 {
		t.Errorf("progress bar after 2 to 7: %+v", node)
	}
}
