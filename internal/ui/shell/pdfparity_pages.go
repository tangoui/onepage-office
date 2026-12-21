package shell

import (
	"context"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfPageAdjustments struct {
	operation    string
	open         bool
	bookmark     string
	deskew       pdfDeskewDialog
	bookmarkForm *ui.Signal[pdfPageAdjustmentsBookmarkFormValues]
	choiceState  *ui.Signal[string]
}

type pdfPageAdjustmentsBookmarkFormValues struct {
	bookmarkOp string
	title      string
}

func (d *pdfPageAdjustments) choiceSignal() *ui.Signal[string] {
	return formSignal(&d.choiceState)
}

func (d *pdfPageAdjustments) bookmarkOpSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.bookmarkForm), func(v *pdfPageAdjustmentsBookmarkFormValues) *string { return &v.bookmarkOp })
}

func (d *pdfPageAdjustments) titleSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.bookmarkForm), func(v *pdfPageAdjustmentsBookmarkFormValues) *string { return &v.title })
}

type pdfDeskewDialog struct {
	automatic     bool
	page          int
	angle         string
	source, image *image.RGBA
	allState      *ui.Signal[bool]
}

func (d *pdfDeskewDialog) allSignal() *ui.Signal[bool] {
	return formSignal(&d.allState)
}

func (s *Shell) registerPDFParityPages(add func(command.Command)) {
	for _, item := range []struct {
		action string
		run    func(*pdfDocument)
	}{
		{"importPages", s.insertPDFFile},
		{"replacePages", func(v *pdfDocument) { s.choosePDFPageSource(v, true) }},
		{"importOutline", func(v *pdfDocument) { s.choosePDFPageSource(v, false) }},
		{"reversePages", func(v *pdfDocument) { s.applyPDFPageOp(v, v.Session.ReversePages()) }},
		{"pageSize", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "pageSize", open: true, choiceState: ui.NewSignal[string]("a4")}
		}},
		{"splitPage", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "splitPage", open: true, choiceState: ui.NewSignal[string]("vertical")}
		}},
		{"outline", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "outline", open: true, bookmarkForm: ui.NewSignal(pdfPageAdjustmentsBookmarkFormValues{bookmarkOp: "add"})}
		}},
		{"deskew", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "deskew", open: true, deskew: pdfDeskewDialog{page: v.Current}}
		}},
	} {
		add(command.Command{ID: "pd:parity:" + item.action, Label: i18n.T("pdf.parity." + item.action),
			Enabled: func() bool {
				return s.pdfEditable() && (item.action != "reversePages" || len(s.activePDF().Sizes) > 1)
			},
			Run: func(string) { item.run(s.activePDF()) },
		})
	}
}

func (s *Shell) choosePDFPageSource(v *pdfDocument, replace bool) {
	if s.opener == nil {
		return
	}
	sources, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(sources) == 0 {
		return
	}
	if replace {
		err = v.Session.ReplacePages(v.SelectedPages(), sources[0])
	} else {
		err = v.Session.ImportBookmarks(sources[0])
	}
	s.applyPDFPageOp(v, err)
}

func (s *Shell) drawPDFPageAdjustments(c *ui.Context, v *pdfDocument) {
	d := &v.pageAdjust
	if !d.open {
		return
	}
	title := i18n.T("pdf.parity." + d.operation)
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 430, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch d.operation {
				case "pageSize":
					ui.Select(c, d.choiceSignal(), []ui.Option{{Value: "a4", Label: "A4"}, {Value: "a3", Label: "A3"}, {Value: "letter", Label: "Letter"}}).A11yLabel(title).Changed()
				case "splitPage":
					ui.RadioGroup(c, d.choiceSignal(), []ui.Option{{Value: "vertical", Label: i18n.T("pdf.parity.splitLeftRight")},
						{Value: "horizontal", Label: i18n.T("pdf.parity.splitTopBottom")}}).Changed()
				case "deskew":
					s.drawPDFDeskew(c, v, d)
				case "outline":
					s.drawPDFBookmarkFields(c, v, d)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			var err error
			switch d.operation {
			case "pageSize":
				size := map[string][2]float64{"a4": {595.28, 841.89}, "a3": {841.89, 1190.55}, "letter": {612, 792}}[d.choiceSignal().Peek()]
				err = v.Session.ResizePages(v.SelectedPages(), size[0], size[1])
			case "splitPage":
				err = v.Session.SplitPage(v.Current+1, d.choiceSignal().Peek() == "vertical")
			case "deskew":
				angle, valid := pdfDeskewAngle(d.choiceSignal().Peek())
				if !valid {
					widget.Toast(i18n.T("pdf.parity.deskewAngle"))
					return false
				}
				return s.runPDFRewrite(v, title, false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					pages := []engine.DeskewPage{{Page: d.deskew.page, Angle: angle}}
					if d.deskew.allSignal().Peek() {
						pages = make([]engine.DeskewPage, doc.PageCount())
						for page := range pages {
							value := angle
							if d.deskew.automatic && page != d.deskew.page {
								var err error
								value, err = engine.DetectDeskew(ctx, doc, page)
								if err != nil {
									return nil, err
								}
							}
							pages[page] = engine.DeskewPage{Page: page, Angle: value}
						}
					}
					return engine.ApplyDeskew(ctx, doc, pages)
				})
			case "outline":
				return s.editPDFBookmark(v, d)
			}
			s.applyPDFPageOp(v, err)
			return err == nil
		}}, &d.open)
}

func pdfDeskewAngle(value string) (float64, bool) {
	angle, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return angle, err == nil && !math.IsNaN(angle) && math.Abs(angle) <= 15
}

func (s *Shell) drawPDFDeskew(c *ui.Context, v *pdfDocument, d *pdfPageAdjustments) {
	p := &d.deskew
	ctx := context.Background()
	if p.source == nil {
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			p.source, err = doc.Render(ctx, p.page, 0.65, engine.RenderOpt{Annotations: true, MaxPixels: 350_000})
			return err
		})
		if err != nil {
			ui.Text(c, err.Error())
		}
	}
	ui.Row(c, func() {
		if ui.Button(c, i18n.T("pdf.parity.detectDeskew")).Clicked() {
			var angle float64
			err := v.Session.WithDoc(func(doc engine.Doc) error {
				var err error
				angle, err = engine.DetectDeskew(ctx, doc, p.page)
				return err
			})
			if err != nil {
				widget.Toast(err.Error())
			} else {
				p.automatic = true
				d.choiceSignal().Set(strconv.FormatFloat(angle, 'f', 1, 64))
			}
		}
		angle := i18n.T("pdf.parity.deskewAngle")
		if ui.Input(c, d.choiceSignal()).A11yLabel(angle).Placeholder(angle).Layout(layout.Grow(1)).Changed() {
			p.automatic = false
		}
	}, layout.Gap(8))
	ui.Checkbox(c, i18n.T("word.print.allPages"), p.allSignal()).Changed()
	if p.source == nil {
		return
	}
	if p.image == nil || p.angle != d.choiceSignal().Peek() {
		p.angle = d.choiceSignal().Peek()
		p.image = p.source
		if angle, valid := pdfDeskewAngle(d.choiceSignal().Peek()); valid && angle != 0 {
			p.image = engine.DeskewPreview(p.source, angle)
		}
	}
	bounds := p.image.Bounds()
	scale := min(float32(390)/float32(bounds.Dx()), float32(365)/float32(bounds.Dy()))
	ui.Row(c, func() {
		ui.Image(c, p.image).Width(float32(bounds.Dx()) * scale).Height(float32(bounds.Dy()) * scale)
	}, layout.Center())
}

func (s *Shell) drawPDFBookmarkFields(c *ui.Context, v *pdfDocument, d *pdfPageAdjustments) {
	choices := []ui.Option{{Value: "add", Label: i18n.T("pdf.parity.addBookmark")}}
	if len(v.Outline) != 0 {
		for _, item := range []struct{ value, label string }{
			{"child", "addChildBookmark"}, {"position", "bookmarkCurrentView"},
			{"rename", "renameBookmark"}, {"delete", "deleteBookmark"},
			{"up", "bookmarkUp"}, {"down", "bookmarkDown"}, {"promote", "bookmarkPromote"}, {"demote", "bookmarkDemote"},
		} {
			choices = append(choices, ui.Option{Value: item.value, Label: i18n.T("pdf.parity." + item.label)})
		}
	}
	ui.Select(c, d.bookmarkOpSignal(), choices).A11yLabel(i18n.T("pdf.parity.bookmarkAction")).Changed()
	if d.bookmarkOpSignal().Peek() != "add" {
		ui.Scroll(c, func() {
			ui.Column(c, func() {
				var visit func([]engine.OutlineItem, string, int)
				visit = func(items []engine.OutlineItem, prefix string, depth int) {
					for i, bookmark := range items {
						path := prefix + strconv.Itoa(i)
						ui.Key(c, path, func() {
							row := ui.Row(c, func() {
								ui.Text(c, bookmark.Title).Ellipsis()
							}, layout.PadSE(0, 6, 8+float32(depth)*14), layout.Middle(), layout.H(28)).Radius(5)
							if d.bookmark == path {
								row.Bg(s.palette().Panel2)
							}
							if buttonHit(c, row, bookmark.Title, false, s.palette().Hover).Clicked {
								d.bookmark = path
							}
						})
						visit(bookmark.Children, path+"/", depth+1)
					}
				}
				visit(v.Outline, "", 0)
			})
		}, layout.H(132))
	}
	if d.bookmarkOpSignal().Peek() == "add" || d.bookmarkOpSignal().Peek() == "child" || d.bookmarkOpSignal().Peek() == "rename" {
		ui.Input(c, d.titleSignal()).A11yLabel(i18n.T("pdf.parity.bookmarkTitle")).Placeholder(i18n.T("pdf.parity.bookmarkTitle")).Changed()
	}
}

func (s *Shell) editPDFBookmark(v *pdfDocument, d *pdfPageAdjustments) bool {
	title := strings.TrimSpace(d.titleSignal().Peek())
	if (d.bookmarkOpSignal().Peek() == "add" || d.bookmarkOpSignal().Peek() == "child" || d.bookmarkOpSignal().Peek() == "rename") && title == "" {
		widget.Toast(i18n.T("pdf.parity.bookmarkTitle"))
		return false
	}
	edit := engine.BookmarkEdit{Operation: d.bookmarkOpSignal().Peek(), Title: title, Page: v.Current}
	if d.bookmarkOpSignal().Peek() != "add" {
		for _, part := range strings.Split(d.bookmark, "/") {
			index, err := strconv.Atoi(part)
			if err != nil {
				widget.Toast(i18n.T("pdf.parity.selectBookmark"))
				return false
			}
			edit.Path = append(edit.Path, index)
		}
	}
	if v.Current >= 0 && v.Current < len(v.Layout.Pages) {
		p := v.Layout.Pages[v.Current]
		point := p.DisplayPoint(max(0, min(v.ScrollX-p.X, p.W)), max(0, min(v.ScrollY-p.Y, p.H)))
		edit.Position = engine.Point{X: point.X, Y: point.Y}
	}
	return s.runPDFRewrite(v, i18n.T("pdf.parity.outline"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		return engine.EditPDFBookmark(ctx, doc, edit)
	})
}
