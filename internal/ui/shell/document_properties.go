package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"
)

type documentProperties struct {
	open              bool
	doc               *workspace.Doc
	summary, original opc.Properties
	info              [][2]string
	set               func(opc.Properties) error
}

func (s *Shell) openDocumentProperties() {
	doc := s.ws.Active()
	state := documentProperties{open: true, doc: doc}
	info, _ := os.Stat(doc.Path)
	location, size, modified := "—", "—", "—"
	if info != nil {
		location, size, modified = filepath.Dir(doc.Path), historySize(info.Size()), propertyTime(info.ModTime())
	}
	created := "—"
	var extras [][2]string
	var err error
	switch v := doc.Payload.(type) {
	case *wordDocument:
		if v.editor == nil {
			return
		}
		state.summary, err = v.editor.Document.Properties()
		state.set = v.editor.Document.SetProperties
		extras = [][2]string{{i18n.T("word.commands.words"), fmt.Sprint(v.editor.WordCount().Words)}, {i18n.T("word.commands.pages"), fmt.Sprint(len(v.editor.Layout.Pages))}}
	case *pptDocument:
		state.summary, err = v.p.Properties()
		state.set = v.p.SetProperties
	case *xlsDocument:
		if !strings.EqualFold(filepath.Ext(doc.Path), ".csv") {
			state.summary, err = v.book.Properties()
			state.set = v.book.SetProperties
		}
	case *pdfDocument:
		state.summary, err = v.Session.Properties(context.Background())
		state.set = v.Session.SetProperties
		if meta := v.Session.Doc().Metadata(); !meta.Created.IsZero() {
			created = propertyTime(meta.Created)
		}
	default:
		return
	}
	if err != nil {
		widget.Toast(i18n.T("shell.properties.couldnTReadDocumentProperties") + err.Error())
		return
	}
	state.original = state.summary
	state.info = append([][2]string{{i18n.T("shell.properties.name"), doc.Title}, {i18n.T("word.commands.position"), location}, {i18n.T("ribbon.toolbar.size"), size}, {i18n.T("shell.properties.created"), created}, {i18n.T("shell.properties.modified"), modified}}, extras...)
	s.properties = state
}

func propertyTime(t time.Time) string {
	return t.Local().Format(i18n.T("shell.properties.jan220061504"))
}

func (s *Shell) drawDocumentProperties(c *ui.Context) {
	state, p := &s.properties, s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("shell.properties.documentProperties"), Width: 440, Centered: true, Tabs: []string{i18n.T("ribbon.toolbar.general"), i18n.T("shell.properties.summary")}, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				if tab == 0 {
					for _, item := range state.info {
						ui.Row(c, func() {
							label(c, item[0], 13, p.Ink3).Layout(layout.W(80), layout.Shrink(0))
							label(c, item[1], 13, p.Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
						}, layout.Gap(10), layout.Middle())
					}
					return
				}
				fields := []struct {
					name  string
					value *string
				}{
					{i18n.T("shell.properties.title"), &state.summary.Title}, {i18n.T("shell.properties.author"), &state.summary.Author},
					{i18n.T("shell.properties.company"), &state.summary.Company}, {i18n.T("shell.properties.keywords"), &state.summary.Keywords},
				}
				for _, field := range fields {
					ui.Row(c, func() {
						label(c, field.name, 13, p.Ink2).Layout(layout.W(80), layout.Shrink(0))
						bindField(c, field.value, func(signal *ui.Signal[string]) *ui.InputW {
							// TODO(signals-field)
							return ui.Input(c, signal).A11yLabel(field.name).Disabled(state.set == nil).Layout(layout.H(29), layout.Grow(1), layout.MinW(0))
						})
					}, layout.Gap(10), layout.Middle())
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if state.set == nil || state.summary == state.original {
				return true
			}
			if err := state.set(state.summary); err != nil {
				widget.Toast(i18n.T("shell.properties.couldnTSaveDocumentProperties") + err.Error())
				return false
			}
			state.doc.Dirty = true
			if state.doc.Path != "" && state.doc == s.ws.Active() {
				s.saveActiveDocument(false)
			}
			return true
		},
	}, &state.open)
}
