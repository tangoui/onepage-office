package shell

import (
	"context"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/widget"
)

var pdfInkColors = []color.NRGBA{
	defaultPDFInk, {R: 43, G: 108, B: 240, A: 255}, {R: 31, G: 157, B: 85, A: 255},
	{R: 255, G: 138, A: 255}, {R: 17, G: 24, B: 39, A: 255}, {R: 139, G: 92, B: 246, A: 255},
}
var pdfInkNames = i18n.ByLocale(func() []string {
	return []string{i18n.T("pdf.right.red"), i18n.T("pdf.right.blue"), i18n.T("pdf.right.green"), i18n.T("pdf.right.orange"), i18n.T("pdf.right.black"), i18n.T("pdf.right.purple")}
})
var pdfHighlightColors = []color.NRGBA{{R: 255, G: 214, A: 107}, {G: 180, B: 42, A: 56}, {R: 93, G: 135, B: 255, A: 71}, {R: 245, G: 63, B: 140, A: 64}, {R: 255, G: 125, A: 77}}
var pdfHighlightNames = i18n.ByLocale(func() []string {
	return []string{i18n.T("pdf.right.yellow"), i18n.T("pdf.right.green"), i18n.T("pdf.right.blue"), i18n.T("pdf.right.pink"), i18n.T("pdf.right.orange")}
})
var pdfFillColors = []color.NRGBA{{}, {R: 255, G: 214, A: 64}, {R: 93, G: 135, B: 255, A: 46}, {R: 229, G: 72, B: 77, A: 38}}

func (s *Shell) drawPDFProperties(c *ui.Context, v *pdfDocument, width float32) {
	for _, a := range v.annotations {
		if a.ID == v.SelectedAnnot {
			s.drawPDFAnnotProperties(c, v, a, width)
			return
		}
	}
	s.drawPDFInfo(c, v, width)
}

func (s *Shell) pdfColorChoices(c *ui.Context, colors []color.NRGBA, names []string, selected color.NRGBA, apply func(color.NRGBA)) {
	p := s.palette()
	for i, col := range colors {
		box := ui.Div(c, layout.Size(20, 20)).Bg(col).Radius(10).Border(2, p.Panel)
		if col == selected {
			box.Border(2, p.Accent)
		}
		if buttonHit(c, box, names[i], false, col).Clicked {
			apply(col)
			widget.Changed(c)
		}
	}
}

func (s *Shell) drawPDFAnnotProperties(c *ui.Context, v *pdfDocument, a pdfAnnotation, width float32) {
	if a.Type == "redact" {
		s.drawPDFRedactionProperties(c, v, a, width)
		return
	}
	p := s.palette()
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
	ui.Key(c, a.ID, func() {
		ui.Scroll(c, func() {
			ui.Row(c, func() {
				label(c, pdfAnnotLabels()[a.Type], 11.5, p.Ink3)
				if a.Resolved {
					label(c, i18n.T("pdf.right.done"), 10, p.OK)
				}
			}, layout.Gap(6))
			ui.Column(c, func() {
				if a.Type != "image" && a.Type != "link" {
					colors, names := pdfInkColors, pdfInkNames()
					if a.Type == "highlight" {
						colors, names = pdfHighlightColors, pdfHighlightNames()
					}
					ui.Row(c, func() {
						label(c, i18n.T("word.appearance.color"), 12, p.Ink2).Layout(layout.W(49))
						s.pdfColorChoices(c, colors, names, a.Color, func(col color.NRGBA) { a.Color = col; s.updatePDFAnnot(v, a) })
					}, layout.Gap(6), layout.Middle())
				}
				opacity := a.Opacity * 100
				s.pdfPropertySlider(c, i18n.T("pdf.right.opacity"), opacity, 20, 100, 5, fmt.Sprintf("%.0f%%", opacity), func(value float64) { a.Opacity = value / 100; s.updatePDFAnnot(v, a) })
				switch a.Type {
				case "ink", "rect", "ellipse", "line", "arrow":
					stroke := a.Width
					s.pdfPropertySlider(c, i18n.T("pdf.right.thickness"), stroke, 1, 10, 1, fmt.Sprintf(i18n.T("pdf.right.pt"), stroke), func(value float64) { a.Width = value; s.updatePDFAnnot(v, a) })
				}
				if a.Type == "rect" || a.Type == "ellipse" {
					value := "0"
					for i, col := range pdfFillColors {
						if col == a.Fill {
							value = strconv.Itoa(i)
						}
					}
					s.pdfPropertySelect(c, i18n.T("ribbon.toolbar.fill"), value, []ui.Option{{Value: "0", Label: i18n.T("pdf.right.noFill")}, {Value: "1", Label: i18n.T("word.appearance.lightYellow")}, {Value: "2", Label: i18n.T("word.appearance.lightBlue")}, {Value: "3", Label: i18n.T("word.watermark.lightRed")}}, func(value string) { i, _ := strconv.Atoi(value); a.Fill = pdfFillColors[i]; s.updatePDFAnnot(v, a) })
				}
				if a.Type == "text" {
					value := fmt.Sprintf("%.0f", a.FontSize)
					if a.FontSize == 0 {
						value = "10"
					}
					s.pdfPropertySelect(c, i18n.T("ribbon.toolbar.fontSize"), value, []ui.Option{{Value: "10", Label: i18n.T("pdf.right.small")}, {Value: "12", Label: i18n.T("pdf.right.medium")}, {Value: "17", Label: i18n.T("pdf.right.large")}, {Value: "24", Label: i18n.T("pdf.right.extraLarge")}}, func(value string) { a.FontSize, _ = strconv.ParseFloat(value, 64); s.updatePDFAnnot(v, a) })
				}
				if a.Type == "link" && ui.Button(c, i18n.T("pdf.annot.editLink")).Clicked() {
					s.editPDFAnnot(v, a, "link")
					widget.Changed(c)
				}
				ui.Row(c, func() { label(c, i18n.T("shell.properties.author"), 12, p.Ink3); label(c, a.Author, 12, p.Ink2) }, layout.Gap(18), layout.Middle())
				if a.Type != "note" && a.Contents != "" {
					ui.Column(c, func() { label(c, "“"+a.Contents+"”", 12, p.Ink2) }, layout.Pad(8)).Bg(p.Panel2).Radius(6)
				}
				pdfDeskTitle(c, i18n.T("pdf.export.comment"), p)
				comment := a.Comment
				if a.Type == "note" {
					comment = a.Contents
				}
				field := bindField(c, &comment, func(signal *ui.Signal[string]) *ui.TextAreaW {
					// TODO(signals-field)
					return ui.TextArea(c, signal).A11yLabel(i18n.T("pdf.export.comment")).Placeholder(i18n.T("pdf.right.writeSomething")).Rows(3)
				})
				v.annotationFieldFocused = field.Focused()
				if field.Changed() {
					if a.Type == "note" {
						a.Contents = comment
					} else {
						a.Comment = comment
					}
					s.updatePDFAnnot(v, a)
				}
				for _, reply := range a.Replies {
					ui.Column(c, func() {
						label(c, reply.Author, 12, p.Ink).Strong()
						ui.Text(c, reply.Text).Size(12).Color(p.Ink2)
						if !reply.Modified.IsZero() {
							label(c, reply.Modified.Local().Format("2006-01-02 15:04"), 10.5, p.Ink3)
						}
					}, layout.Gap(3), layout.Pad(8)).Bg(p.Panel2).Radius(6)
				}
				draft := s.pdfReplyDraft
				reply := ui.Input(c, draft).A11yLabel(i18n.T("word.review.reply")).Placeholder(i18n.T("pdf.right.replyPressEnterToSend"))
				v.annotationFieldFocused = v.annotationFieldFocused || reply.Focused()
				if reply.Submitted() && strings.TrimSpace(draft.Peek()) != "" {
					s.addPDFReply(v, a, strings.TrimSpace(draft.Peek()))
					draft.Set("")
				}
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("ribbon.toolbar.delete")).Danger().Clicked() {
						s.deletePDFAnnot(v, a.ID)
					}
					status := i18n.T("pdf.annot.markAsDone")
					if a.Resolved {
						status = i18n.T("word.review.reopen")
					}
					if ui.Button(c, status).Clicked() {
						a.Resolved = !a.Resolved
						s.updatePDFAnnot(v, a)
					}
					ui.Div(c, layout.Grow(1))
					if ui.Button(c, i18n.T("pdf.advanced.done")).Clicked() {
						v.SelectedAnnot = ""
						widget.Changed(c)
					}
				}, layout.Gap(8), layout.Middle())
			}, layout.Gap(10))
		}, layout.W(width-1), layout.Shrink(0), layout.PadVH(10, 12), layout.Gap(8)).Bg(p.Panel)
	})
}

// pdfPropertySignal keeps a control draft tied to its property row. The model
// supplies the current value again after selection changes, undo or a failed edit.
func pdfPropertySignal[T comparable](c *ui.Context, title string, value T) *ui.Signal[T] {
	var signal *ui.Signal[T]
	ui.Scope(c, "pdf-property:"+title, func() {
		signal = ui.UseSignal(c, value)
	})
	if signal.Peek() != value {
		signal.Set(value)
	}
	return signal
}

func (s *Shell) pdfPropertySlider(c *ui.Context, title string, value float64, low, high, step float64, readout string, apply func(float64)) {
	p := s.palette()
	ui.Row(c, func() {
		label(c, title, 12, p.Ink2).Layout(layout.W(54))
		signal := pdfPropertySignal(c, title, value)
		if ui.Slider(c, signal, low, high).Step(step).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(20)).Changed() {
			apply(signal.Peek())
			widget.Changed(c)
		}
		label(c, readout, 11, p.Ink3).NoWrap().Layout(layout.W(37), layout.Margin(geom.Insets{Left: 4}))
	}, layout.Gap(5), layout.Middle())
}

func (s *Shell) pdfPropertySelect(c *ui.Context, title string, value string, options []ui.Option, apply func(string)) {
	ui.Row(c, func() {
		label(c, title, 12, s.palette().Ink2).Layout(layout.W(64))
		signal := pdfPropertySignal(c, title, value)
		if ui.Select(c, signal, options).A11yLabel(title).Layout(layout.W(110)).Changed() {
			apply(signal.Peek())
			widget.Changed(c)
		}
	}, layout.Middle())
}

func (s *Shell) drawPDFToolOptions(c *ui.Context, v *pdfDocument) {
	tool := pdfTool(v)
	hint := map[string]string{
		"pen": i18n.T("pdf.right.dragToDrawFreehandReleaseAndDragAgain"), "rect": i18n.T("pdf.right.dragToDrawARectangle"), "ellipse": i18n.T("pdf.right.dragToDrawAnOval"),
		"line": i18n.T("pdf.right.dragToDrawALineHoldShiftFor"), "arrow": i18n.T("pdf.right.dragToDrawAnArrow"), "text": i18n.T("pdf.right.clickThePageAndStartTyping"),
		"crop":   i18n.T("pdf.right.dragToSelectTheAreaToKeepYou"),
		"redact": i18n.T("pdf.right.dragAroundTheContentToHideThenSelect"),
		"img":    i18n.T("pdf.right.clickThePageToPlaceThePicture"), "link": i18n.T("pdf.right.dragToDrawTheLinkAreaThenEnter"), "st": i18n.T("pdf.right.dragOverTextToStrikeItThrough"),
	}[tool]
	if hint == "" {
		return
	}
	p := s.palette()
	ui.Column(c, func() {
		label(c, pdfToolTitle(tool)+i18n.T("pdf.right.tools"), 11.5, p.Ink3)
		switch tool {
		case "pen", "rect", "ellipse", "line", "arrow", "text":
			if v.toolInk.A == 0 {
				v.toolInk = defaultPDFInk
			}
			ui.Row(c, func() {
				label(c, i18n.T("word.appearance.color"), 12, p.Ink2).Layout(layout.W(49))
				s.pdfColorChoices(c, pdfInkColors, pdfInkNames(), v.toolInk, func(col color.NRGBA) { v.toolInk = col })
			}, layout.Gap(6), layout.Middle())
			if tool != "text" {
				if v.toolWidth == 0 {
					v.toolWidth = 2
				}
				s.pdfPropertySlider(c, i18n.T("pdf.right.thickness"), v.toolWidth, 1, 10, 1, fmt.Sprintf(i18n.T("pdf.right.pt"), v.toolWidth), func(value float64) { v.toolWidth = value })
			}
		}
		ui.Column(c, func() { label(c, hint, 12, p.Ink3) }, layout.Pad(8)).Bg(p.Panel2).Radius(6)
	}, layout.PadVH(10, 12), layout.Gap(8))
}

func (s *Shell) findSelectedPDFAnnot(v *pdfDocument) (pdfAnnotation, bool) {
	for _, a := range v.annotations {
		if a.ID == v.SelectedAnnot {
			return a, true
		}
	}
	return pdfAnnotation{Annot: engine.Annot{}}, false
}

func (s *Shell) drawPDFInfoDialog(c *ui.Context, v *pdfDocument) {
	if !v.infoOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("shell.properties.documentProperties"), OK: i18n.T("shell.commands.close"), NoCancel: true, Width: 450, Centered: true, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			for _, f := range [][2]string{{i18n.T("menubar.file"), s.ws.Active().Title}, {i18n.T("shell.properties.title"), v.Metadata.Title}, {i18n.T("shell.properties.author"), v.Metadata.Author}, {i18n.T("pdf.right.theme"), v.Metadata.Subject}, {i18n.T("word.commands.pages"), fmt.Sprint(len(v.Sizes))}, {i18n.T("pdf.createdWith"), v.Metadata.Producer}} {
				ui.Row(c, func() {
					label(c, f[0], 13, p.Ink3).Layout(layout.W(76))
					label(c, f[1], 13, p.Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
				}, layout.Gap(8), layout.Middle())
			}
		}, layout.Pad(16), layout.Gap(10))
	}}, &v.infoOpen)
}

func pdfToolTitle(tool string) string {
	if tool == "crop" {
		return i18n.T("ribbon.toolbar.crop")
	}
	return pdfTools()[tool]
}

func (s *Shell) addPDFReply(v *pdfDocument, parent pdfAnnotation, reply string) {
	if _, err := v.Session.AddAnnot(context.Background(), parent.page, engine.Annot{
		Type: "note", Author: i18n.T("docview.me"), Contents: reply, Rect: parent.Rect, ReplyTo: parent.ID, Color: parent.Color,
	}); err != nil {
		widget.Toast(err.Error())
		return
	}
	s.refreshPDFAnnots(v)
}
