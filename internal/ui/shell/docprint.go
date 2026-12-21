package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	sysprint "github.com/tangoui/tango/sys/print"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

type wordPrintFrame struct {
	size geom.Size
	list paint.List
}

func (s *Shell) printActiveDocument() {
	if v := s.activeDiagram(); v != nil {
		s.printDiagram(v)
		return
	}
	if v := s.activePPT(); v != nil {
		v.print = pptPrintState{open: true, handout: 1}
		return
	}
	if v := s.activeDocument(); v != nil && v.editor != nil {
		v.print = pdfPrintView{open: true, rangeMode: i18n.T("word.print.allPages"), images: map[int]*image.RGBA{}, pending: map[int]bool{}, form: ui.NewSignal(pdfPrintViewFormValues{copies: "1"})}
	} else if s.xlsReady() {
		x := s.activeXLS()
		if x.commitBeforeSave() {
			x.openPrint()
		}
	} else if v := s.activePDF(); v != nil {
		s.openPDFPrint(v, nil)
	}
}

func (s *Shell) drawWordPrint(c *ui.Context, v *wordDocument) {
	state := &v.print
	count := len(v.editor.Layout.Pages)
	pages := make([]int, count)
	for i := range count {
		pages[i] = i + 1
	}
	switch state.rangeMode {
	case i18n.T("word.print.custom"):
		pages = parsePDFRange(state.customSignal().Peek(), count)
	case i18n.T("word.watermark.currentPage"):
		pages = []int{min(v.page, count-1) + 1}
	}
	sizes := make([][2]float64, count)
	for i, p := range v.editor.Layout.Pages {
		sizes[i] = [2]float64{p.Size.W, p.Size.H}
	}
	s.drawPrintPreview(c, state, pages, sizes, true, func(index int) { s.requestWordPrintPreview(v, index) }, func() {
		s.dispatchWordPrint(v, pages)
	})
}

func (s *Shell) requestWordPrintPreview(v *wordDocument, index int) {
	p := &v.print
	if p.pending[index] || p.images[index] != nil {
		return
	}
	p.pending[index] = true
	frame := wordPrintFrames(v, []int{index + 1}, false)[0]
	im, err := renderWordPrintPage(frame, .7, false)
	if err == nil {
		p.images[index] = im
	}
}

func wordPrintFrames(v *wordDocument, pages []int, landscape bool) []wordPrintFrame {
	result := make([]wordPrintFrame, 0, len(pages))
	for _, i := range pages {
		page := v.editor.Layout.Pages[i-1]
		frame := wordPrintFrame{size: geom.Size{W: float32(page.Size.W), H: float32(page.Size.H)}}
		frame.list.Background = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		rotate := landscape && frame.size.W < frame.size.H
		if rotate {
			frame.size.W, frame.size.H = frame.size.H, frame.size.W
			frame.list.Transform(geom.Translate(frame.size.W, 0).Mul(geom.Rotate(math.Pi / 2)))
		}
		p := wordPainter{list: &frame.list, view: v, ink: wordColor("1f2328", color.NRGBA{}), scale: 1, printing: true}
		pageRect := geom.R(0, 0, float32(page.Size.W), float32(page.Size.H))
		p.pageAppearance(page, pageRect)
		p.pageWatermark(page, pageRect)
		p.boxes(page.Header, 0, 0)
		p.pageBody(page, pageRect, layout.Rect{}, color.NRGBA{})
		p.boxes(page.Footnotes, 0, 0)
		p.boxes(page.Footer, 0, 0)
		if rotate {
			frame.list.Pop()
		}
		result = append(result, frame)
	}
	return result
}

func renderWordPrintPage(page wordPrintFrame, scale float32, gray bool) (*image.RGBA, error) {
	pixels := float64(page.size.W) * float64(page.size.H)
	if pixels <= 0 || math.IsNaN(pixels) || math.IsInf(pixels, 0) {
		return nil, errors.New(i18n.T("word.print.invalidPaperSize"))
	}
	scale = min(scale, float32(math.Sqrt(16_000_000/pixels)))
	cpu := paint.NewCPU()
	if err := cpu.Render(&page.list, page.size, scale); err != nil {
		return nil, err
	}
	im := cpu.Image()
	if gray {
		mono := image.NewGray(im.Bounds())
		draw.Draw(mono, mono.Bounds(), im, im.Bounds().Min, draw.Src)
		draw.Draw(im, im.Bounds(), mono, mono.Bounds().Min, draw.Src)
	}
	return im, nil
}

func buildWordPrintPDF(ctx context.Context, pages []wordPrintFrame, gray bool) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New(i18n.T("word.print.thereAreNoPagesToPrint"))
	}
	var pdfs []io.ReadSeeker
	for i, page := range pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		image, err := renderWordPrintPage(page, 2, gray)
		if err != nil {
			return nil, err
		}
		var bitmap, raw bytes.Buffer
		if err = png.Encode(&bitmap, image); err != nil {
			return nil, err
		}
		options := pdfcpu.DefaultImportConfig()
		options.PageDim = &types.Dim{Width: float64(page.size.W), Height: float64(page.size.H)}
		options.UserDim, options.Pos = true, types.Center
		options.Scale, options.ScaleAbs = 1, false
		if err = api.ImportImages(ctx, nil, &raw, []io.Reader{&bitmap}, options, nil); err != nil {
			return nil, fmt.Errorf(i18n.T("word.print.page"), i+1, err)
		}
		pdfs = append(pdfs, bytes.NewReader(raw.Bytes()))
	}
	if len(pdfs) == 1 {
		return io.ReadAll(pdfs[0])
	}
	var pdf bytes.Buffer
	if err := api.MergeRaw(ctx, pdfs, &pdf, false, nil); err != nil {
		return nil, err
	}
	return pdf.Bytes(), nil
}

func (s *Shell) dispatchWordPrint(v *wordDocument, pages []int) {
	state := &v.print
	copies, err := strconv.Atoi(state.copiesSignal().Peek())
	if err != nil || copies < 1 || copies > 999 {
		widget.Toast(i18n.T("word.print.enterAValueFrom1To999Copies"))
		return
	}
	state.busy = true
	frames := wordPrintFrames(v, pages, state.landscape)
	gray := state.gray
	work := func() {
		data, err := buildWordPrintPDF(context.Background(), frames, gray)
		complete := func() {
			state.busy = false
			if !state.open {
				return
			}
			if err == nil && s.pdf.print != nil {
				err = s.pdf.print(data, copies)
			}
			if s.pdf.print == nil && err == nil {
				err = sysprint.ErrUnsupported
			}
			if err == nil {
				state.open = false
			} else if !errors.Is(err, sysprint.ErrCanceled) {
				widget.Toast(i18n.T("word.print.couldnTPrint") + err.Error())
			}
		}
		if s.pdf.post != nil {
			s.pdf.post(complete)
		} else {
			complete()
		}
	}
	if s.pdf.post != nil {
		go work()
	} else {
		work()
	}
}

func convertWordSnapshot(ctx context.Context, view *wordDocument, convert func(context.Context, string) (string, error)) (string, error) {
	file, err := os.CreateTemp("", "onepage-office-word-*.docx")
	if err != nil {
		return "", err
	}
	path := file.Name()
	defer os.Remove(path)
	if err = file.Close(); err != nil {
		return "", err
	}
	if err = view.editor.Document.Save(ctx, path); err != nil {
		return "", err
	}
	return convert(ctx, path)
}
