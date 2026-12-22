package shell

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

type wordStyleDialog struct {
	open, create bool
	style        *ui.Signal[docx.Style]
	size         *ui.Signal[string]
}

func (s *Shell) wordStyleMenu(c *ui.Context, v *wordDocument) []widget.MenuItem {
	e := v.editor
	known := make(map[string]bool)
	var items []widget.MenuItem
	apply := func(label, id string) {
		known[id] = true
		items = append(items, widget.MenuItem{Label: label, Disabled: e.Document.Settings.ReadOnly,
			Run: func() { s.applyWordStyle(id); widget.Changed(c) }})
	}
	for _, option := range wordStyleOptions() {
		apply(option.label, option.id)
	}
	if styles := e.Document.Styles; styles != nil {
		for _, id := range slices.Sorted(maps.Keys(styles.ByID)) {
			style := styles.ByID[id]
			if style.Kind == "paragraph" && !known[id] {
				apply(style.Name, id)
			}
		}
	}
	for _, edit := range []struct {
		label  string
		create bool
	}{{"doc.parity.newStyle", true}, {"doc.parity.modifyStyle", false}} {
		items = append(items, widget.MenuItem{Label: i18n.T(edit.label), Disabled: e.Document.Settings.ReadOnly,
			Run: func() { s.openWordStyle(v, edit.create); widget.Changed(c) }})
	}
	items = append(items, widget.MenuItem{Separator: true},
		widget.MenuItem{Label: i18n.T("doc.dropdown.clearStyle"), Disabled: e.Document.Settings.ReadOnly, Run: func() {
			e.FormatParagraphs(func(props *docx.ParaProps) { props.StyleID = "" })
			s.wordChanged(v)
			widget.Changed(c)
		}},
		widget.MenuItem{Label: i18n.T("word.commands.moreStyles"), Run: func() {
			v.wordViewFlags.taskPane, v.wordViewFlags.taskPaneReview = true, false
			widget.Changed(c)
		}})
	return items
}

func (s *Shell) openWordStyle(v *wordDocument, create bool) {
	e := v.editor
	props, font := e.CurrentParagraph(), e.CurrentFont()
	id := props.StyleID
	styles := e.Document.Styles
	if id == "" && styles != nil {
		id = styles.DefaultParagraph
	}
	if id == "" {
		id = "Normal"
	}
	style := docview.BuiltinParagraphStyle(id)
	if styles != nil {
		if found, ok := styles.ByID[id]; ok {
			style = found
		}
	}
	if create {
		// Copy the current formatting and use an identifier independent of the display name.
		for n := 1; ; n++ {
			id := fmt.Sprintf("OnePageStyle%d", n)
			if styles != nil {
				if _, exists := styles.ByID[id]; exists {
					continue
				}
			}
			props.StyleID, font.StyleID = "", ""
			style = docx.Style{ID: id, Kind: "paragraph", BasedOn: "Normal", Next: "Normal", Paragraph: props, Run: font}
			break
		}
	}
	size := style.Run.SizeHalfPt
	if size == 0 {
		size = max(22, font.SizeHalfPt)
	}
	v.styleDialog = wordStyleDialog{open: true, create: create, style: ui.NewSignal(style), size: ui.NewSignal(wordSizeDisplayNumber(size))}
}

func (s *Shell) drawWordStyleDialog(c *ui.Context, v *wordDocument) {
	d := &v.styleDialog
	if !d.open {
		return
	}
	title := i18n.T("doc.parity.modifyStyle")
	if d.create {
		title = i18n.T("doc.parity.newStyle")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordTextSignal(c, i18n.T("doc.parity.styleName"), ui.Field(d.style, func(v *docx.Style) *string { return &v.Name }))
				wordTextSignal(c, i18n.T("ribbon.toolbar.fontSize"), d.size)
				ui.Checkbox(c, i18n.T("ribbon.toolbar.bold"), ui.Field(d.style, func(v *docx.Style) *bool { return &v.Run.Bold })).Changed()
				ui.Checkbox(c, i18n.T("ribbon.toolbar.italic"), ui.Field(d.style, func(v *docx.Style) *bool { return &v.Run.Italic })).Changed()
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			size, err := strconv.ParseFloat(strings.TrimSpace(d.size.Peek()), 64)
			style := d.style.Peek()
			name := strings.TrimSpace(style.Name)
			if name == "" || err != nil || !(size >= 1 && size <= 1638) {
				widget.Toast(i18n.T("m6d.invalidTypeValue"))
				return false
			}
			style.Name = name
			style.Run.SizeHalfPt = int(size*2 + .5)
			style.Run.BoldOff, style.Run.ItalicOff = !style.Run.Bold, !style.Run.Italic
			v.editor.EditParagraphStyle(style)
			s.wordChanged(v)
			return true
		},
	}, &d.open)
}
