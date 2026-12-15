package shell

import (
	"math"
	"slices"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/screen"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pptWindowState struct {
	group      *pptWindowGroup
	surface    *tango.Surface
	open       func(*workspace.Doc)
	arrange    func(*workspace.Doc)
	arrangePPT func(*workspace.Doc, string)
	closing    bool
}

type pptWindowGroup struct {
	shells []*Shell
}

func (s *Shell) bindPPTWindows(app *tango.App, surface *tango.Surface) {
	state := &s.pptWindows
	if state.group == nil {
		state.group = &pptWindowGroup{}
	}
	state.surface = surface
	state.group.shells = append(state.group.shells, s)
	state.open = func(doc *workspace.Doc) {
		app.Post(func() {
			if doc.ViewCount() > 0 {
				s.openOfficeWindow(app, func(window *Shell) {
					if doc.Kind == kind.DOC {
						window.shareWordWindow(doc)
					} else {
						window.ws.Share(doc)
					}
				})
			}
		})
	}
	state.arrange = func(doc *workspace.Doc) { state.arrangePPT(doc, "") }
	state.arrangePPT = func(doc *workspace.Doc, mode string) {
		app.Post(func() {
			if err := state.group.arrange(app, doc, mode); err != nil {
				widget.Toast(i18n.T("slides.parity.arrangeError"))
			}
		})
	}
	surface.OnClose(s.allowPPTWindowClose)
	surface.OnClosed(func() {
		state.group.shells = slices.DeleteFunc(state.group.shells, func(candidate *Shell) bool { return candidate == s })
		for _, doc := range s.ws.Docs() {
			switch doc.Payload.(type) {
			case *wordDocument, *pptDocument:
				s.ws.ForceClose(doc.ID)
				s.releaseOfficeWindow(doc)
			}
		}
	})
}

func (s *Shell) allowPPTWindowClose() bool {
	for _, doc := range s.ws.Docs() {
		_, word := doc.Payload.(*wordDocument)
		if (doc.Kind == kind.PPT || word) && doc.Dirty && doc.ViewCount() == 1 {
			s.ws.Activate(doc.ID)
			s.pptWindows.closing = true
			s.close(doc.ID)
			if s.pdf.post != nil {
				s.pdf.post(func() {})
			}
			return false
		}
	}
	return true
}

func (s *Shell) registerPPTWindows(add func(command.Command)) {
	add(command.Command{ID: "p:view:new-window", Label: i18n.T("slides.parity.newWindow"), Enabled: func() bool {
		return s.activePPT() != nil && s.pptWindows.open != nil
	}, Run: func(string) { s.pptWindows.open(s.ws.Active()) }})
	add(command.Command{ID: "p:view:arrange-windows", Label: i18n.T("slides.parity.arrangeWindows"), Enabled: func() bool {
		return s.activePPT() != nil && s.pptWindows.arrange != nil
	}, Run: func(string) { s.pptWindows.arrange(s.ws.Active()) }})
}

func (g *pptWindowGroup) arrange(app *tango.App, doc *workspace.Doc, mode string) error {
	type displayWindows struct {
		area    screen.Rect
		windows []*tango.Surface
	}
	displays := make(map[string]*displayWindows)
	for _, s := range g.shells {
		surface := s.pptWindows.surface
		if surface == nil || !slices.Contains(s.ws.Docs(), doc) {
			continue
		}
		bounds := surface.Bounds()
		display, err := screen.At(app, bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2)
		if err != nil {
			return err
		}
		group := displays[display.ID]
		if group == nil {
			area := display.WorkArea
			if area.Width <= 0 || area.Height <= 0 {
				area = display.Bounds
			}
			group = &displayWindows{area: area}
			displays[display.ID] = group
		}
		group.windows = append(group.windows, surface)
	}
	for _, display := range displays {
		for i, area := range pptWindowLayout(display.area, len(display.windows), mode) {
			surface := display.windows[i]
			if surface.State() != tango.StateNormal {
				if err := surface.Restore(); err != nil {
					return err
				}
			}
			if err := surface.SetBounds(tango.Rect(area)); err != nil {
				return err
			}
		}
	}
	return nil
}

func pptWindowTiles(area screen.Rect, count int) []screen.Rect {
	if count <= 0 || area.Width <= 0 || area.Height <= 0 {
		return nil
	}
	cols := min(count, max(1, int(math.Round(math.Sqrt(float64(count)*float64(area.Width)/float64(area.Height))))))
	rows := (count + cols - 1) / cols
	tiles := make([]screen.Rect, 0, count)
	for row := range rows {
		n := min(cols, count-row*cols)
		top, bottom := row*area.Height/rows, (row+1)*area.Height/rows
		for col := range n {
			left, right := col*area.Width/n, (col+1)*area.Width/n
			tiles = append(tiles, screen.Rect{X: area.X + left, Y: area.Y + top, Width: right - left, Height: bottom - top})
		}
	}
	return tiles
}

func pptWindowLayout(area screen.Rect, count int, mode string) []screen.Rect {
	if count <= 0 || area.Width <= 0 || area.Height <= 0 {
		return nil
	}
	rects := make([]screen.Rect, count)
	switch mode {
	case "horizontal":
		for i := range rects {
			top, bottom := i*area.Height/count, (i+1)*area.Height/count
			rects[i] = screen.Rect{X: area.X, Y: area.Y + top, Width: area.Width, Height: bottom - top}
		}
	case "vertical":
		for i := range rects {
			left, right := i*area.Width/count, (i+1)*area.Width/count
			rects[i] = screen.Rect{X: area.X + left, Y: area.Y, Width: right - left, Height: area.Height}
		}
	case "cascade":
		step := min(36, min(area.Width, area.Height)/2/max(1, count-1))
		inset := step * (count - 1)
		for i := range rects {
			rects[i] = screen.Rect{X: area.X + i*step, Y: area.Y + i*step, Width: area.Width - inset, Height: area.Height - inset}
		}
	default:
		return pptWindowTiles(area, count)
	}
	return rects
}
