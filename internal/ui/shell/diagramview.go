package shell

import (
	"unicode/utf8"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/diagram"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type diagramDrag struct {
	id                        int
	start, original, position diagram.Point
}

func (s *Shell) drawDiagram(c *ui.Context, tab *workspace.Doc, v *diagramDocument) {
	p := s.palette()
	const sideWidth = 206
	ui.Row(c, func() {
		ui.Column(c, func() {
			label(c, i18n.T("addons.nodes"), 14, p.Ink)
			ui.Scroll(c, func() {
				for _, n := range v.layout().Nodes {
					ui.Key(c, n.ID, func() {
						name := n.Label
						if name == "" {
							name = i18n.T("addons.newTopic")
						}
						bg := p.Panel
						if n.ID == v.selected {
							bg = p.AccentSoft
						}
						box := ui.Row(c, func() {
							label(c, fitLabel(c, name, 146, 12), 12, p.Ink)
						}, uilayout.PadVH(0, 8), uilayout.H(30), uilayout.Middle(), uilayout.Shrink(0)).Bg(bg).Radius(5)
						hit := buttonHit(c, box, name, false, p.Hover)
						s.controlTip(c, box, hit, name, "", "")
						if hit.Clicked {
							v.pick(tab, n.ID)
							widget.Changed(c)
						}
					})
				}
			}, uilayout.Grow(1), uilayout.MinH(0), uilayout.Stretch())
			if v.connecting != 0 {
				label(c, i18n.T("addons.pickConnectionTarget"), 11, p.Ink2)
			}
			s.diagramButton(c, i18n.T("addons.renameNode"), v.selected == 0, func() { v.startRename() })
			s.diagramButton(c, i18n.T("ribbon.toolbar.delete"), v.selected == 0, func() { v.remove(tab) })
			name := i18n.T("addons.insertIntoDocument")
			box := ui.Row(c, func() { label(c, name, 12, p.Ink) }, uilayout.PadVH(0, 8), uilayout.H(32), uilayout.Middle()).
				Bg(p.Panel2).Border(1, p.Line).Radius(5)
			hit := buttonHit(c, box, name, len(s.diagramInsertTargets(v)) == 0, p.Hover)
			if hit.Clicked {
				r := box.Rect()
				s.openDiagramTargetMenu(c, geom.Pt(r.X, r.Y+r.H), v)
			}
		}, uilayout.W(sideWidth), uilayout.Pad(14), uilayout.Gap(8), uilayout.Stretch(), uilayout.Shrink(0)).Bg(p.Panel)
		ui.Div(c, uilayout.W(1), uilayout.Shrink(0)).Bg(p.Line)
		ui.Column(c, func() {
			ui.Scroll(c, func() { s.drawDiagramCanvas(c, tab, v, c.Size().W-sideWidth-49) },
				uilayout.Grow(1), uilayout.MinW(0), uilayout.MinH(0), uilayout.Pad(24), uilayout.NoStretch()).Both()
		}, uilayout.Grow(1), uilayout.MinW(0), uilayout.MinH(0), uilayout.Stretch()).Bg(p.Desk)
	}, uilayout.Grow(1), uilayout.MinH(0), uilayout.Stretch()).Bg(p.Desk)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("addons.renameNode"), OK: i18n.T("shell.commands.save"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, i18n.T("addons.nodeText"), 13, p.Ink)
				ui.Input(c, v.draftSignal()).A11yLabel(i18n.T("addons.nodeText")).Layout(uilayout.Grow(1)).Changed()
			}, uilayout.Pad(16), uilayout.Gap(8), uilayout.Stretch())
		},
		OnOK: func() bool {
			if n := v.model.Find(v.selected); n != nil && n.Label != v.draftSignal().Peek() {
				value := v.draftSignal().Peek()
				for len(value) > 2048 {
					_, size := utf8.DecodeLastRuneInString(value)
					value = value[:len(value)-size]
				}
				n.Label = value
				v.changed(tab)
			}
			return true
		},
	}, &v.edit)
	if v.print {
		s.drawDiagramPrint(c, v)
	}
}

func (s *Shell) drawDiagramPrint(c *ui.Context, v *diagramDocument) {
	scene := v.layout()
	scale := min(472/float32(scene.Bounds.W), 400/float32(scene.Bounds.H))
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.printPreview"), OK: i18n.T("shell.commands.print"), Width: 520,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Div(c, uilayout.Size(float32(scene.Bounds.W)*scale, float32(scene.Bounds.H)*scale)).
					Paint(func(l *paint.List, r geom.Rect) { layout.PaintDiagram(l, scene, r, scale, 0, 0) })
			}, uilayout.Pad(16), uilayout.AlignItems(uilayout.AlignCenter)).Bg(s.palette().Desk)
		},
		OnOK: func() bool { s.printDiagram(v); return true },
	}, &v.print)
}

func (s *Shell) diagramButton(c *ui.Context, name string, disabled bool, run func()) {
	p := s.palette()
	box := ui.Row(c, func() { label(c, name, 12, p.Ink) }, uilayout.PadVH(0, 8), uilayout.H(30), uilayout.Middle()).
		Bg(p.Panel2).Border(1, p.Line).Radius(5)
	if buttonHit(c, box, name, disabled, p.Hover).Clicked {
		run()
		widget.Changed(c)
	}
}

func (s *Shell) drawDiagramCanvas(c *ui.Context, tab *workspace.Doc, v *diagramDocument, width float32) {
	scene := v.layout()
	scale := float32(tab.Zoom) / 100
	paper := float32(scene.Bounds.W) * scale
	margin := geom.Insets{Left: max(0, (width-paper)/2)}
	box := ui.Div(c, uilayout.Size(paper, float32(scene.Bounds.H)*scale), uilayout.Shrink(0), uilayout.Margin(margin)).
		Semantics(a11y.RoleGroup, i18n.T("addons.diagramCanvas")).A11yKeyboard()
	box.Paint(func(l *paint.List, r geom.Rect) {
		layout.PaintDiagram(l, v.layout(), r, scale, v.selected, v.connecting)
	}).Shadow(paperShadow())
	if box.Focusable(input.CursorDefault).FocusVisible() {
		box.Border(2, popupFocusColor(c))
	}
	r := box.Rect()
	for _, event := range c.PointerEvents() {
		if v.edit || v.print || widget.MenuOpen(c) || s.closeOpen {
			break
		}
		pt := diagram.Point{X: int((event.Pos.X-r.X)/scale) + scene.Bounds.X, Y: int((event.Pos.Y-r.Y)/scale) + scene.Bounds.Y}
		switch event.Kind {
		case input.Press:
			if !r.Contains(event.Pos) || event.Button != input.ButtonLeft {
				continue
			}
			c.SetFocus(box.ID())
			for i := len(scene.Nodes) - 1; i >= 0; i-- {
				n := scene.Nodes[i]
				if !n.Bounds.Contains(pt) {
					continue
				}
				connecting := v.connecting != 0
				v.pick(tab, n.ID)
				if event.Clicks == 2 && !connecting {
					v.startRename()
				} else if v.model.Type == diagram.Flow && !connecting {
					v.drag = &diagramDrag{id: n.ID, start: pt, original: n.Position, position: n.Position}
				}
				widget.Changed(c)
				break
			}
		case input.Move:
			if drag := v.drag; drag != nil {
				destination := diagram.Point{X: drag.original.X + pt.X - drag.start.X, Y: drag.original.Y + pt.Y - drag.start.Y}
				next := v.model.Snap(destination, drag.id)
				if next != drag.position {
					drag.position = next
					v.model.Find(drag.id).Position = next
					v.changed(tab)
					widget.Changed(c)
				}
			}
		case input.Release:
			v.drag = nil
		}
	}
	if v.edit || v.print || widget.MenuOpen(c) || s.closeOpen {
		return
	}
	for _, event := range c.EventsFor(box.ID()) {
		if key, ok := event.(input.KeyEvent); ok && key.Down && !key.Mods.Shortcut() {
			v.key(tab, key)
			widget.Changed(c)
		}
	}
}

func (v *diagramDocument) key(tab *workspace.Doc, key input.KeyEvent) {
	switch key.Key {
	case input.KeyInsert:
		if v.model.Type == diagram.Mind {
			v.add(tab, diagram.Process, false)
		}
	case input.KeyEnter:
		if v.model.Type == diagram.Mind {
			v.add(tab, diagram.Process, !key.Mods.Has(input.ModShift))
		}
	case input.KeySpace:
		if v.model.Toggle(v.selected) {
			v.changed(tab)
		}
	case input.KeyF2:
		v.startRename()
	case input.KeyDelete, input.KeyBackspace:
		v.remove(tab)
	case input.KeyEscape:
		v.connecting = 0
	case input.KeyUp, input.KeyDown:
		step := 1
		if key.Key == input.KeyUp {
			step = -1
		}
		nodes := v.layout().Nodes
		for i, n := range nodes {
			if n.ID == v.selected {
				v.pick(tab, nodes[max(0, min(len(nodes)-1, i+step))].ID)
				return
			}
		}
		if len(nodes) > 0 {
			v.pick(tab, nodes[0].ID)
		}
	}
}

func (v *diagramDocument) pick(tab *workspace.Doc, id int) {
	if v.connecting != 0 && v.model.Connect(v.connecting, id) {
		v.connecting = 0
		v.changed(tab)
	}
	v.selectNode(id)
}

func (v *diagramDocument) startRename() {
	if n := v.model.Find(v.selected); n != nil {
		{
			var nextDraft string
			var nextEdit bool
			nextDraft, nextEdit = n.Label, true
			v.draftSignal().Set(nextDraft)
			v.edit = nextEdit
		}
	}
}

func (v *diagramDocument) remove(tab *workspace.Doc) {
	if n := v.model.Find(v.selected); n != nil {
		parent := n.Parent
		if v.model.Remove(n.ID) {
			v.selected, v.connecting = parent, 0
			v.changed(tab)
		}
	}
}

func (s *Shell) drawAddonsHome(c *ui.Context) {
	ui.Row(c, func() {
		for _, item := range s.diagramNewItems() {
			ui.Key(c, item.Icon, func() { s.diagramButton(c, item.Label, false, item.Run) })
		}
	}, uilayout.Gap(8), uilayout.Middle())
}
