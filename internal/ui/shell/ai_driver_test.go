package shell

import (
	"image"
	"sync"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
)

// aiTestDriver applies queued worker callbacks on the driver thread before
// starting a frame, just as the window host does. Callbacks arriving during
// a frame are applied at the next frame boundary.
type aiTestDriver struct {
	*ui.Driver
	shell   *Shell
	mu      sync.Mutex
	pending []func()
}

func newAITestDriver(s *Shell, options ui.DriverOptions) *aiTestDriver {
	d := &aiTestDriver{Driver: ui.NewDriver(s.Draw, options), shell: s}
	s.BindRunner(d.Runner())
	s.pdf.post = d.post
	return d
}

func (d *aiTestDriver) post(fn func()) {
	d.mu.Lock()
	d.pending = append(d.pending, fn)
	d.mu.Unlock()
}

func (d *aiTestDriver) applyPosted() {
	d.mu.Lock()
	callbacks := d.pending
	d.pending = nil
	d.mu.Unlock()
	if len(callbacks) == 0 {
		return
	}
	for _, fn := range callbacks {
		fn()
	}
	d.shell.changed()
}

func (d *aiTestDriver) Frame() *image.RGBA {
	d.applyPosted()
	return d.Driver.Frame()
}

func (d *aiTestDriver) Settle() *image.RGBA {
	d.applyPosted()
	return d.Driver.Settle()
}

func (d *aiTestDriver) Click(p geom.Point) {
	d.applyPosted()
	d.Driver.Click(p)
}

func (d *aiTestDriver) RightClick(p geom.Point) {
	d.applyPosted()
	d.Driver.RightClick(p)
}

func (d *aiTestDriver) Key(k input.Key, mods input.Modifiers) {
	d.applyPosted()
	d.Driver.Key(k, mods)
}

func (d *aiTestDriver) Type(s string) {
	d.applyPosted()
	d.Driver.Type(s)
}

func (d *aiTestDriver) Scroll(p geom.Point, dy float32) {
	d.applyPosted()
	d.Driver.Scroll(p, dy)
}
