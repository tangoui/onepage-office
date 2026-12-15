package shell

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slideview"
)

var stressPairs = flag.Int("perf-native-stress-pairs", 0, "fresh offscreen CPU / Windows D3D11 pairs per stress document")

const nativeStressMarker = "ONEPAGE_NATIVE_STRESS "

func TestPerfNativeStress(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("TANGO_E2E") != "1" || *stressPairs == 0 {
		t.Skip("run via xtest --gui with -perf-native-stress-pairs and -perf-stress")
	}
	out := *perfOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if *perfStress == "" || out == "" || *stressPairs < 1 {
		t.Fatal("set -perf-stress, -perf-output (or XTEST_ARTIFACT_DIR), and a positive pair count")
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"200-pages.docx", "100000-rows.xlsx", "100-slides.pptx", "500-pages.pdf"} {
		if *perfFormat != "" && filepath.Ext(name) != "."+*perfFormat {
			continue
		}
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join(*perfStress, name))
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			fixture := perfmeasure.Row{Case: name, Metric: "fixture", Detail: fmt.Sprintf("%d bytes, sha256 %x", len(data), sha256.Sum256(data))}
			for pair := range *stressPairs {
				modes := [2]string{"offscreen", "gpu"}
				if pair%2 == 1 {
					modes[0], modes[1] = modes[1], modes[0]
				}
				for _, mode := range modes {
					rows := nativeStressProcess(t, bin, path, mode)
					if err := perfmeasure.Write(out, fmt.Sprintf("%s-%02d-%s", name, pair+1, mode), append(rows, fixture)); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func nativeStressProcess(t *testing.T, bin, path, mode string) []perfmeasure.Row {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "ONEPAGE_NATIVE_STRESS_PATH="+path, "ONEPAGE_NATIVE_STRESS_MODE="+mode,
		"ONEPAGE_NATIVE_STRESS_DATA="+t.TempDir(), "TANGO_LAUNCH_BACKGROUND=1", "TANGO_RENDERER=gpu")
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v (context: %v)\n%s", mode, err, ctx.Err(), data)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if payload, ok := strings.CutPrefix(line, nativeStressMarker); ok {
			var rows []perfmeasure.Row
			if err := json.Unmarshal([]byte(payload), &rows); err != nil {
				t.Fatal(err)
			}
			return rows
		}
	}
	t.Fatalf("%s: missing child result\n%s", mode, data)
	return nil
}

// TestMain dispatches this before Go's test runner starts its test goroutine,
// so Tango opens and drives the Windows message queue on the main OS thread.
func runNativeStressChild(path, mode, dataDir string) error {
	if path == "" || dataDir == "" {
		return errors.New("native stress child needs a document and an isolated data directory")
	}
	st, warnings := store.Open(dataDir)
	if len(warnings) != 0 {
		return errors.Join(warnings...)
	}
	ws, reg := workspace.New(), command.New()
	s := New(reg, ws, st)
	defer s.ClosePDFs()
	RegisterCommands(reg, s)
	defer func() {
		for _, tab := range ws.Docs() {
			s.releaseXLS(tab)
		}
	}()
	p := &nativeStress{shell: s, name: filepath.Base(path), mode: mode}
	page := func(c *ui.Context) {
		start := time.Now()
		s.Draw(c)
		p.draw += time.Since(start)
		p.content = s.StartupContentReady(path)
		if p.focusSlide {
			c.SetFocus(s.activePPT().focus)
			p.focusSlide = false
		}
	}
	var err error
	switch mode {
	case "offscreen":
		d := ui.NewDriver(page, ui.DriverOptions{Width: 1400, Height: 900, Theme: NewTangoTheme(false, nil), Accessibility: true})
		p.r = d.Runner()
		defer p.r.Close()
		s.BindRunner(p.r)
		if err = p.r.Frame(); err == nil {
			err = p.measure(path, func(fn func() error) error { return fn() })
		}
	case "gpu":
		if runtime.GOOS != "windows" || os.Getenv("TANGO_E2E") != "1" {
			return errors.New("the native probe requires the Windows xtest desktop")
		}
		err = p.runWindow(page, path)
	default:
		return fmt.Errorf("unknown stress mode %q", mode)
	}
	if err != nil {
		return err
	}
	data, err := json.Marshal(p.rows)
	if err != nil {
		return err
	}
	fmt.Println(nativeStressMarker + string(data))
	return nil
}

type nativeStress struct {
	shell      *Shell
	r          *ui.Runner
	name, mode string
	rows       []perfmeasure.Row
	draw       time.Duration
	content    bool
	focusSlide bool
	afterFrame func()
}

func (p *nativeStress) runWindow(page func(*ui.Context), path string) error {
	watchdog := time.AfterFunc(35*time.Second, func() {
		fmt.Fprintln(os.Stderr, "native window probe exceeded 35 seconds")
		_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
	})
	defer watchdog.Stop()
	app := tango.New(tango.Options{Name: "GoOffice stress benchmark", ID: "onepage-office.perf.stress"})
	var runErr error
	app.OnReady(func() {
		ready := make(chan struct{})
		r, surface, err := uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{Title: "GoOffice stress benchmark", Kind: tango.KindPanel,
				Width: 1400, Height: 900, Centered: true, Appearance: tango.Appearance{TitleBar: tango.TitleBarNone}},
			Flavor: NewTangoTheme, OnFirstPresent: func(uihost.FirstPresent) { close(ready) },
		}, func(c *ui.Context) {
			page(c)
			if finish := p.afterFrame; finish != nil {
				p.afterFrame = nil
				// The Windows canvas presents synchronously. The posted
				// callback runs once Tango returns to the desktop event loop.
				app.Post(finish)
			}
		}, ui.RunnerOptions{NoAnimations: true})
		if err != nil {
			runErr = err
			app.Quit()
			return
		}
		p.r = r
		p.shell.BindRunner(r)
		r.EnableAccessibility(true)
		onUI := func(fn func() error) error {
			done := make(chan error, 1)
			app.Post(func() {
				if surface.IsFocused() {
					done <- errors.New("benchmark window took focus")
					return
				}
				err := fn()
				if renderer := uihost.Renderer(r); renderer != "gpu" && err == nil {
					err = fmt.Errorf("Windows renderer is %q, want D3D11", renderer)
				}
				done <- err
			})
			select {
			case err := <-done:
				return err
			case <-time.After(8 * time.Second):
				return errors.New("Windows UI thread did not process the posted callback")
			}
		}
		go func() {
			var err error
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				err = errors.New("Windows canvas did not submit its first frame")
			}
			if err == nil {
				fmt.Fprintln(os.Stderr, "native panel ready")
				err = p.measure(path, onUI)
			}
			app.Post(func() { runErr = err; app.Quit() })
		}()
	})
	return errors.Join(app.Run(), runErr)
}

func (p *nativeStress) emit(metric string, values ...time.Duration) {
	p.rows = append(p.rows, perfmeasure.Row{Case: p.name, Metric: metric, Time: perfmeasure.Summarize(values), Detail: p.mode})
}

func (p *nativeStress) measure(path string, onUI func(func() error) error) error {
	var first, dispatchStart time.Time
	var dispatch, openDraw time.Duration
	if err := onUI(func() error {
		dispatchStart = time.Now()
		p.shell.OpenPaths([]string{path})
		dispatch = time.Since(dispatchStart)
		return nil
	}); err != nil {
		return err
	}
	for deadline := time.Now().Add(45 * time.Second); ; {
		frame, err := p.frame(onUI, func() error { return nil })
		if err != nil {
			return err
		}
		if frame.content && first.IsZero() {
			first, openDraw = frame.ended, frame.draw
		}
		if !first.IsZero() && frame.editable {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("document never became ready: %s", path)
		}
		time.Sleep(time.Millisecond)
	}
	p.emit("open.first_view", first.Sub(dispatchStart))
	p.emit("open.dispatch", dispatch)
	p.emit("open.shell_draw", openDraw)
	fmt.Fprintln(os.Stderr, "document ready")
	time.Sleep(time.Second)
	idleStart := time.Now()
	before, err := perfmeasure.ReadProcess()
	if err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	after, err := perfmeasure.ReadProcess()
	if err != nil {
		return err
	}
	p.rows = append(p.rows, perfmeasure.Row{Case: p.name, Metric: "idle", MemoryMiB: after.MiB(),
		CPUPercent: 100 * float64(after.CPU-before.CPU) / float64(time.Since(idleStart)), Detail: after.MemoryMetric})
	return p.interactions(onUI)
}

func (p *nativeStress) interactions(onUI func(func() error) error) error {
	var k kind.Kind
	var zoom int
	if err := onUI(func() error {
		tab := p.shell.ws.Active()
		k, zoom = tab.Kind, tab.Zoom
		return nil
	}); err != nil {
		return err
	}
	at, scrollAt := geom.Pt(680, 500), geom.Pt(680, 500)
	if k == kind.PPT {
		scrollAt = geom.Pt(100, 480)
	}
	if err := p.interaction(onUI, "scroll", 100, func(i int) input.Event {
		delta := float32(115)
		if (i/5)%2 != 0 {
			delta = -delta
		}
		return input.Scroll{Pos: scrollAt, DY: delta}
	}); err != nil {
		return err
	}
	if err := p.interaction(onUI, "zoom", 20, func(i int) input.Event {
		delta := float32(-60)
		if i%2 != 0 {
			delta = -delta
		}
		return input.Scroll{Pos: at, DY: delta, Mods: input.ModCtrl}
	}); err != nil {
		return err
	}
	if err := onUI(func() error {
		if actual := p.shell.ws.Active().Zoom; actual != zoom {
			return fmt.Errorf("zoom ended at %d, want %d", actual, zoom)
		}
		return nil
	}); err != nil {
		return err
	}
	if k == kind.PDF {
		return nil
	}
	if _, err := p.frame(onUI, func() error { return p.focusEditor(k) }); err != nil {
		return fmt.Errorf("focus editor: %w", err)
	}
	if k == kind.XLS {
		if _, err := p.frame(onUI, func() error {
			p.r.HandleEvent(input.TextInput{Text: "a"})
			return nil
		}); err != nil {
			return fmt.Errorf("begin worksheet edit: %w", err)
		}
	}
	if err := p.interaction(onUI, "typing", 30, func(int) input.Event { return input.TextInput{Text: "字"} }); err != nil {
		return err
	}
	return onUI(func() error {
		if k == kind.XLS {
			x := p.shell.activeXLS()
			if x.edit == nil || !strings.Contains(x.edit.activeEditor().Snapshot().String(), "字") {
				return errors.New("typing did not update the worksheet cell editor")
			}
			return nil
		}
		if !p.shell.ws.Active().Dirty {
			return errors.New("typing did not modify the document")
		}
		return nil
	})
}

func (p *nativeStress) interaction(onUI func(func() error) error, metric string, count int, event func(int) input.Event) error {
	var frames, draws []time.Duration
	for i := range count {
		start := time.Now()
		frame, err := p.frame(onUI, func() error {
			p.r.HandleEvent(event(i))
			return nil
		})
		if err != nil {
			return fmt.Errorf("%s sample %d: %w", metric, i+1, err)
		}
		frames, draws = append(frames, frame.elapsed), append(draws, frame.draw)
		time.Sleep(max(0, time.Second/60-time.Since(start)))
	}
	p.emit(metric+".frame", frames...)
	p.emit(metric+".shell_draw", draws...)
	fmt.Fprintln(os.Stderr, metric, "complete")
	return nil
}

type nativeStressFrame struct {
	ended             time.Time
	elapsed, draw     time.Duration
	content, editable bool
}

func (p *nativeStress) frame(onUI func(func() error) error, action func() error) (nativeStressFrame, error) {
	result := make(chan nativeStressFrame, 1)
	if err := onUI(func() error {
		started := time.Now()
		p.draw = 0
		finish := func() {
			v := p.shell.activeDocument()
			ended := time.Now()
			result <- nativeStressFrame{ended, ended.Sub(started), p.draw, p.content, v == nil || v.editor != nil}
		}
		if err := action(); err != nil {
			return err
		}
		if p.mode == "gpu" {
			p.afterFrame = finish
			p.r.Invalidate()
		} else {
			if err := p.r.Frame(); err != nil {
				return err
			}
			finish()
		}
		return nil
	}); err != nil {
		return nativeStressFrame{}, err
	}
	select {
	case frame := <-result:
		return frame, nil
	case <-time.After(5 * time.Second):
		return nativeStressFrame{}, errors.New("host frame did not complete")
	}
}

func (p *nativeStress) focusEditor(k kind.Kind) error {
	switch k {
	case kind.DOC, kind.XLS:
		tree := p.r.AccessibilityTree()
		var n *a11y.Node
		if k == kind.DOC {
			n = tree.Find(a11y.RoleTextbox, i18n.T("word.documentEditingArea"))
		} else {
			n = tree.Find(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
		}
		if n == nil {
			return errors.New("editor not present")
		}
		at := geom.Pt(n.Bounds.X+80, n.Bounds.Y+60)
		if k == kind.DOC {
			at = geom.Pt(480, 300)
		}
		for _, phase := range []input.PointerKind{input.Move, input.Press, input.Release} {
			p.r.HandleEvent(input.Pointer{Kind: phase, Pos: at, Button: input.ButtonLeft})
		}
	case kind.PPT:
		v := p.shell.activePPT()
		for i, slide := range v.p.Slides {
			for _, shape := range slide.Shapes {
				if text, ok := shape.(*pptx.SpShape); ok && text.Text != nil {
					v.goTo(i, false)
					if v.startText(text.ID, slideview.Point{}, false) {
						p.focusSlide = true
						return nil
					}
				}
			}
		}
		return errors.New("presentation has no editable text shape")
	}
	return nil
}
