package shell

import (
	"fmt"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

type wordProcessDialog struct {
	open   bool
	labels [3]string
}

func (s *Shell) drawWordProcessDialog(c *ui.Context, v *wordDocument) {
	d := &v.processDiagram
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.smartArt"), Width: 425, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				for i := range d.labels {
					wordTextValue(c, fmt.Sprintf(i18n.T("doc.parity.processStep"), i+1), func() string { return d.labels[i] }, func(next string) { d.labels[i] = next })
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			labels := d.labels
			for i := range labels {
				labels[i] = strings.TrimSpace(labels[i])
				if labels[i] == "" {
					widget.Toast(i18n.T("m6d.invalidTypeValue"))
					return false
				}
			}
			diagram, err := v.editor.Document.NewProcessDiagram(labels)
			if err != nil {
				widget.Toast(err.Error())
				return false
			}
			v.editor.InsertInline(diagram)
			s.wordChanged(v)
			return true
		},
	}, &d.open)
}
