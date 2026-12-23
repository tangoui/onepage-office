package widget

import (
	"image/color"
	"weak"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/icons"
)

type DialogSpec struct {
	Title       string
	Width       int
	Tabs        []string
	OK, Cancel  string
	NoFooter    bool
	NoCancel    bool
	Centered    bool
	Body        func(c *ui.Context, tab int)
	OnOK        func() bool
	Alternate   string
	OnAlternate func() bool
}

type dialogState struct {
	open bool
	tab  *ui.Signal[int]
}

type modalFrame struct {
	previous, current bool
	masks             map[ui.ID]func() bool
}

// ModalOpen reports whether a mask covers the underlying document.
func ModalOpen(c *ui.Context) bool {
	state := windowFor(c)
	if state == nil {
		return false
	}
	if state.modal.previous || state.modal.current {
		return true
	}
	// A retained dialog's build body may not run when the root rebuilds.
	// Its mask still owns the preceding frame's pointer input.
	for id, open := range state.modal.masks {
		if !open() {
			delete(state.modal.masks, id)
			continue
		}
		if _, ok := c.RectOf(id); ok {
			return true
		}
	}
	return false
}

// Modal wraps the Tango dialog so document canvases can gate raw pointer events.
func Modal(c *ui.Context, open *ui.Signal[bool], title string) *ui.ModalW {
	if open.Get(c) {
		windowFor(c).modal.current = true
	}
	return ui.Modal(c, open, title)
}

// ModalMask creates a full-screen overlay and traps focus in it.
func ModalMask(c *ui.Context, open func() bool, body func(), opts ...layout.Option) *ui.Box {
	modal := &windowFor(c).modal
	mask := ui.Overlay(c, ui.OverlayOptions{Place: ui.ScreenFill}, body, opts...).
		Bg(color.NRGBA{R: 15, G: 20, B: 30, A: 82})
	c.TrapFocus(mask.ID())
	if modal.masks == nil {
		modal.masks = make(map[ui.ID]func() bool)
	}
	modal.masks[mask.ID()] = open
	return mask
}

func Dialog(c *ui.Context, spec *DialogSpec, open *bool) {
	DialogWithTab(c, spec, open, 0)
}

// ModeDialog uses a persistent mode value as the dialog's open state. Closing
// clears that value even when the close handler runs in a retained child scope.
func ModeDialog(c *ui.Context, spec *DialogSpec, mode *string) {
	dialogWithOpen(c, spec, weak.Make(mode), *mode != "", func() { *mode = "" }, 0)
}

func DialogWithTab(c *ui.Context, spec *DialogSpec, open *bool, initialTab int) {
	dialogWithOpen(c, spec, weak.Make(open), *open, func() { *open = false }, initialTab)
}

// DialogSignal uses the same open signal as the application.
func DialogSignal(c *ui.Context, spec *DialogSpec, open *ui.Signal[bool]) {
	dialogWithOpen(c, spec, weak.Make(open), open.Get(c), func() { open.Set(false) }, 0)
}

func dialogWithOpen(c *ui.Context, spec *DialogSpec, key any, open bool, close func(), initialTab int) {
	states := windowFor(c).dialogs
	if !open {
		delete(states, key)
		return
	}
	state := states[key]
	if state == nil {
		state = &dialogState{tab: ui.NewSignal(initialTab)}
		states[key] = state
	}
	pop := popupState(c)
	p := pop.palette
	closeDialog := func(committed bool) {
		close()
		delete(states, key)
		if _, reactive := key.(weak.Pointer[ui.Signal[bool]]); !reactive || committed {
			Changed(c)
		}
	}
	confirm := func() {
		if spec.OnOK == nil || spec.OnOK() {
			closeDialog(spec.OnOK != nil)
		}
	}
	width := spec.Width
	if width == 0 {
		width = 520
	}
	var panel *ui.Box
	mask := ModalMask(c, func() bool { return dialogKeyOpen(key) }, func() {
		panel = ui.Column(c, func() {
			ui.Row(c, func() {
				ui.Text(c, spec.Title).Size(15.2).Weight(text.Weight(700)).Color(p.Ink).Layout(layout.Grow(1))
				x := ui.Div(c, layout.Size(26, 26)).Radius(5).Semantics(a11y.RoleButton, i18n.T("shell.commands.close"))
				x.Paint(func(list *paint.List, r geom.Rect) {
					icons.Draw(list, "x", geom.R(r.X+5, r.Y+5, 16, 16), p.Ink2, pop.accent, color.NRGBA{}, false)
				})
				hit := x.Focusable(input.CursorPointer)
				if hit.FocusVisible() {
					x.Border(2, p.AccentH)
				}
				if hit.Clicked {
					closeDialog(false)
				} else if hit.Hovered() {
					x.Bg(p.Hover)
				}
			}, layout.PadVH(12, 16), layout.Middle())
			ui.Div(c, layout.H(1)).Bg(p.Line)
			if len(spec.Tabs) != 0 {
				ui.Row(c, func() {
					for i, label := range spec.Tabs {
						button := ui.Row(c, func() {
							ui.Text(c, label).Size(12.8).Color(p.Ink2)
						}, layout.H(28), layout.PadVH(0, 12), layout.Middle()).Radius(6).Semantics(a11y.RoleTab, label)
						if i == state.tab.Get(c) {
							button.Bg(p.AccentSoft).A11yState(a11y.Selected)
						}
						hit := button.Focusable(input.CursorPointer)
						if hit.FocusVisible() {
							button.Border(2, p.AccentH)
						}
						if hit.Clicked {
							state.tab.Set(i)
						}
					}
				}, layout.Gap(4), layout.Margin(geom.Insets{Top: 12, Left: 16, Right: 16}))
			}
			if spec.Body != nil {
				spec.Body(c, state.tab.Get(c))
			}
			if !spec.NoFooter {
				ui.Div(c, layout.H(1)).Bg(p.Line)
				ui.Row(c, func() {
					cancel, ok := spec.Cancel, spec.OK
					if cancel == "" {
						cancel = i18n.T("pdf.print.cancel")
					}
					if ok == "" {
						ok = i18n.T("sheet.advanced.ok")
					}
					if !spec.NoCancel && ui.Button(c, cancel).AutoInsertSpace(false).Clicked() {
						closeDialog(false)
					}
					if spec.Alternate != "" && ui.Button(c, spec.Alternate).AutoInsertSpace(false).Clicked() {
						if spec.OnAlternate == nil || spec.OnAlternate() {
							closeDialog(spec.OnAlternate != nil)
						}
					}
					if ui.Button(c, ok).AutoInsertSpace(false).Primary().Clicked() {
						confirm()
					}
				}, layout.End(), layout.Gap(8), layout.PadVH(12, 16)).Bg(p.Panel2)
			}
		}, layout.W(min(float32(width), .92*c.Size().W)), layout.Self(layout.AlignCenter)).
			Bg(p.Panel).Radius(12).Border(1, p.Line).Clip().
			Shadow([]paint.Shadow{{Y: 24, Blur: 60, Spread: -20, Color: color.NRGBA{A: 115}}}).
			Semantics(a11y.RoleDialog, spec.Title)
		if panel.Focusable(input.CursorDefault).FocusVisible() {
			panel.Border(2, p.AccentH)
		}
	}, dialogMaskLayout(spec.Centered)...)
	if !state.open {
		c.SetFocus(panel.ID())
		state.open = true
	}
	if c.EscapeAt(mask.ID()) || panel.Rect().W != 0 && c.PressedOutside(panel.ID()) {
		closeDialog(false)
		return
	}
	for _, key := range c.KeysFor(panel.ID()) {
		if key.Down && key.Key == input.KeyEnter && !spec.NoFooter {
			confirm()
		}
	}
}

func dialogKeyOpen(key any) bool {
	switch k := key.(type) {
	case weak.Pointer[bool]:
		p := k.Value()
		return p != nil && *p
	case weak.Pointer[string]:
		p := k.Value()
		return p != nil && *p != ""
	case weak.Pointer[ui.Signal[bool]]:
		p := k.Value()
		return p != nil && p.Peek()
	}
	return false
}

func dialogMaskLayout(centered bool) []layout.Option {
	if centered {
		return []layout.Option{layout.Dir(layout.Column), layout.Center()}
	}
	return []layout.Option{layout.Dir(layout.Column), layout.PadVH(80, 0)}
}
