//go:build tango_dev

package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/shell"
	"onepage-office/internal/ui/theme"
)

// A fully occluded background window can stop receiving AppKit display ticks.
// In screenshot sessions, drive the same runner directly for MCP snapshots.
func configureStartupCapture(surface *tango.Surface, runner *ui.Runner) {
	if os.Getenv("ONEPAGE_PARITY_CAPTURE") != "1" {
		return
	}
	done := make(chan struct{})
	surface.OnClosed(func() { close(done) })
	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
			}
			drawn := make(chan struct{})
			runner.Post(func() {
				if err := runner.Frame(); err != nil {
					log.Printf("capture frame: %v", err)
				}
				close(drawn)
			})
			select {
			case <-done:
				return
			case <-drawn:
			}
		}
	}()
}

func startupSize() (int, int) {
	width, height, ok := strings.Cut(os.Getenv("ONEPAGE_WINDOW_SIZE"), "x")
	if ok {
		w, wErr := strconv.Atoi(width)
		h, hErr := strconv.Atoi(height)
		if wErr == nil && hErr == nil && w >= theme.MinWindowWidth && h >= theme.MinWindowHeight {
			return w, h
		}
	}
	return startupDefaultSize()
}

// The parity fixtures provide recents with reference timestamps. Open only
// their tabs so the regular startup path cannot replace those timestamps.
func openStartupPaths(_ *workspace.Workspace, s *shell.Shell, paths []string) {
	if os.Getenv("ONEPAGE_PARITY_CAPTURE") == "1" && os.Getenv("ONEPAGE_PARITY_TOOLS") == "1" {
		s.OpenCapturePDFTools(paths)
		return
	}
	if os.Getenv("ONEPAGE_PARITY_FIXTURE") == "1" {
		s.OpenCaptureFixtures(paths)
		return
	}
	s.OpenPaths(paths)
}
