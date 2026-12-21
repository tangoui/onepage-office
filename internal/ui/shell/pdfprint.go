package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	sysprint "github.com/tangoui/tango/sys/print"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/ui/widget"
)

type pdfPrintView struct {
	open, gray, landscape, busy bool
	rangeMode                   string
	images                      map[int]*image.RGBA
	pending                     map[int]bool
	form                        *ui.Signal[pdfPrintViewFormValues]
}

type pdfPrintViewFormValues struct {
	copies string
	custom string
}

func (d *pdfPrintView) copiesSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfPrintViewFormValues) *string { return &v.copies })
}

func (d *pdfPrintView) customSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.form), func(v *pdfPrintViewFormValues) *string { return &v.custom })
}

func (s *Shell) openPDFPrint(v *pdfDocument, pages []int) {
	if !v.Session.Security().Print {
		widget.Toast(i18n.T("pdf.print.thisDocumentDoesNotAllowPrinting"))
		return
	}
	v.printView = pdfPrintView{open: true, rangeMode: i18n.T("word.print.allPages"), images: make(map[int]*image.RGBA), pending: make(map[int]bool), form: ui.NewSignal(pdfPrintViewFormValues{copies: "1"})}
	if len(pages) > 0 {
		v.printView.rangeMode = i18n.T("word.print.custom")
		values := make([]string, len(pages))
		for i, p := range pages {
			values[i] = strconv.Itoa(p)
		}
		v.printView.customSignal().Set(strings.Join(values, ","))
	}
}

func (v *pdfDocument) printPages() []int {
	switch v.printView.rangeMode {
	case i18n.T("word.print.custom"):
		return parsePDFRange(v.printView.customSignal().Peek(), len(v.Sizes))
	case i18n.T("word.watermark.currentPage"):
		return []int{v.Current + 1}
	}
	pages := make([]int, len(v.Sizes))
	for i := range pages {
		pages[i] = i + 1
	}
	return pages
}

func (s *Shell) printPDF(ctx context.Context, v *pdfDocument, pages []int, gray, landscape bool, copies int) error {
	data, err := s.buildPrintPDF(ctx, v, pages, gray, landscape)
	if err != nil {
		return err
	}
	if s.pdf.print == nil {
		return sysprint.ErrUnsupported
	}
	return s.pdf.print(data, copies)
}

func (s *Shell) buildPrintPDF(ctx context.Context, v *pdfDocument, pages []int, gray, landscape bool) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New(i18n.T("word.print.thereAreNoPagesToPrint"))
	}
	dir, err := os.MkdirTemp("", "onepage-office-print-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "print.pdf")
	if gray {
		files := make([]string, 0, len(pages))
		for _, page := range pages {
			img, err := renderPrintPage(ctx, v, page-1, 4.0/3)
			if err != nil {
				return nil, err
			}
			mono := image.NewGray(img.Bounds())
			draw.Draw(mono, mono.Bounds(), img, img.Bounds().Min, draw.Src)
			raw, err := sysprint.ImagePDF(mono)
			if err != nil {
				return nil, err
			}
			path := filepath.Join(dir, fmt.Sprintf("%d.pdf", page))
			if err := os.WriteFile(path, raw, 0600); err != nil {
				return nil, err
			}
			files = append(files, path)
		}
		if err := ops.Merge(ctx, out, files...); err != nil {
			return nil, err
		}
	} else if len(pages) == len(v.Sizes) {
		if err := v.Session.WriteCopy(ctx, out); err != nil {
			return nil, err
		}
	} else {
		input := filepath.Join(dir, "source.pdf")
		if err := v.Session.WriteCopy(ctx, input); err != nil {
			return nil, err
		}
		if err := ops.Extract(ctx, input, out, pages); err != nil {
			return nil, err
		}
	}
	if landscape {
		var rotate []int
		for i, p := range pages {
			if v.Sizes[p-1][0] < v.Sizes[p-1][1] {
				rotate = append(rotate, i+1)
			}
		}
		if len(rotate) > 0 {
			if err := ops.Rotate(ctx, out, out, rotate, 90); err != nil {
				return nil, err
			}
		}
	}
	return os.ReadFile(out)
}

func renderPrintPage(ctx context.Context, v *pdfDocument, page int, scale float64) (img *image.RGBA, err error) {
	err = v.Session.WithDoc(func(doc engine.Doc) error {
		img, err = doc.Render(ctx, page, scale, engine.RenderOpt{Annotations: true, MaxPixels: pdfMaxPixels})
		return err
	})
	return img, err
}

func (s *Shell) drawPDFPrint(c *ui.Context, v *pdfDocument) {
	pages := v.printPages()
	s.drawPrintPreview(c, &v.printView, pages, v.Sizes, false, func(index int) { s.requestPrintPreview(v, index) }, func() { s.dispatchPDFPrint(v, pages) })
}

func (s *Shell) drawPrintPreview(c *ui.Context, state *pdfPrintView, pages []int, sizes [][2]float64, visibleOnly bool, preview func(int), dispatch func()) {
	p := s.palette()
	ui.StackBox(c, func() {
		ui.Row(c, func() {
			ui.Scroll(c, func() {
				ui.Row(c, func() {
					s.symbol(c, "print", 18, p.Ink)
					label(c, i18n.T("shell.commands.print"), 16, p.Ink).Weight(text.Weight(700))
				}, layout.Gap(8), layout.Middle())
				label(c, i18n.T("pdf.print.printer"), 12, p.Ink3)
				label(c, i18n.T("pdf.print.selectInTheSystemPrintDialog"), 13, p.Ink)
				ui.Input(c, state.copiesSignal()).A11yLabel(i18n.T("pdf.print.copies")).Placeholder(i18n.T("pdf.print.copies")).Width(70).Changed()
				pdfDeskTitle(c, i18n.T("pdf.print.layout"), p)
				items := ui.Opts(i18n.T("word.print.allPages"), i18n.T("word.watermark.currentPage"), i18n.T("word.print.custom"))
				s.pdfPropertySelect(c, i18n.T("pdf.print.range"), state.rangeMode, items, func(value string) { state.rangeMode = value })
				if state.rangeMode == i18n.T("word.print.custom") {
					ui.Input(c, state.customSignal()).A11yLabel(i18n.T("pdf.convert.pageRange")).Placeholder(i18n.T("pdf.print.forExample135")).Changed()
				}
				pdfDeskTitle(c, i18n.T("word.view.paper"), p)
				orientation := i18n.T("word.view.portrait")
				if state.landscape {
					orientation = i18n.T("word.view.landscape")
				}
				s.pdfPropertySelect(c, i18n.T("word.view.orientation"), orientation, ui.Opts(i18n.T("word.view.portrait"), i18n.T("word.view.landscape")), func(value string) { state.landscape = value == i18n.T("word.view.landscape") })
				colour := i18n.T("pdf.print.color")
				if state.gray {
					colour = i18n.T("pdf.print.blackAndWhite")
				}
				s.pdfPropertySelect(c, i18n.T("word.appearance.color"), colour, ui.Opts(i18n.T("pdf.print.color"), i18n.T("pdf.print.blackAndWhite")), func(value string) { state.gray = value == i18n.T("pdf.print.blackAndWhite") })
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("pdf.print.cancel")).Clicked() {
						state.open = false
						widget.Changed(c)
					}
					if ui.Button(c, i18n.T("shell.commands.print")).Primary().Disabled(state.busy || len(pages) == 0).Clicked() {
						dispatch()
						widget.Changed(c)
					}
				}, layout.Gap(8))
			}, layout.W(299), layout.Shrink(0), layout.PadVH(16, 18), layout.Gap(12)).Bg(p.Panel)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Scroll(c, func() {
				for i, page := range pages {
					if i >= 5 {
						label(c, fmt.Sprintf(i18n.T("pdf.print.theOtherPagesWillAlsoBePrinted"), len(pages)-i), 13, p.Ink3)
						break
					}
					if !visibleOnly {
						preview(page - 1)
					}
					w, h := float32(420), float32(420*sizes[page-1][1]/sizes[page-1][0])
					if state.landscape && h > w {
						w, h = h, w
					}
					box := ui.Div(c, layout.Size(w, h), layout.Shrink(0)).Bg(p.Paper).Shadow(paperShadow())
					paintImage := func(l *paint.List, r geom.Rect, im *image.RGBA) {
						if im != nil {
							var source image.Image = im
							if state.gray {
								source = grayPDFImage{im}
							}
							if state.landscape && im.Bounds().Dy() > im.Bounds().Dx() {
								l.Transform(geom.Translate(r.Right(), r.Y).Mul(geom.Rotate(1.5707963267948966)))
								defer l.Pop()
								r = geom.R(0, 0, r.H, r.W)
							}
							l.DrawImage(source, r, geom.Rad(0))
						}
					}
					if visibleOnly {
						// Tango only paints boxes that intersect the scroll viewport.
						box.Paint(func(l *paint.List, r geom.Rect) {
							preview(page - 1)
							paintImage(l, r, state.images[page-1])
						})
					} else if im := state.images[page-1]; im != nil {
						box.Paint(func(l *paint.List, r geom.Rect) { paintImage(l, r, im) })
					}
				}
				if len(pages) == 0 {
					label(c, i18n.T("word.print.thereAreNoPagesToPrint"), 13, p.Ink3)
				}
			}, layout.Grow(1), layout.MinW(0), layout.Pad(26), layout.Gap(18), layout.AlignItems(layout.AlignCenter)).Bg(p.Desk)
		}, layout.Fill(), layout.Stretch())
		ui.Row(c, func() { label(c, fmt.Sprintf(i18n.T("pdf.print.pagesTotal"), len(pages)), 12, p.Ink2) }, layout.Abs(layout.Unset, layout.Unset, 16, 12), layout.PadVH(4, 8)).Bg(p.Panel).Radius(8)
	}, layout.Grow(1), layout.MinH(0)).Bg(p.App)
}

func (s *Shell) requestPrintPreview(v *pdfDocument, page int) {
	state := &v.printView
	if state.pending[page] || state.images[page] != nil {
		return
	}
	state.pending[page] = true
	post := s.pdf.post
	if post == nil {
		return
	}
	go func() {
		im, err := renderPrintPage(context.Background(), v, page, .7)
		post(func() {
			if !v.closed && v.printView.open && err == nil {
				state.images[page] = im
			}
		})
	}()
}

func (s *Shell) dispatchPDFPrint(v *pdfDocument, pages []int) {
	state := &v.printView
	copies, err := strconv.Atoi(state.copiesSignal().Peek())
	if err != nil || copies < 1 || copies > 999 {
		widget.Toast(i18n.T("word.print.enterAValueFrom1To999Copies"))
		return
	}
	state.busy = true
	gray, land := state.gray, state.landscape
	work := func() {
		data, err := s.buildPrintPDF(context.Background(), v, pages, gray, land)
		complete := func() {
			state.busy = false
			if v.closed {
				return
			}
			if err == nil {
				if s.pdf.print == nil {
					err = sysprint.ErrUnsupported
				} else {
					err = s.pdf.print(data, copies)
				}
			}
			if errors.Is(err, sysprint.ErrUnsupported) {
				widget.Toast(i18n.T("pdf.print.printingIsnTSupportedOnThisSystemYet"))
			} else if errors.Is(err, sysprint.ErrCanceled) {
				return
			} else if err != nil {
				widget.Toast(err.Error())
			} else {
				state.open = false
			}
		}
		if s.pdf.post == nil {
			complete()
		} else {
			s.pdf.post(complete)
		}
	}
	if s.pdf.post == nil {
		work()
	} else {
		go work()
	}
}

type grayPDFImage struct{ image.Image }

func (grayPDFImage) ColorModel() color.Model   { return color.GrayModel }
func (g grayPDFImage) At(x, y int) color.Color { return color.GrayModel.Convert(g.Image.At(x, y)) }
