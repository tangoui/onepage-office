package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/text"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/shell"
)

var suiteFixtures = flag.String("perf-startup-fixtures", "", "ordinary and stress documents for native launch")
var suiteBaseline = flag.String("perf-startup-baseline", "", "baseline test executable for A/B measurements")
var suiteCandidate = flag.String("perf-startup-candidate", "", "candidate executable built with the baseline Go toolchain")
var suitePairs = flag.Int("perf-startup-pairs", 1, "number of alternating launch pairs")
var suiteHomeOnly = flag.Bool("perf-startup-home-only", false, "measure only homepage and chrome")
var suiteOrdinary = flag.Bool("perf-startup-ordinary", false, "measure homepage and ordinary Word/Excel")
var suiteInit = flag.Bool("perf-startup-inittrace", false, "collect Go package initialization clocks")
var suiteCopies = flag.Bool("perf-startup-copies", false, "compare new copy and repeated launch of identical executable")
var suiteFontProbe = flag.Bool("perf-startup-font-probe", false, "diagnose system font lookup and initial shaping before first draw")
var suiteLegacy = flag.String("perf-startup-legacy", "", "pre-batch-seven executable for the Windows review")

const suiteMarker = "ONEPAGE_STARTUP_SAMPLE "

type launchResult struct {
	Entry, Presented, Content time.Time
	Renderer                  string
	Phases                    map[string]time.Duration
	HeapBytes                 uint64
	Process                   perfmeasure.Process
}

func TestPerfWindowsStartupReview(t *testing.T) {
	if runtime.GOOS != "windows" || *suiteLegacy == "" || *suiteCandidate == "" || *suiteBaseline == "" {
		t.Skip("requires three same-toolchain Windows executables")
	}
	out := *nativeOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if out == "" {
		t.Fatal("set -perf-native-output or XTEST_ARTIFACT_DIR")
	}
	legacy, baseline, candidate := *suiteLegacy, *suiteBaseline, *suiteCandidate
	for _, run := range []struct {
		name, a, b                  string
		rounds                      int
		ordinary, initTrace, copies bool
	}{
		{"ordinary", legacy, baseline, *suitePairs, true, false, false},
		{"startup", baseline, candidate, *suitePairs, false, false, false},
		{"diagnostic", baseline, candidate, 1, false, true, false},
		{"copies", "", candidate, *suitePairs, false, false, true},
	} {
		t.Run(run.name, func(t *testing.T) {
			*nativeOutput = filepath.Join(out, run.name)
			*suiteBaseline, *suiteCandidate, *suitePairs = run.a, run.b, run.rounds
			*suiteOrdinary, *suiteHomeOnly = run.ordinary, !run.ordinary
			*suiteInit, *suiteFontProbe, *suiteCopies = run.initTrace, run.initTrace, run.copies
			TestPerfStartupSuite(t)
		})
	}
}

func TestPerfStartupSuite(t *testing.T) {
	if *suiteFixtures == "" {
		t.Skip("set -perf-startup-fixtures")
	}
	dir, err := filepath.Abs(*suiteFixtures)
	if err != nil {
		t.Fatal(err)
	}
	out := *nativeOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if out == "" {
		t.Fatal("set -perf-native-output or XTEST_ARTIFACT_DIR")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if *suiteCandidate != "" {
		binary = *suiteCandidate
	}
	env := os.Environ()
	if *suiteInit {
		env = append(env, "GODEBUG=inittrace=1")
	}
	if *suiteFontProbe {
		env = append(env, "ONEPAGE_STARTUP_FONT_PROBE=1")
	}
	if runtime.GOOS == "linux" && os.Getenv("ONEPAGE_PERF_PRIVATE_DISPLAY") != "1" {
		env = append(env, "DISPLAY="+perfDisplay(t), "GDK_BACKEND=x11", "WAYLAND_DISPLAY=")
	}
	cases := []string{"", "ordinary.docx", "ordinary.xlsx", "ordinary.pptx", "ordinary.pdf",
		"200-pages.docx", "100000-rows.xlsx", "100-slides.pptx", "500-pages.pdf"}
	if *suiteHomeOnly {
		cases = cases[:1]
	} else if *suiteOrdinary {
		cases = cases[:3]
	}
	if *suiteCopies {
		cases = cases[:1]
	}
	var rows []perfmeasure.Row
	t.Cleanup(func() {
		if err := perfmeasure.Write(out, "startup-suite", rows); err != nil {
			t.Error(err)
		}
	})
	for round := 1; round <= *suitePairs; round++ {
		for _, name := range cases {
			versions := []struct{ label, path string }{{"A", *suiteBaseline}, {"B", binary}}
			if round%2 == 0 {
				versions[0], versions[1] = versions[1], versions[0]
			}
			if *suiteCopies {
				copied := filepath.Join(t.TempDir(), filepath.Base(binary))
				src, err := os.Open(binary)
				if err != nil {
					t.Fatal(err)
				}
				dest, err := os.OpenFile(copied, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
				if err == nil {
					_, err = io.Copy(dest, src)
					if closeErr := dest.Close(); err == nil {
						err = closeErr
					}
				}
				_ = src.Close()
				if err != nil {
					t.Fatal(err)
				}
				versions = []struct{ label, path string }{{"copy", copied}, {"repeat", copied}}
			}
			for _, version := range versions {
				if version.path == "" {
					continue
				}
				path := ""
				if name != "" {
					path = filepath.Join(dir, name)
				}
				result, start := measureNativeLaunch(t, version.path, path, env)
				caseName := fmt.Sprintf("%s/%d/%s", version.label, round, name)
				if name == "" {
					caseName += "home"
				}
				metric := func(label string, d time.Duration) {
					rows = append(rows, perfmeasure.Row{Case: caseName, Metric: label, Time: perfmeasure.Summarize([]time.Duration{d}), Detail: result.Renderer})
				}
				metric("process_to_entry", result.Entry.Sub(start))
				metric("process_to_first_present", result.Presented.Sub(start))
				metric("process_to_content", result.Content.Sub(start))
				for phase, d := range result.Phases {
					metric(phase, d)
				}
				rows = append(rows, perfmeasure.Row{Case: caseName, Metric: "content_heap", MemoryMiB: float64(result.HeapBytes) / (1 << 20)})
				rows = append(rows, perfmeasure.Row{Case: caseName, Metric: "content_resident", MemoryMiB: result.Process.MiB(), Detail: result.Process.MemoryMetric})
				t.Logf("%s content %.2f ms, renderer %s", caseName, float64(result.Content.Sub(start))/float64(time.Millisecond), result.Renderer)
			}
		}
	}
}

func measureNativeLaunch(t *testing.T, binary, path string, env []string) (launchResult, time.Time) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var args []string
	if path != "" {
		args = append(args, path)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(env, "ONEPAGE_STARTUP_SAMPLE=1", "ONEPAGE_STARTUP_PATH="+path,
		"ONEPAGE_DATA_DIR="+t.TempDir(), "TANGO_LAUNCH_BACKGROUND=1", "ONEPAGE_PARITY_CAPTURE=0")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	start := time.Now()
	err := cmd.Start()
	startWall := time.Since(start)
	if err == nil {
		err = cmd.Wait()
	}
	data := output.String()
	if err != nil {
		t.Fatalf("%s launch: %v (%v)\n%s", filepath.Base(path), err, ctx.Err(), data)
	}
	for _, line := range strings.Split(data, "\n") {
		if value, ok := strings.CutPrefix(line, suiteMarker); ok {
			var r launchResult
			if err := json.Unmarshal([]byte(value), &r); err != nil {
				t.Fatal(err)
			}
			r.Phases["process_start_call"] = startWall
			for _, packageLine := range strings.Split(data, "\n") {
				fields := strings.Fields(packageLine)
				if len(fields) < 6 || fields[0] != "init" {
					continue
				}
				begin, beginErr := strconv.ParseFloat(strings.TrimPrefix(fields[2], "@"), 64)
				clock, clockErr := strconv.ParseFloat(fields[4], 64)
				if beginErr == nil && clockErr == nil {
					duration := time.Duration(clock * float64(time.Millisecond))
					if duration >= 100*time.Microsecond {
						r.Phases["init."+fields[1]] = duration
					}
					r.Phases["runtime_to_last_init"] = max(r.Phases["runtime_to_last_init"], time.Duration((begin+clock)*float64(time.Millisecond)))
				}
			}
			return r, start
		}
	}
	t.Fatalf("missing native launch result\n%s", data)
	return launchResult{}, start
}

func runStartupSample() {
	result := launchResult{Entry: time.Now(), Phases: make(map[string]time.Duration)}
	var mu sync.Mutex
	recording := true
	path := os.Getenv("ONEPAGE_STARTUP_PATH")
	if runtime.GOOS == "windows" {
		startupSurfaceKind = tango.KindPanel
	}
	startupObserve = func(phase string, d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		if !recording {
			return
		}
		if strings.HasSuffix(phase, "_marker") {
			result.Phases[phase] = time.Since(result.Entry)
		} else {
			result.Phases[phase] += d
		}
	}
	startupFirstPresent = func(p uihost.FirstPresent) { result.Presented = p.ReturnedAt }
	startupReadyHook = func(app *tango.App, surface *tango.Surface, r *ui.Runner, s *shell.Shell, reg *command.Registry) {
		if os.Getenv("ONEPAGE_STARTUP_FONT_PROBE") == "1" {
			started := time.Now()
			_ = text.Families()
			startupObserve("diagnostic_font_families", time.Since(started))
			started = time.Now()
			text.Shape("GoOffice 文字", text.Style{Size: 13, FontFamily: shell.NewTangoTheme(false, nil).FontFamily}, text.Options{NoWrap: true})
			startupObserve("diagnostic_first_shape", time.Since(started))
		}
		// A background window can be occluded. Drive its actual native runner
		// when its platform display link does not request a frame.
		go func() {
			tick := time.NewTicker(12 * time.Millisecond)
			defer tick.Stop()
			for range tick.C {
				done := make(chan bool, 1)
				app.Post(func() {
					privateX11 := runtime.GOOS == "linux" && os.Getenv("ONEPAGE_PERF_PRIVATE_DISPLAY") == "1"
					if !privateX11 && surface.IsFocused() {
						fmt.Fprintln(os.Stderr, "benchmark window took focus")
						os.Exit(1)
					}
					if path != "" || result.Presented.IsZero() {
						if err := r.Frame(); err != nil {
							fmt.Fprintln(os.Stderr, err)
							os.Exit(1)
						}
					}
					if result.Presented.IsZero() || !s.StartupContentReady(path) {
						done <- false
						return
					}
					result.Content = time.Now()
					if path == "" {
						// Startup draws the home page with its hit targets in the
						// first frame. The polling delay is outside that frame.
						result.Content = result.Presented
					}
					result.Renderer = uihost.Renderer(r)
					mu.Lock()
					recording = false
					mu.Unlock()
					if path == "" {
						if err := probeNativeChrome(r, reg, result.Phases); err != nil {
							fmt.Fprintln(os.Stderr, err)
							os.Exit(1)
						}
					}
					runtime.GC()
					var mem runtime.MemStats
					runtime.ReadMemStats(&mem)
					result.HeapBytes = mem.HeapAlloc
					result.Process, _ = perfmeasure.ReadProcess()
					mu.Lock()
					jsonResult, err := json.Marshal(result)
					mu.Unlock()
					if err != nil {
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					fmt.Println(suiteMarker + string(jsonResult))
					os.Exit(0)
				})
				if <-done {
					return
				}
			}
		}()
	}
	main()
}

func probeNativeChrome(r *ui.Runner, reg *command.Registry, phases map[string]time.Duration) error {
	r.EnableAccessibility(true)
	if err := r.Frame(); err != nil {
		return err
	}
	measure := func(name string, run func() error) error {
		start := time.Now()
		if err := run(); err != nil {
			return err
		}
		if err := r.Frame(); err != nil {
			return err
		}
		phases[name] = time.Since(start)
		return nil
	}
	click := func(name string) error {
		n := r.AccessibilityTree().Find(a11y.RoleButton, i18n.T(name))
		if n == nil {
			return fmt.Errorf("button %s missing", name)
		}
		at := geom.Pt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
		for _, kind := range []input.PointerKind{input.Move, input.Press, input.Release} {
			r.HandleEvent(input.Pointer{Kind: kind, Pos: at, Button: input.ButtonLeft})
		}
		return nil
	}
	if err := measure("home_palette", func() error { return reg.Run("palette") }); err != nil {
		return err
	}
	if r.AccessibilityTree().Find(a11y.RoleTextbox, i18n.T("palette.findACommandOrFile")) == nil {
		return fmt.Errorf("home command palette did not open")
	}
	r.HandleEvent(input.KeyEvent{Key: input.KeyEscape, Down: true})
	if err := r.Frame(); err != nil {
		return err
	}
	if err := reg.Run("settings"); err != nil {
		return err
	}
	if err := r.Frame(); err != nil {
		return err
	}
	if err := measure("home_about", func() error { return click("settings.about") }); err != nil {
		return err
	}
	if err := measure("home_licenses", func() error { return click("about.view") }); err != nil {
		return err
	}
	if r.AccessibilityTree().Find(a11y.RoleButton, i18n.T("about.backToAbout")) == nil {
		return fmt.Errorf("license list did not open")
	}
	return nil
}
