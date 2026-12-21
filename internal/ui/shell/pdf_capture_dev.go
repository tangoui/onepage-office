//go:build tango_dev

package shell

// OpenCapturePDFTools supplies real file inputs to the tools scene before a
// background MCP screenshot, without opening the native file chooser.
func (s *Shell) OpenCapturePDFTools(paths []string) {
	s.openPDFTools("merge")
	s.addPDFToolFiles(paths)
	s.changed()
}

// OpenCaptureFixtures preserves reference timestamps while publishing tab changes.
func (s *Shell) OpenCaptureFixtures(paths []string) {
	for _, path := range paths {
		_, _ = s.ws.Open(path)
	}
	s.changed()
}
