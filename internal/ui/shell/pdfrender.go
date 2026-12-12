package shell

import (
	"context"
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"image/color"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/perftrace"
	"onepage-office/internal/ui/pdfview"
)

const pdfMaxPixels = 6_000_000

// pdfRenderQueue coalesces scroll and zoom updates before rendering. A new
// viewport cancels the previous batch, including between native render calls.
type pdfRenderQueue struct {
	cancel context.CancelFunc
	serial sync.Mutex
}

func (q *pdfRenderQueue) request(delay time.Duration, pages []int, render func(context.Context, int)) {
	q.requestWithPrefetch(delay, pages, len(pages), render)
}

// A superseded render can only yield between PDFium calls. Let the visible
// pages start first and hold off on speculative calls during an active zoom.
func (q *pdfRenderQueue) requestWithPrefetch(delay time.Duration, pages []int, visible int, render func(context.Context, int)) {
	q.stop()
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	go func() {
		run := func(batch []int) {
			q.serial.Lock()
			defer q.serial.Unlock()
			for _, page := range batch {
				if ctx.Err() != nil {
					return
				}
				render(ctx, page)
			}
		}
		if waitForPDFRender(ctx, delay) {
			run(pages[:visible])
		}
		if visible < len(pages) && waitForPDFRender(ctx, 200*time.Millisecond) {
			run(pages[visible:])
		}
	}()
}

func waitForPDFRender(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

func (q *pdfRenderQueue) stop() {
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
}

type pdfRenderer struct {
	queue    pdfRenderQueue
	lastKeys []cache.Key
	previous map[int]cache.Key
	bitmaps  map[int]pdfPageBitmap
	zoom     int
}

func pdfImageDelay(previous, zoom int) time.Duration {
	if previous != zoom {
		return 0
	}
	return 45 * time.Millisecond
}

func (s *Shell) requestPDFImages(d *pdfDocument, pages []int, pixelScale float32, desk bool) {
	if s.pdf.post == nil {
		return
	}
	keys := make([]cache.Key, 0, len(pages))
	for _, page := range pages {
		p := d.Layout.Pages[page]
		scale := float64(p.W*pixelScale) / d.Sizes[page][0]
		key := cache.Key{DocID: d.id, Page: page, ScaleQ: max(1, int(math.Round(scale*1000))), Rev: d.Revision,
			Annotations: !d.HideAnnots, Width: pdfPixel(p.W, pixelScale), Height: pdfPixel(p.H, pixelScale)}
		if desk && d.fixed == nil && (pixelScale == 1 || pixelScale == 2) {
			key.Clip = pdfPageClip(d, p, pixelScale, image.Pt(key.Width, key.Height))
		}
		keys = append(keys, key)
	}
	if slices.Equal(keys, d.renderer.lastKeys) {
		evicted := false
		for _, key := range keys {
			if d.renderer.previous[key.Page] == key {
				if _, ok := s.pdf.images.Get(key); !ok {
					evicted = true
					break
				}
			}
		}
		if !evicted {
			return
		}
	}
	delay := pdfImageDelay(d.renderer.zoom, d.Zoom)
	if len(d.renderer.lastKeys) == 0 {
		delay = 0
	}
	// Keep current and recent viewport rasters plus adjacent pages and
	// thumbnails. A single large raster still needs space up to its cap.
	viewBytes := int64(math.Ceil(float64(d.ViewportW*pixelScale))) *
		int64(math.Ceil(float64(d.ViewportH*pixelScale))) * 4
	budget := max(12<<20, viewBytes*3)
	var requestedBytes int64
	for _, key := range keys {
		pixels := min(int64(pdfMaxPixels), int64(key.Width)*int64(key.Height))
		if !key.Clip.Empty() {
			pixels = int64(key.Clip.Dx()) * int64(key.Clip.Dy())
		}
		budget = max(budget, pixels*8)
		requestedBytes += pixels * 4
	}
	s.pdf.images.Resize(min(144<<20, max(budget, requestedBytes)))
	d.renderer.lastKeys = keys
	d.renderer.zoom = d.Zoom
	for page := range d.renderer.bitmaps {
		if !slices.Contains(pages, page) {
			delete(d.renderer.bitmaps, page)
		}
	}
	visible := d.Layout.Visible(d.ScrollY, d.ViewportH, 0)
	var missing, prefetch []int
	for i, key := range keys {
		if _, ok := s.pdf.images.Get(key); ok {
			d.renderer.previous[key.Page] = key
		} else {
			if key.Page == d.Current {
				missing = append([]int{i}, missing...)
			} else if slices.Contains(visible, key.Page) {
				missing = append(missing, i)
			} else {
				prefetch = append(prefetch, i)
			}
		}
	}
	n := len(missing)
	missing = append(missing, prefetch...)
	if len(missing) == 0 {
		d.renderer.queue.stop()
		return
	}
	post, images, observe := s.pdf.post, s.pdf.images, s.pdf.observe
	prepareBitmap := runtime.GOOS != "windows" && s.pptCPU && (pixelScale == 1 || pixelScale == 2)
	dequeued := sync.OnceFunc(perftrace.Start(perftrace.WithObserver(context.Background(), observe), "pdf.queue_wait"))
	d.renderer.queue.requestWithPrefetch(delay, missing, n, func(ctx context.Context, i int) {
		key := keys[i]
		ctx = perftrace.WithObserver(ctx, observe)
		dequeued()
		var img *image.RGBA
		render := perftrace.Start(ctx, "pdf.render_with_session")
		err := d.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			img, err = doc.Render(ctx, key.Page, float64(key.ScaleQ)/1000, engine.RenderOpt{Annotations: key.Annotations, MaxPixels: pdfMaxPixels, PixelSize: image.Pt(key.Width, key.Height), PixelClip: key.Clip, SkipCache: true})
			return err
		})
		render()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			post(func() { d.renderError = fmt.Sprintf(i18n.T("pdf.render.couldnTLoadPage"), key.Page+1, err) })
			return
		}
		var bitmap pdfPageBitmap
		if prepareBitmap {
			prepare := perftrace.Start(ctx, "pdf.prepare_bitmap")
			bitmap = pdfPageBitmap{source: img, strips: newPDFBitmapStrips(img)}
			prepare()
			if ctx.Err() != nil {
				return
			}
		}
		posted := perftrace.Start(ctx, "pdf.post_wait")
		post(func() {
			posted()
			if d.closed || !slices.Contains(d.renderer.lastKeys, key) {
				return
			}
			images.Put(key, img)
			if prepareBitmap {
				d.renderer.rememberBitmap(key.Page, bitmap)
			}
			d.renderer.previous[key.Page] = key
			d.renderError = ""
			s.readPDFGeometry(d)
			s.warmPDFCache()
		})
	})
}

// Round the region out to blocks so small scrolls can use the same bitmap.
func pdfPageClip(d *pdfDocument, page pdfview.PageBox, scale float32, size image.Point) image.Rectangle {
	const block = 128
	// The full-page pixel limit already bounds unusually large pages.
	if size.X <= 0 || size.Y <= 0 || size.X > pdfMaxPixels/size.Y {
		return image.Rectangle{}
	}
	// Pages close to viewport size keep one exact raster as they pass
	// through the viewport. Only large pages benefit from clipped keys.
	if size.X <= pdfPixel(d.ViewportW, scale)+2*block && size.Y <= pdfPixel(d.ViewportH, scale)+2*block {
		return image.Rectangle{}
	}
	x, y := d.ScrollX-page.X, d.ScrollY-page.Y
	visible := image.Rect(
		int(math.Floor(float64(x*scale)))-2, int(math.Floor(float64(y*scale)))-2,
		int(math.Ceil(float64((x+d.ViewportW)*scale)))+2, int(math.Ceil(float64((y+d.ViewportH)*scale)))+2,
	).Intersect(image.Rectangle{Max: size})
	if visible.Empty() {
		return image.Rectangle{} // Prefetch pages just outside the viewport.
	}
	region := image.Rect(
		max(0, (visible.Min.X/block-1)*block), max(0, (visible.Min.Y/block-1)*block),
		min(size.X, (visible.Max.X+block-1)/block*block+block), min(size.Y, (visible.Max.Y+block-1)/block*block+block),
	)
	if region.Dx()*region.Dy()*4 >= size.X*size.Y*3 {
		return image.Rectangle{}
	}
	return region
}

func (s *Shell) pdfImage(d *pdfDocument, page int) *image.RGBA {
	img, _ := s.pdfRaster(d, page)
	return img
}

func (s *Shell) pdfRaster(d *pdfDocument, page int) (*image.RGBA, cache.Key) {
	key, ok := d.renderer.previous[page]
	if !ok || key.Annotations != !d.HideAnnots {
		return nil, cache.Key{}
	}
	img, _ := s.pdf.images.Get(key)
	return img, key
}

func (s *Shell) readPDFGeometry(d *pdfDocument) {
	if !d.geometryPending || s.pdf.post == nil {
		return
	}
	d.geometryPending = false
	ctx, cancel := context.WithCancel(context.Background())
	d.geometryCancel = cancel
	count, post := len(d.Sizes), s.pdf.post
	firstSize := d.Sizes[0]
	go func() {
		for start := 1; start < count; start += 12 {
			if ctx.Err() != nil {
				return
			}
			end := min(start+12, count)
			sizes := make([][2]float64, end-start)
			rotations := make([]int, end-start)
			for i := start; i < end; i++ {
				// Yield the session between pages so visible raster requests
				// can run while the rest of the document is being measured.
				err := d.Session.WithDoc(func(doc engine.Doc) error {
					if err := ctx.Err(); err != nil {
						return err
					}
					sizes[i-start][0], sizes[i-start][1] = doc.PageSize(i)
					rotations[i-start] = doc.PageRotation(i)
					return nil
				})
				if err != nil {
					return
				}
			}
			matchesFirst := true
			for i, size := range sizes {
				if size != firstSize || rotations[i] != 0 {
					matchesFirst = false
					break
				}
			}
			if matchesFirst {
				continue
			}
			post(func() {
				if d.closed || ctx.Err() != nil {
					return
				}
				if !slices.Equal(d.Sizes[start:end], sizes) || !slices.Equal(d.Rotations[start:end], rotations) {
					copy(d.Sizes[start:end], sizes)
					copy(d.Rotations[start:end], rotations)
					d.Zoom = 0
				}
			})
		}
	}()
}

func pdfPixel(v, scale float32) int {
	return int(math.Round(float64(v * scale)))
}

// Rasterize at the device dimensions on the render worker. Pixel-aligned
// placement keeps scrolling on Tango's one-texel sampling path.
func drawPDFBitmap(l *paint.List, img *image.RGBA, r geom.Rect, scale float32) {
	if img.Bounds().Dx() == pdfPixel(r.W, scale) && img.Bounds().Dy() == pdfPixel(r.H, scale) {
		r = geom.R(float32(pdfPixel(r.X, scale))/scale, float32(pdfPixel(r.Y, scale))/scale,
			float32(img.Bounds().Dx())/scale, float32(img.Bounds().Dy())/scale)
	}
	l.DrawImage(img, r, geom.Rad(0))
}

// A paper edge only casts a narrow shadow outside the opaque page. Painting
// the strips avoids compositing a page-sized blur underneath that page.
func paintPDFPaperEdge(l *paint.List, r geom.Rect) {
	for i, alpha := range []uint8{21, 13, 7, 4, 2} {
		d := float32(i)
		ink := color.NRGBA{A: alpha}
		l.Fill(geom.R(r.X-d-1, r.Y, 1, r.H), geom.Rad(0), ink)
		l.Fill(geom.R(r.Right()+d, r.Y, 1, r.H), geom.Rad(0), ink)
		l.Fill(geom.R(r.X-d-1, r.Bottom()+d, r.W+2*d+2, 1), geom.Rad(0), ink)
	}
}
