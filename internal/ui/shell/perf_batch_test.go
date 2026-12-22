package shell

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/slideview"
)

var (
	perfCorpus = flag.String("perf-corpus", "", "corpus root with docx, xlsx, pptx and pdf subdirectories")
	perfOutput = flag.String("perf-output", "", "performance artifact directory (defaults to XTEST_ARTIFACT_DIR)")
	perfOpens  = flag.Int("perf-opens", 7, "opens per corpus case")
	perfFrames = flag.Int("perf-frames", 100, "scroll frames per corpus case")
	perfProbe  = flag.Bool("perf-probe", false, "replay display lists and measure PDF bitmap readiness")
	perfStress = flag.String("perf-stress", "", "directory from cmd/perffixtures")
	perfFormat = flag.String("perf-format", "", "measure one format instead of all formats")
)

type perfSample struct {
	size int64
	path string
}

func selectPerfSamples(dir, ext string) ([]perfSample, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var samples []perfSample
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), "."+ext) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		samples = append(samples, perfSample{info.Size(), filepath.Join(dir, e.Name())})
	}
	if len(samples) < 2 {
		return nil, fmt.Errorf("%s has fewer than two %s files", dir, ext)
	}
	slices.SortFunc(samples, func(a, b perfSample) int {
		if a.size < b.size {
			return -1
		}
		if a.size > b.size {
			return 1
		}
		return strings.Compare(a.path, b.path)
	})
	return []perfSample{samples[(len(samples)-1)/2], samples[len(samples)-1]}, nil
}

func TestPerfBatch(t *testing.T) {
	if *perfCorpus == "" && *perfStress == "" {
		t.Skip("set -perf-corpus or -perf-stress to run the offscreen suite")
	}
	if *perfOpens < 1 || *perfFrames < 1 {
		t.Fatal("sample counts must be positive")
	}
	out := *perfOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if out == "" {
		t.Fatal("set -perf-output or XTEST_ARTIFACT_DIR")
	}
	var rows []perfmeasure.Row
	t.Cleanup(func() {
		if err := perfmeasure.Write(out, "offscreen", rows); err != nil {
			t.Error(err)
		}
	})
	for _, ext := range []string{"docx", "xlsx", "pptx", "pdf"} {
		if *perfFormat != "" && *perfFormat != ext {
			continue
		}
		cases := []string{"median", "largest"}
		var samples []perfSample
		if *perfCorpus != "" {
			var err error
			samples, err = selectPerfSamples(filepath.Join(*perfCorpus, ext), ext)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			cases = nil
		}
		if *perfStress != "" {
			names := map[string]string{"docx": "200-pages.docx", "xlsx": "100000-rows.xlsx", "pptx": "100-slides.pptx", "pdf": "500-pages.pdf"}
			filename := filepath.Join(*perfStress, names[ext])
			info, err := os.Stat(filename)
			if err != nil {
				t.Fatal(err)
			}
			samples = append(samples, perfSample{info.Size(), filename})
			cases = append(cases, "stress")
		}
		for i, sample := range samples {
			name := ext + "/" + cases[i]
			t.Run(name, func(t *testing.T) {
				session := perfRun{t: t, name: name, output: out, rows: &rows}
				t.Cleanup(session.close)
				session.measure(sample)
			})
		}
	}
}

// The offscreen Driver has no UI poster. Runner.Post therefore runs inline
// on a worker, which can make an old frame look ready after it was drawn.
// Keep each shell's callbacks on the driver goroutine, between frames.
type perfPosts struct {
	mu      sync.Mutex
	pending []func()
}

func (q *perfPosts) enqueue(fn func()) {
	q.mu.Lock()
	q.pending = append(q.pending, fn)
	q.mu.Unlock()
}

func (q *perfPosts) drain(post func(func())) {
	q.mu.Lock()
	batch := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, fn := range batch {
		post(fn)
	}
}

func TestPerfPostsDeferWorkUntilNextFrame(t *testing.T) {
	var q perfPosts
	run := func(fn func()) { fn() }
	var got []int
	q.enqueue(func() {
		got = append(got, 1)
		q.enqueue(func() { got = append(got, 3) })
	})
	q.enqueue(func() { got = append(got, 2) })
	q.drain(run)
	if !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("first frame %v", got)
	}
	q.drain(run)
	if !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("second frame %v", got)
	}
}

type perfRun struct {
	posts      *perfPosts
	post       func(func())
	t          *testing.T
	name       string
	output     string
	rows       *[]perfmeasure.Row
	s          *Shell
	driver     *ui.Driver
	build      time.Duration
	focusSlide bool
	phaseMu    sync.Mutex
	phases     map[string][]time.Duration
}

func (p *perfRun) trace(phase string, elapsed time.Duration) {
	p.phaseMu.Lock()
	defer p.phaseMu.Unlock()
	p.phases[phase] = append(p.phases[phase], elapsed)
}

func (p *perfRun) addPhases(group string) {
	p.phaseMu.Lock()
	defer p.phaseMu.Unlock()
	names := make([]string, 0, len(p.phases))
	for name := range p.phases {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		p.add(group+"."+name, p.phases[name], "wall-clock probe")
	}
	clear(p.phases)
}

func (p *perfRun) add(metric string, samples []time.Duration, detail string) {
	*p.rows = append(*p.rows, perfmeasure.Row{Case: p.name, Metric: metric, Time: perfmeasure.Summarize(samples), Detail: detail})
}

func (p *perfRun) measure(sample perfSample) {
	path, err := filepath.Abs(sample.path)
	if err != nil {
		p.t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		p.t.Fatal(err)
	}
	p.add("fixture", nil, fmt.Sprintf("%s, %d bytes, sha256 %x", filepath.Base(path), sample.size, sha256.Sum256(data)))
	data = nil

	var first, dispatch, contentFrame, build []time.Duration
	for i := 0; i < *perfOpens; i++ {
		p.start()
		now := time.Now()
		p.s.OpenPaths([]string{path})
		dispatch = append(dispatch, time.Since(now))
		frame, shell := p.waitFirst(path)
		first = append(first, time.Since(now))
		contentFrame = append(contentFrame, frame)
		build = append(build, shell)
		if i+1 < *perfOpens {
			p.waitEditable(path)
			p.close()
		}
	}
	p.add("open.first_view", first, "fresh shell per open, process and font caches shared")
	p.add("open.dispatch", dispatch, "synchronous OpenPaths wall time")
	p.add("open.present_frame", contentFrame, "first content frame wall time")
	p.add("open.shell_draw", build, "Shell.Draw during first content frame")
	p.addPhases("open")
	p.waitEditable(path)
	runtime.GC()
	current, err := perfmeasure.ReadProcess()
	if err != nil {
		p.t.Fatal(err)
	}
	*p.rows = append(*p.rows, perfmeasure.Row{Case: p.name, Metric: "open.process_memory", MemoryMiB: current.MiB(), Detail: current.MemoryMetric + " after GC, shared process"})
	p.memory("open")
	if *perfProbe && (p.s.activePDF() != nil || p.s.activeXLS() != nil) {
		p.writeHeap()
	}
	if *perfFonts {
		faces := make(map[*text.Face]bool)
		for _, op := range p.driver.Runner().List().Ops {
			if drawn, ok := op.(paint.Text); ok {
				addFontFaces(faces, drawn.Glyphs)
			}
		}
		p.t.Logf("rendered font faces %s", formatFontFaces(faces))
	}
	p.interactions()
	p.memory("post_interaction")
	p.addPhases("interaction")
	p.close()
}

func (p *perfRun) writeHeap() {
	if err := os.MkdirAll(p.output, 0755); err != nil {
		p.t.Fatal(err)
	}
	name := strings.ReplaceAll(p.name, "/", "-") + "-open.heap"
	f, err := os.Create(filepath.Join(p.output, name))
	if err != nil {
		p.t.Fatal(err)
	}
	err = pprof.WriteHeapProfile(f)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		p.t.Fatalf("write heap profile: %v, close: %v", err, closeErr)
	}
}

func (p *perfRun) memory(group string) {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	add := func(metric string, bytes uint64) {
		*p.rows = append(*p.rows, perfmeasure.Row{Case: p.name, Metric: group + "." + metric, MemoryMiB: float64(bytes) / (1 << 20)})
	}
	add("go_heap_live", stats.HeapAlloc)
	add("go_heap_mapped", stats.HeapSys-stats.HeapReleased)
	if p.s.pdf.images != nil {
		add("pdf_view_bitmap_cache", uint64(p.s.pdf.images.Bytes()))
	}
}

func (p *perfRun) start() {
	prev := p.s
	if prev != nil {
		p.t.Fatal("previous benchmark shell still open")
	}
	settings, warnings := store.Open(p.t.TempDir())
	if len(warnings) != 0 {
		p.t.Fatal(warnings)
	}
	reg := command.New()
	st := New(reg, workspace.New(), settings)
	st.BindPDFCacheWorker(func(dir string) error { return runPerfPDFWorker(p.t.Context(), dir) })
	if *perfProbe {
		if p.phases == nil {
			p.phases = make(map[string][]time.Duration)
		}
		st.pdf.observe = p.trace
		st.frameObserve = p.trace
	}
	RegisterCommands(reg, st)
	p.s = st
	p.driver = ui.NewDriver(func(c *ui.Context) {
		start := time.Now()
		st.Draw(c)
		p.build += time.Since(start)
		if p.focusSlide {
			if v := st.activePPT(); v != nil {
				c.SetFocus(v.focus)
			}
			p.focusSlide = false
		}
	}, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true, Theme: NewTangoTheme(false, nil)})
	st.BindRunner(p.driver.Runner())
	p.posts = new(perfPosts)
	p.post = st.pdf.post
	st.pdf.post = p.posts.enqueue
	p.driver.Settle()
}

func (p *perfRun) close() {
	if p.s == nil {
		return
	}
	for _, tab := range p.s.ws.Docs() {
		p.s.releaseXLS(tab)
	}
	p.s.ClosePDFs()
	p.driver.Runner().Close()
	p.s = nil
}

func (p *perfRun) waitFirst(path string) (time.Duration, time.Duration) {
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		before := p.driver.Presented()
		start := time.Now()
		p.build = 0
		p.posts.drain(p.post)
		p.driver.Frame()
		elapsed := time.Since(start)
		tab := p.s.ws.Active()
		if p.driver.Presented() > before && tab.Path == path && tab.Payload != nil {
			if v := p.s.activePDF(); v == nil || p.s.pdfImage(v, 0) != nil {
				return elapsed, p.build
			}
		}
		time.Sleep(time.Millisecond)
	}
	p.close()
	p.t.Fatalf("timed out waiting for the first presented view of %s", path)
	return 0, 0
}

func (p *perfRun) waitEditable(path string) {
	deadline := time.Now().Add(45 * time.Second)
	for v := p.s.activeDocument(); v != nil && v.editor == nil; v = p.s.activeDocument() {
		if time.Now().After(deadline) {
			p.t.Fatalf("timed out waiting to edit %s", path)
		}
		time.Sleep(time.Millisecond)
		p.posts.drain(p.post)
		p.driver.Frame()
	}
}

func (p *perfRun) interactions() {
	d := p.driver
	tab := p.s.ws.Active()
	at := geom.Pt(680, 500)
	scrollAt := at
	if tab.Kind == kind.PPT {
		scrollAt = geom.Pt(100, 480)
	}
	var before, after runtime.MemStats
	frames := make([]time.Duration, *perfFrames)
	if *perfProbe {
		p.addPhases("settle")
	}
	draws := make([]time.Duration, *perfFrames)
	runtime.ReadMemStats(&before)
	for i := range frames {
		p.posts.drain(p.post)
		d.Advance(time.Second / 60)
		delta := float32(115)
		if (i/5)%2 != 0 {
			delta = -delta
		}
		start := time.Now()
		d.Inject(input.Scroll{Pos: scrollAt, DY: delta})
		p.build = 0
		d.Frame()
		frames[i], draws[i] = time.Since(start), p.build
	}
	runtime.ReadMemStats(&after)
	*p.rows = append(*p.rows, perfmeasure.Row{Case: p.name, Metric: "scroll.frame", Time: perfmeasure.Summarize(frames), Allocs: float64(after.Mallocs-before.Mallocs) / float64(len(frames)), Detail: "event and one CPU-rendered frame, including background allocations"})
	p.add("scroll.shell_draw", draws, "Shell.Draw wall time within scroll frame")
	if *perfProbe {
		p.addPhases("scroll")
		p.replay()
		if v := p.s.activePDF(); v != nil {
			p.pdfZoomReady(v, at)
		}
	}

	initialZoom := tab.Zoom
	p.repeat("zoom.ctrl_wheel", 20, func(i int) {
		delta := float32(-60)
		if i%2 != 0 {
			delta = 60
		}
		d.Inject(input.Scroll{Pos: at, DY: delta, Mods: input.ModCtrl})
		d.Frame()
	})
	if tab.Zoom != initialZoom {
		p.t.Errorf("zoom ended at %d, expected %d", tab.Zoom, initialZoom)
	}

	p.repeat("tab.switch", 20, func(_ int) { d.Key(input.KeyTab, input.ModCtrl) })
	if p.s.ws.Active() != tab {
		p.t.Fatal("document tab switch did not return to the source tab")
	}

	tabs := p.s.wordTabs(tab)
	if len(tabs) > 1 {
		first, second := tabs[0], tabs[1]
		a := p.target(a11y.RoleTab, i18n.T(first.Name))
		b := p.target(a11y.RoleTab, i18n.T(second.Name))
		times := p.repeat("ribbon.switch", 20, func(i int) {
			if i%2 == 0 {
				d.Click(b)
			} else {
				d.Click(a)
			}
		})
		p.add("ribbon.first_switch", times[:1], "first click to presented frame")
		if tab.RibbonTab != first.Name {
			p.t.Fatal("ribbon switch did not reach its target")
		}
	}
	p.typing(tab.Kind)
	if tab.Kind == kind.DOC {
		p.commonFirstOpen()
	}
}

func (p *perfRun) commonFirstOpen() {
	d, s := p.driver, p.s
	measure := func(metric string, run func()) {
		start := time.Now()
		run()
		p.add(metric, []time.Duration{time.Since(start)}, "first interaction to CPU presentation")
		if *perfProbe {
			p.replayProbe(metric)
		}
	}
	dropdown := p.target(a11y.RoleButton, i18n.T("ribbon.toolbar.select"))
	measure("ui.dropdown.first_open", func() { d.Click(dropdown) })
	p.target(a11y.RoleMenuItem, i18n.T("doc.dropdown.selectAll"))
	d.Key(input.KeyEscape, 0)
	d.Settle()
	measure("ui.settings.first_open", func() {
		if err := s.reg.Run("settings"); err != nil {
			p.t.Fatal(err)
		}
		d.Settle()
	})
	p.target(a11y.RoleDialog, i18n.T("settings.title"))
	about := p.target(a11y.RoleButton, i18n.T("settings.about"))
	measure("ui.about.first_open", func() { d.Click(about) })
	if s.settingsTab != aboutSettingsTab {
		p.t.Fatal("About page did not open")
	}
	license := p.target(a11y.RoleButton, i18n.T("about.view"))
	measure("ui.licenses.first_open", func() { d.Click(license) })
	if !s.about.showLicenses || len(s.about.licenses) == 0 {
		p.t.Fatal("license page did not open")
	}
	s.settingsOpen = false
	d.Settle()
	measure("ui.palette.first_open", func() {
		if err := s.reg.Run("palette"); err != nil {
			p.t.Fatal(err)
		}
		d.Settle()
	})
	p.target(a11y.RoleTextbox, i18n.T("palette.findACommandOrFile"))
}

func (p *perfRun) replay() {
	list := *p.driver.Runner().List()
	size, scale := p.driver.Runner().FrameMetrics()
	metrics := []string{"full", "without_images", "without_shadows", "without_text"}
	if p.s.activePPT() != nil {
		metrics = append(metrics, "without_stage_images", "without_thumbnail_images")
	}
	for _, metric := range metrics {
		frame := paint.List{Ops: make([]paint.Op, 0, len(list.Ops))}
		for _, op := range list.Ops {
			switch op := op.(type) {
			case paint.Image:
				// The 1400 px stress viewport has a 150 px thumbnail strip
				// and a large stage picture. This probe is for that fixture.
				large := op.Rect.W > 200
				if metric == "without_images" || metric == "without_stage_images" && large ||
					metric == "without_thumbnail_images" && !large {
					continue
				}
			case paint.ShadowRect:
				if metric == "without_shadows" {
					continue
				}
			case paint.Text:
				if metric == "without_text" {
					continue
				}
			}
			frame.Ops = append(frame.Ops, op)
		}
		cpu := paint.NewCPU()
		if err := cpu.Render(&frame, size, scale); err != nil {
			p.t.Fatal(err)
		}
		p.repeat("replay."+metric, 12, func(_ int) {
			if err := cpu.Render(&frame, size, scale); err != nil {
				p.t.Fatal(err)
			}
		})
	}
}

func (p *perfRun) pdfZoomReady(v *pdfDocument, at geom.Point) {
	d := p.driver
	p.repeat("zoom.pdf_exact_bitmap", 6, func(_ int) {
		d.Inject(input.Scroll{Pos: at, DY: -60, Mods: input.ModCtrl})
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			p.posts.drain(p.post)
			d.Frame()
			for _, key := range v.renderer.lastKeys {
				if key.Page == v.Current && v.renderer.previous[key.Page] == key {
					return
				}
			}
			time.Sleep(time.Millisecond)
		}
		p.t.Fatal("exact bitmap after zoom did not arrive")
	})
	for range 6 {
		d.Inject(input.Scroll{Pos: at, DY: 60, Mods: input.ModCtrl})
		p.posts.drain(p.post)
		d.Frame()
	}
}

func (p *perfRun) target(role a11y.Role, name string) geom.Point {
	n, ok := p.driver.A11yFind(role, name)
	if !ok {
		p.t.Fatalf("missing %v %q", role, name)
	}
	return center(n.Bounds)
}

func (p *perfRun) repeat(metric string, n int, action func(int)) []time.Duration {
	times := make([]time.Duration, n)
	for i := range times {
		p.posts.drain(p.post)
		p.driver.Advance(time.Second / 30)
		start := time.Now()
		action(i)
		times[i] = time.Since(start)
	}
	p.add(metric, times, "input dispatch to CPU presentation")
	return times
}

func (p *perfRun) typing(k kind.Kind) {
	d := p.driver
	switch k {
	case kind.DOC:
		d.Click(p.target(a11y.RoleTextbox, i18n.T("word.documentEditingArea")))
		if on, _ := d.TextInputActive(); !on {
			d.Click(geom.Pt(480, 300))
		}
	case kind.XLS:
		n, ok := d.A11yFind(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
		if !ok {
			p.t.Fatal("worksheet grid not presented")
		}
		d.Click(geom.Pt(n.Bounds.X+80, n.Bounds.Y+60))
		d.Type("a")
	case kind.PPT:
		v := p.s.activePPT()
		for _, slide := range v.p.Slides {
			found := false
			for _, shape := range slide.Shapes {
				if text, ok := shape.(*pptx.SpShape); ok && text.Text != nil {
					v.goTo(slices.Index(v.p.Slides, slide), false)
					found = v.startText(text.ID, slideview.Point{}, false)
					if found {
						break
					}
				}
			}
			if found {
				break
			}
		}
		if v.edit == nil {
			p.add("input.unavailable", nil, "fixture has no editable text shape")
			return
		}
		p.focusSlide = true
		p.s.changed()
		d.Frame()
	default:
		return
	}
	if on, _ := d.TextInputActive(); !on {
		p.t.Fatalf("%s did not activate text input", k.Label())
	}
	if *perfProbe {
		p.addPhases("before_input")
	}
	var builds, other []time.Duration
	frames := 0
	p.repeat("input.type", 30, func(_ int) {
		p.build = 0
		start, before := time.Now(), d.Presented()
		d.Type("字")
		builds = append(builds, p.build)
		other = append(other, time.Since(start)-p.build)
		frames += d.Presented() - before
	})
	if *perfProbe {
		p.add("input.shell_draw", builds, fmt.Sprintf("%d presented frames over 30 input events", frames))
		p.add("input.outside_shell_draw", other, "event dispatch, layout, painting, accessibility and CPU raster")
		p.addPhases("input")
		if k == kind.DOC {
			p.replayProbe("input")
		}
	}
	if v := p.s.activeDocument(); v != nil && *perfProbe {
		p.repeat("input.editor_only", 30, func(_ int) { v.editor.Type("字", d.Now()) })
	}
}

func (p *perfRun) replayProbe(group string) {
	r := p.driver.Runner()
	size, scale := r.FrameMetrics()
	for _, variant := range []string{"full", "no_shadows", "no_text", "square_clips"} {
		frame := *r.List()
		frame.Ops = make([]paint.Op, 0, len(frame.Ops))
		for _, op := range r.List().Ops {
			switch v := op.(type) {
			case paint.ShadowRect:
				if variant == "no_shadows" {
					continue
				}
			case paint.Text:
				if variant == "no_text" {
					continue
				}
			case paint.PushClip:
				if variant == "square_clips" {
					v.Radii = geom.Rad(0)
					op = v
				}
			}
			frame.Ops = append(frame.Ops, op)
		}
		cpu := paint.NewCPU()
		first := time.Now()
		if err := cpu.Render(&frame, size, scale); err != nil {
			p.t.Fatal(err)
		}
		p.add(group+".replay.cold."+variant, []time.Duration{time.Since(first)}, "new CPU renderer; subtractions are diagnostic")
		p.repeat(group+".replay.warm."+variant, 6, func(_ int) {
			if err := cpu.Render(&frame, size, scale); err != nil {
				p.t.Fatal(err)
			}
		})
	}
	if group == "input" {
		for _, region := range []struct {
			name        string
			top, bottom int
		}{
			{"top", 0, 170},
			{"body", 170, int(size.H) - 30},
			{"status", int(size.H) - 30, int(size.H)},
		} {
			cpu := paint.NewCPU()
			pixels := image.Rect(0, int(float32(region.top)*scale),
				int(size.W*scale), int(float32(region.bottom)*scale))
			img := cpu.RenderRegion(r.List().Ops, pixels, scale)
			p.repeat("input.region."+region.name, 6, func(_ int) {
				cpu.BeginFrame(scale)
				img = cpu.RenderRegionInto(img, r.List().Ops, pixels, scale)
			})
		}
	}
}
