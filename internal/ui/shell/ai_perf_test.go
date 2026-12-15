package shell

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
)

func TestAIPerfStartupSample(t *testing.T) {
	mode := os.Getenv("ONEPAGE_AI_PERF_CHILD")
	if mode == "" {
		t.Skip("started by TestAIPerfStartup")
	}
	settings, warnings := store.OpenWithPolicy(os.Getenv("ONEPAGE_AI_PERF_DATA"), policy.Rules{DisableAI: mode == "disabled"})
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	registry := command.New()
	s := New(registry, workspace.New(), settings)
	RegisterCommands(registry, s)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900})
	d.Frame()
	ready := time.Now()
	d.Settle()
	time.Sleep(100 * time.Millisecond)
	memory, err := perfmeasure.ReadProcess()
	if err != nil {
		t.Fatal(err)
	}
	record, err := json.Marshal(struct {
		Ready  time.Time
		Memory perfmeasure.Process
	}{ready, memory})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("AI_STARTUP_SAMPLE %s\n", record)
}

func TestAIPerfStartup(t *testing.T) {
	output := os.Getenv("ONEPAGE_AI_PERF_OUTPUT")
	if output == "" {
		t.Skip("set ONEPAGE_AI_PERF_OUTPUT for an alternating cold-process comparison")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	modes := []string{"disabled", "unconfigured", "configured"}
	paths := make(map[string]string)
	for _, mode := range modes {
		dir := t.TempDir()
		settings, warnings := store.Open(dir)
		if len(warnings) != 0 {
			t.Fatal(warnings)
		}
		if err := settings.UpdateAI(func(v *store.AISettings) error {
			if mode == "configured" {
				v.Providers = []ai.Provider{{ID: "perf", Endpoint: "http://localhost:11434/v1", Model: "mock"}}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		paths[mode] = dir
	}
	timing := make(map[string][]time.Duration)
	rss := make(map[string][]float64)
	var rows []perfmeasure.Row
	for run := range 15 {
		order := slices.Clone(modes)
		if run%2 != 0 {
			slices.Reverse(order)
		}
		for _, mode := range order {
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestAIPerfStartupSample$")
			cmd.Env = append(os.Environ(), "ONEPAGE_AI_PERF_CHILD="+mode, "ONEPAGE_AI_PERF_DATA="+paths[mode])
			begin := time.Now()
			data, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s sample %d: %v\n%s", mode, run+1, err, data)
			}
			payload, ok := strings.CutPrefix(strings.SplitN(string(data), "\n", 2)[0], "AI_STARTUP_SAMPLE ")
			if !ok {
				t.Fatalf("missing sample: %s", data)
			}
			var sample struct {
				Ready  time.Time
				Memory perfmeasure.Process
			}
			if err := json.Unmarshal([]byte(payload), &sample); err != nil {
				t.Fatal(err)
			}
			elapsed := sample.Ready.Sub(begin)
			timing[mode] = append(timing[mode], elapsed)
			rss[mode] = append(rss[mode], sample.Memory.MiB())
			rows = append(rows, perfmeasure.Row{
				Case: mode, Metric: fmt.Sprintf("run-%02d", run+1), Time: perfmeasure.Summarize([]time.Duration{elapsed}),
				MemoryMiB: sample.Memory.MiB(), Detail: sample.Memory.MemoryMetric,
			})
		}
	}
	for _, mode := range modes {
		slices.Sort(rss[mode])
		rows = append(rows, perfmeasure.Row{Case: mode, Metric: "startup.first_frame", Time: perfmeasure.Summarize(timing[mode]), MemoryMiB: rss[mode][len(rss[mode])/2]})
	}
	if err := perfmeasure.Write(output, "ai-startup", rows); err != nil {
		t.Fatal(err)
	}
}

func TestAIPerfSidebar(t *testing.T) {
	output := os.Getenv("ONEPAGE_AI_PERF_OUTPUT")
	if output == "" {
		t.Skip("set ONEPAGE_AI_PERF_OUTPUT for streaming metrics")
	}
	markers := make(chan struct{}, 1)
	hold := make(chan string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"字\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case markers <- struct{}{}:
			for {
				select {
				case next := <-hold:
					fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", next)
					w.(http.Flusher).Flush()
				case <-r.Context().Done():
					return
				}
			}
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	d, s := wordAIDriver(t, false)
	chat := s.openAIConversation(s.ws.Active())
	defer chat.stop()
	if err := s.st.UpdateAI(func(v *store.AISettings) error {
		v.Providers = []ai.Provider{{ID: "perf", Endpoint: server.URL, Model: "fast"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	view := s.activeDocument()
	var first []time.Duration
	send := func() {
		s.beginAI(ai.Polish, "")
		d.Settle()
		button, found := d.A11yFind(a11y.RoleButton, i18n.T("ai.send"))
		if !found {
			t.Fatal("Send button missing")
		}
		start := time.Now()
		d.Click(center(button.Bounds))
		waitAISidebarText(t, d, "字")
		first = append(first, time.Since(start))
		select {
		case <-markers:
		case <-time.After(time.Second):
			t.Fatal("server did not start streaming")
		}
	}
	for i := range 40 {
		send()
		if i != 39 {
			chat.stop()
			chat.entries = nil
		}
	}
	streaming := chat.active
	point := geom.Pt(630, 370)
	d.Click(point)
	if d.A11yFocused() == nil || d.A11yFocused().Name != i18n.T("word.documentEditingArea") {
		t.Fatal("could not focus editor during streaming")
	}
	var rows []perfmeasure.Row
	var phases []time.Duration
	s.frameObserve = func(name string, elapsed time.Duration) {
		if name == "document" {
			phases = append(phases, elapsed)
		}
	}
	for _, active := range []bool{true, false} {
		mode := "streaming"
		if !active {
			mode = "idle"
			chat.stop()
		}
		var scroll, typing []time.Duration
		phases = nil
		for i := range 80 {
			if active {
				hold <- " text"
			}
			begin := time.Now()
			d.Inject(input.Scroll{Pos: point, DY: float32((i%2)*30 - 15)})
			d.Frame()
			scroll = append(scroll, time.Since(begin))
			begin = time.Now()
			d.Inject(input.TextInput{Text: "x"})
			d.Frame()
			typing = append(typing, time.Since(begin))
		}
		rows = append(rows,
			perfmeasure.Row{Case: mode, Metric: "scroll.frame", Time: perfmeasure.Summarize(scroll)},
			perfmeasure.Row{Case: mode, Metric: "type.frame", Time: perfmeasure.Summarize(typing)},
			perfmeasure.Row{Case: mode, Metric: "document.build", Time: perfmeasure.Summarize(phases)},
		)
	}
	if view.editor.Revision() < 100 || streaming.output.Len() <= len("字") {
		t.Fatal("probe did not exercise editing and streamed deltas")
	}
	rows = append(rows, perfmeasure.Row{Case: "localhost SSE", Metric: "send.first_character", Time: perfmeasure.Summarize(first)})
	if err := perfmeasure.Write(output, "ai-sidebar", rows); err != nil {
		t.Fatal(err)
	}
}
