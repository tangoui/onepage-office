package shell

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/perfmeasure"
)

var firstOpen = flag.Bool("perf-first-open", false, "measure first open and hash the presented pixels")

func TestPerfFirstOpen(t *testing.T) {
	if !*firstOpen {
		t.Skip("set -perf-first-open and -perf-stress")
	}
	out := *perfOutput
	if out == "" {
		out = os.Getenv("XTEST_ARTIFACT_DIR")
	}
	if *perfStress == "" || out == "" {
		t.Fatal("set -perf-stress and -perf-output (or XTEST_ARTIFACT_DIR)")
	}
	var rows []perfmeasure.Row
	t.Cleanup(func() {
		if err := perfmeasure.Write(out, "first-open", rows); err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"home", "200-pages.docx", "100000-rows.xlsx", "100-slides.pptx", "500-pages.pdf"} {
		t.Run(name, func(t *testing.T) {
			p := perfRun{t: t, name: name, output: out, rows: &rows}
			p.start()
			defer p.close()
			if name != "home" {
				path, err := filepath.Abs(filepath.Join(*perfStress, name))
				if err != nil {
					t.Fatal(err)
				}
				p.s.OpenPaths([]string{path})
				p.waitFirst(path)
				p.waitEditable(path)
				p.driver.Settle()
			}
			d, s := p.driver, p.s
			run := func(action string) func() {
				return func() {
					if err := s.reg.Run(action); err != nil {
						t.Fatal(err)
					}
					d.Settle()
				}
			}
			clickKey := func(key string) func() {
				at := p.target(a11y.RoleButton, i18n.T(key))
				return func() { d.Click(at) }
			}
			measure := func(name string, action func(), visible func() bool) {
				p.build = 0
				now := time.Now()
				action()
				elapsed := time.Since(now)
				if !visible() {
					t.Fatalf("%s did not open", name)
				}
				p.add(name, []time.Duration{elapsed}, fmt.Sprintf("RGBA pixel SHA256 %x", sha256.Sum256(d.Image().Pix)))
				p.add(name+".shell_draw", []time.Duration{p.build}, "")
			}
			switch name {
			case "home":
				measure("ui.templates.first_open", clickKey("shell.commands.new"), func() bool { return s.templates.open })
				d.Key(input.KeyEscape, 0)
			case "200-pages.docx":
				measure("ui.find_replace.first_open", run("fr:find"), func() bool {
					_, ok := d.A11yFind(a11y.RoleDialog, i18n.T("ribbon.toolbar.findAndReplace"))
					return ok
				})
				d.Key(input.KeyEscape, 0)
			case "100000-rows.xlsx":
				measure("ui.find_replace.first_open", run("fr:find"), func() bool { return s.activeXLS().find.open })
				d.Key(input.KeyEscape, 0)
			case "500-pages.pdf":
				measure("ui.find.first_open", run("find"), func() bool { return s.activePDF().FindOpen })
				d.Key(input.KeyEscape, 0)
				v := s.activePDF()
				for _, dialog := range []struct {
					metric, action string
					open           *bool
				}{
					{"ui.pdf_header_footer.first_open", "pd:hf", &v.advanced.headerOpen},
					{"ui.pdf_privacy.first_open", "pd:priv", &v.advanced.privacyOpen},
					{"ui.pdf_watermark.first_open", "pd:insert-watermark", &v.appearance.watermarkOpen},
				} {
					measure(dialog.metric, run(dialog.action), func() bool { return *dialog.open })
					d.Key(input.KeyEscape, 0)
				}
			}
			if name != "home" {
				measure("ui.print.first_open", run("print"), func() bool {
					switch name {
					case "200-pages.docx":
						return s.activeDocument().print.open
					case "100000-rows.xlsx":
						return s.activeXLS().printView.open
					case "100-slides.pptx":
						return s.activePPT().print.open
					case "500-pages.pdf":
						return s.activePDF().printView.open
					}
					return false
				})
			}
			if name == "home" {
				measure("ui.settings.first_open", run("settings"), func() bool { return s.settingsOpen })
				measure("ui.about.first_open", clickKey("settings.about"), func() bool { return s.settingsTab == aboutSettingsTab })
				measure("ui.licenses.first_open", clickKey("about.view"), func() bool { return s.about.showLicenses })
				d.Key(input.KeyEscape, 0)
				measure("ui.palette.first_open", run("palette"), func() bool { return s.paletteOpen })
			}
			current, err := perfmeasure.ReadProcess()
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, perfmeasure.Row{Case: name, Metric: "first_open.process_memory", MemoryMiB: current.MiB(), Detail: current.MemoryMetric})
		})
	}
}
