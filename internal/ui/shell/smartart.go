package shell

import (
	"fmt"
	"slices"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

type smartArtEditor struct {
	open     bool
	labels   []smartart.Text
	values   []*ui.Signal[string]
	original []string
	ids      []int
	nextID   int
	template smartart.Template
	err      string
}

func newSmartArtEditor(diagram *smartart.Diagram) smartArtEditor {
	labels := diagram.Text()
	d := smartArtEditor{open: len(labels) != 0, labels: labels, values: make([]*ui.Signal[string], len(labels)), original: make([]string, len(labels)), ids: make([]int, len(labels)), nextID: len(labels)}
	for i, label := range labels {
		d.values[i] = ui.NewSignal(label.Value)
		d.original[i] = label.Value
		d.ids[i] = i
	}
	return d
}

func (s *Shell) drawSmartArtEditor(c *ui.Context, editor *smartArtEditor, apply func([]string) error) {
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.smartart.editSmartartText"), Width: 460, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			remove := -1
			ui.Scroll(c, func() {
				for i, item := range editor.labels {
					ui.Key(c, editor.ids[i], func() {
						field := fmt.Sprintf(i18n.T("shell.smartart.text"), i+1)
						ui.Row(c, func() {
							label(c, field, 12, p.Ink2).Layout(layout.W(48))
							ui.TextArea(c, editor.values[i]).A11yLabel(field).Layout(layout.Grow(1), layout.H(52)).Changed()
							if editor.template != "" && ui.Button(c, i18n.T("ribbon.toolbar.delete")).Disabled(len(editor.values) <= 1).Clicked() {
								remove = i
							}
						}, layout.Padding(geom.Insets{Left: float32(min(8, item.Level)) * 12}), layout.Gap(8), layout.Middle())
					})
				}
			}, layout.Gap(7), layout.H(float32(min(len(editor.labels)*59, 286))))
			if remove >= 0 {
				editor.labels = slices.Delete(editor.labels, remove, remove+1)
				editor.values = slices.Delete(editor.values, remove, remove+1)
				editor.ids = slices.Delete(editor.ids, remove, remove+1)
				if editor.template == smartart.Hierarchy {
					editor.labels[0].Level = 0
				}
			}
			if editor.template != "" && ui.Button(c, i18n.T("slides.parity.addSmartArtNode")).Disabled(len(editor.values) >= smartart.MaxNodes).Clicked() {
				node := i18n.T("slides.parity.smartArtNode")
				level := 0
				if editor.template == smartart.Hierarchy {
					level = 1
				}
				editor.labels = append(editor.labels, smartart.Text{Value: node, Level: level})
				editor.values = append(editor.values, ui.NewSignal(node))
				editor.ids = append(editor.ids, editor.nextID)
				editor.nextID++
			}
			if editor.err != "" {
				label(c, editor.err, 12, p.Err)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		values := make([]string, len(editor.values))
		for i, value := range editor.values {
			values[i] = value.Peek()
		}
		if !slices.Equal(editor.original, values) {
			if err := apply(values); err != nil {
				editor.err = err.Error()
				return false
			}
		}
		return true
	}}, &editor.open)
}

type pptSmartArtEditor struct {
	editor smartArtEditor
	slide  *pptx.Slide
	id     int
}

func (v *pptDocument) smartArtFrame(id int) *pptx.GraphicFrame {
	frame, _ := v.view().Shape(id).(*pptx.GraphicFrame)
	if frame == nil || frame.SmartArt == nil || len(frame.SmartArt.Text()) == 0 {
		return nil
	}
	return frame
}

func (v *pptDocument) openSmartArtEditor(id int) bool {
	frame := v.smartArtFrame(id)
	if frame == nil {
		return false
	}
	v.smartArt = pptSmartArtEditor{newSmartArtEditor(frame.SmartArt), v.current(), id}
	v.smartArt.editor.template = frame.SmartArt.Template()
	return true
}

func (s *Shell) drawPPTSmartArtGallery(c *ui.Context, tab *workspace.Doc, v *pptDocument) {
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("slides.parity.smartArt"), Width: 420, NoFooter: true, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for _, pattern := range smartart.Templates() {
					name := i18n.T("slides.parity.smartArt." + string(pattern))
					if ui.Button(c, name).Clicked() {
						node := i18n.T("slides.parity.smartArtNode")
						view := v.view()
						view.Checkpoint()
						frame, err := v.current().AddSmartArt(pattern, name, []string{node, node, node}, v.fraction(.15, .18, .7, .58))
						if err != nil {
							widget.Toast(i18n.T("slides.parity.smartArtError"))
							continue
						}
						view.Selected = []int{frame.ID}
						v.edit, v.wps.open = nil, false
						v.changed(tab)
						widget.Changed(c)
					}
				}
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &v.wps.open)
}

func (s *Shell) drawPPTSmartArtEditor(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.smartArt
	if !d.editor.open {
		return
	}
	s.drawSmartArtEditor(c, &d.editor, func(values []string) error {
		if d.slide != v.current() {
			return i18n.Error("shell.smartart.theSlideContainingTheSmartartHasChanged")
		}
		frame := v.smartArtFrame(d.id)
		if frame == nil {
			return i18n.Error("docview.theSmartartNoLongerExists")
		}
		view := v.view()
		view.Checkpoint()
		if err := d.slide.EditSmartArt(frame, values); err != nil {
			return err
		}
		v.changed(tab)
		return nil
	})
}
