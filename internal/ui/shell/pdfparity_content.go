package shell

import (
	"context"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfContentDialog struct {
	open      bool
	tool      string
	page      int
	area      engine.Rect
	table     pdfTableEditor
	textState *ui.Signal[string]
}

func (d *pdfContentDialog) textSignal() *ui.Signal[string] {
	return formSignal(&d.textState)
}

func (s *Shell) registerPDFPageContent(add func(command.Command)) {
	for _, tool := range []string{"addText", "insertTable", "correction"} {
		add(command.Command{ID: "pd:parity:" + tool, Label: i18n.T("pdf.parity." + tool), Enabled: s.pdfEditable,
			Run: func(string) {
				v := s.activePDF()
				v.advanced.editing = false
				s.setPDFTool(v, tool)
			}, Checked: func() bool { return s.pdfEditable() && pdfTool(s.activePDF()) == tool },
		})
	}
}

func (s *Shell) finishPDFPageContent(v *pdfDocument, g *pdfGesture) bool {
	switch g.tool {
	case "addText", "insertTable", "correction":
	default:
		return false
	}
	w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
	area := pdfRect(g.start, g.end)
	if g.tool == "addText" || g.tool == "insertTable" && g.start == g.end {
		area.Max = engine.Point{X: area.Min.X + 220, Y: area.Min.Y + 90}
	}
	area.Min.X, area.Min.Y = max(0, area.Min.X), max(0, area.Min.Y)
	area.Max.X, area.Max.Y = min(w, area.Max.X), min(h, area.Max.Y)
	if area.Max.X-area.Min.X < 6 || area.Max.Y-area.Min.Y < 6 {
		return true
	}
	if g.tool == "correction" {
		if v.correctionInk.A == 0 {
			s.insertPDFPageContent(v, g.page, engine.PageContent{Bounds: area, Whiteout: true})
		} else {
			s.runPDFRewrite(v, "", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
				return engine.AddPDFGraphic(ctx, doc, g.page, engine.Graphic{
					Shape: "rect", Width: 1, Filled: true, From: area.Min, To: area.Max, Color: v.correctionInk,
				})
			})
		}
	} else if g.tool == "insertTable" {
		s.openPDFTableEditor(v, g.page, engine.PDFTable{Bounds: area, Rows: 3, Columns: 3}, 0, 0)
	} else {
		v.contentDialog = pdfContentDialog{open: true, tool: g.tool, page: g.page, area: area}
	}
	return true
}

func (s *Shell) insertPDFPageContent(v *pdfDocument, page int, content engine.PageContent) bool {
	if err := v.Session.Rewrite(context.Background(), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.AddPageContent(ctx, doc, page, content)
	}); err != nil {
		widget.Toast(err.Error())
		return false
	}
	s.applyPDFPageOp(v, nil)
	return true
}

func (s *Shell) drawPDFPageContent(c *ui.Context, v *pdfDocument) {
	d := &v.contentDialog
	if !d.open {
		return
	}
	if d.tool == "insertTable" {
		s.drawPDFTableEditor(c, v, d)
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.parity." + d.tool), Width: 400, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Input(c, d.textSignal()).A11yLabel(i18n.T("word.insert.content")).Placeholder(i18n.T("word.insert.content")).Changed()
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			content := engine.PageContent{Bounds: d.area, Text: strings.TrimSpace(d.textSignal().Peek())}
			if content.Text == "" {
				return false
			}
			if !s.insertPDFPageContent(v, d.page, content) {
				return false
			}
			s.setPDFTool(v, "select")
			return true
		}}, &d.open)
}
