package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"

	"onepage-office/internal/core/appinfo"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/cacheworker"
	"onepage-office/internal/core/pdf/perftrace"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/update"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/shell"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

var startupFirstPresent func(uihost.FirstPresent)
var startupSurfaceKind tango.SurfaceKind
var startupObserve perftrace.Observer
var startupReadyHook func(*tango.App, *tango.Surface, *ui.Runner, *shell.Shell, *command.Registry)

func main() {
	probeCtx := perftrace.WithObserver(context.Background(), startupObserve)
	prepare := perftrace.Start(probeCtx, "prepare_application")
	if len(os.Args) == 3 && os.Args[1] == cacheworker.Argument {
		if err := cacheworker.Run(os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	rules, policyErr := policy.Load()
	st, warnings := store.OpenWithPolicy("", rules)
	if policyErr != nil {
		warnings = append(warnings, policyErr)
	}
	i18n.SetLocale(st.Settings().Locale)
	for _, warning := range warnings {
		log.Print(warning)
		widget.Toast(warning.Error())
	}
	reg := command.New()
	ws := workspace.New()
	s := shell.New(reg, ws, st)
	shell.RegisterCommands(reg, s)
	defer s.ClosePDFs()
	s.BindStartupObserver(startupObserve)
	width, height := startupSize()
	quitOnClose := true
	prepare()
	app := tango.New(tango.Options{Name: appinfo.Name, ID: appinfo.ID, QuitOnLastClose: &quitOnClose})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.BindPDFCacheWorker(cacheworker.Start)
	var openFiles func([]string)
	var launchFiles []string
	app.OnOpenFiles(func(paths []string) {
		if openFiles == nil {
			launchFiles = append(launchFiles, paths...)
			return
		}
		openFiles(paths)
	})
	app.OnReady(func() {
		firstDraw := startupObserve != nil
		if startupObserve != nil {
			startupObserve("native_ready_marker", 0)
		}
		// On Apple Silicon, the document window normally promotes to Metal
		// on first input. Start it there while leaving other windows to Tango.
		restoreRenderer := useStartupRenderer()
		openWindow := perftrace.Start(probeCtx, "open_native_surface")
		runner, surface, err := uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{
				Title:       i18n.T("app.name"),
				Width:       width,
				Height:      height,
				MinWidth:    theme.MinWindowWidth,
				MinHeight:   theme.MinWindowHeight,
				Resizable:   true,
				Centered:    true,
				AcceptFiles: true,
				Kind:        startupSurfaceKind,
				Appearance:  tango.Appearance{TitleBar: tango.TitleBarNone},
			},
			Flavor:         shell.NewTangoTheme,
			OnFirstPresent: startupFirstPresent,
		}, func(c *ui.Context) {
			mark := firstDraw
			firstDraw = false
			if mark {
				startupObserve("first_draw_marker", 0)
			}
			stop := perftrace.Start(probeCtx, "shell_draw")
			s.Draw(c)
			stop()
			if mark {
				startupObserve("first_draw_end_marker", 0)
			}
		}, ui.RunnerOptions{})
		openWindow()
		restoreRenderer()
		if err != nil {
			log.Fatal(err)
		}
		s.BindWindow(app, surface)
		s.BindRunner(runner)
		bindUpdates := perftrace.Start(probeCtx, "start_updates")
		s.StartUpdates(ctx, app, runner, update.ManifestURL, update.PublicKey)
		bindUpdates()
		configureStartupCapture(surface, runner)
		openFiles = func(paths []string) {
			runner.Post(func() {
				if startupObserve != nil {
					startupObserve("file_dispatch_marker", time.Duration(0))
				}
				stop := perftrace.Start(probeCtx, "file_dispatch")
				openStartupPaths(ws, s, paths)
				stop()
			})
		}
		if len(launchFiles) != 0 {
			openFiles(launchFiles)
			launchFiles = nil
		} else if path := s.StartupFile(); path != "" {
			openFiles([]string{path})
		}
		if startupReadyHook != nil {
			startupReadyHook(app, surface, runner, s, reg)
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func useStartupRenderer() func() {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		if _, overridden := os.LookupEnv("TANGO_RENDERER"); !overridden {
			if os.Setenv("TANGO_RENDERER", "gpu") == nil {
				return func() { _ = os.Unsetenv("TANGO_RENDERER") }
			}
		}
	}
	return func() {}
}

func startupDefaultSize() (int, int) {
	return theme.WindowWidth, theme.WindowHeight
}
