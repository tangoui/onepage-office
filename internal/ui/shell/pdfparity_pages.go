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
	operation  string
	open       bool
	choice     string
	title      string
	bookmark   string
	bookmarkOp string
	deskew     pdfDeskewDialog
}

type pdfDeskewDialog struct {
	all, automatic bool
	page           int
	angle          string
	source, image  *image.RGBA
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
			v.pageAdjust = pdfPageAdjustments{operation: "pageSize", open: true, choice: "a4"}
		}},
		{"splitPage", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "splitPage", open: true, choice: "vertical"}
		}},
		{"outline", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "outline", open: true, bookmarkOp: "add"}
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
					bindField(c, &d.choice, func(signal *ui.Signal[string]) *ui.SelectW {
						// TODO(signals-field)
						return ui.Select(c, signal, []ui.Option{{Value: "a4", Label: "A4"}, {Value: "a3", Label: "A3"}, {Value: "letter", Label: "Letter"}}).A11yLabel(title)
					})
				case "splitPage":
					bindField(c, &d.choice, func(signal *ui.Signal[string]) *ui.RadioGroupW {
						// TODO(signals-field)
						return ui.RadioGroup(c, signal, []ui.Option{{Value: "vertical", Label: i18n.T("pdf.parity.splitLeftRight")},
							{Value: "horizontal", Label: i18n.T("pdf.parity.splitTopBottom")}})
					})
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
				size := map[string][2]float64{"a4": {595.28, 841.89}, "a3": {841.89, 1190.55}, "letter": {612, 792}}[d.choice]
				err = v.Session.ResizePages(v.SelectedPages(), size[0], size[1])
			case "splitPage":
				err = v.Session.SplitPage(v.Current+1, d.choice == "vertical")
			case "deskew":
				angle, valid := pdfDeskewAngle(d.choice)
				if !valid {
					widget.Toast(i18n.T("pdf.parity.deskewAngle"))
					return false
				}
				return s.runPDFRewrite(v, title, false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					pages := []engine.DeskewPage{{Page: d.deskew.page, Angle: angle}}
					if d.deskew.all {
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
				d.choice = strconv.FormatFloat(angle, 'f', 1, 64)
			}
		}
		angle := i18n.T("pdf.parity.deskewAngle")
		if bindField(c, &d.choice, func(signal *ui.Signal[string]) *ui.InputW {
			// TODO(signals-field)
			return ui.Input(c, signal).A11yLabel(angle).Placeholder(angle).Layout(layout.Grow(1))
		}).Changed() {
			p.automatic = false
		}
	}, layout.Gap(8))
	bindField(c, &p.all, func(signal *ui.Signal[bool]) *ui.CheckboxW {
		// TODO(signals-field)
		return ui.Checkbox(c, i18n.T("word.print.allPages"), signal)
	})
	if p.source == nil {
		return
	}
	if p.image == nil || p.angle != d.choice {
		p.angle = d.choice
		p.image = p.source
		if angle, valid := pdfDeskewAngle(d.choice); valid && angle != 0 {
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
	bindField(c, &d.bookmarkOp, func(signal *ui.Signal[string]) *ui.SelectW {
		// TODO(signals-field)
		return ui.Select(c, signal, choices).A11yLabel(i18n.T("pdf.parity.bookmarkAction"))
	})
	if d.bookmarkOp != "add" {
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
	if d.bookmarkOp == "add" || d.bookmarkOp == "child" || d.bookmarkOp == "rename" {
		bindField(c, &d.title, func(signal *ui.Signal[string]) *ui.InputW {
			// TODO(signals-field)
			return ui.Input(c, signal).A11yLabel(i18n.T("pdf.parity.bookmarkTitle")).Placeholder(i18n.T("pdf.parity.bookmarkTitle"))
		})
	}
}

func (s *Shell) editPDFBookmark(v *pdfDocument, d *pdfPageAdjustments) bool {
	title := strings.TrimSpace(d.title)
	if (d.bookmarkOp == "add" || d.bookmarkOp == "child" || d.bookmarkOp == "rename") && title == "" {
		widget.Toast(i18n.T("pdf.parity.bookmarkTitle"))
		return false
	}
	edit := engine.BookmarkEdit{Operation: d.bookmarkOp, Title: title, Page: v.Current}
	if d.bookmarkOp != "add" {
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
