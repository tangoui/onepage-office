package shell

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/uihost"
	"github.com/tetratelabs/wazero"

	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ofd"
	"onepage-office/internal/core/pdf/cache"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/core/pdf/perftrace"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

// pdfCompilationCache keeps PDFium's compiled machine code in the user
// cache directory. wazero keys entries by its own version and the module
// hash, so app updates never reuse stale code. A warm cache starts the
// compiled engine in tens of milliseconds, faster than the interpreter,
// while the interpreter runs PDFium work (saving, text layers, OCR)
// orders of magnitude slower.
var pdfCompilationCache = sync.OnceValues(func() (wazero.CompilationCache, string) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, ""
	}
	dir = filepath.Join(dir, "OnePage Office", "pdfium-wazero")
	cache, err := wazero.NewCompilationCacheWithDir(dir)
	if err != nil {
		return nil, ""
	}
	return cache, dir
})

// compiledPDFEngine compiles PDFium (seconds on a cold cache) and serves
// heavy, self-contained jobs: Office export, OCR and the PDF tool page.
var compiledPDFEngine = sync.OnceValues(func() (engine.Engine, error) {
	start := time.Now()
	cache, _ := pdfCompilationCache()
	eng, err := engine.New(engine.Options{Instances: 1, CompilationCache: cache})
	log.Printf("PDFium compiled initialization: %s", time.Since(start))
	return eng, err
})

// sharedPDFEngine serves the interactive viewers. With a warm compilation
// cache it is the compiled engine; on the first launch after an install or
// update it falls back to the interpreter so the first page appears
// quickly. The first raster schedules a disk-cache warmup for later launches.
var interpreterPDFEngine = sync.OnceValues(func() (engine.Engine, error) {
	start := time.Now()
	eng, err := engine.New(engine.Options{Instances: 1, Interpreter: true})
	log.Printf("PDFium interpreter initialization: %s", time.Since(start))
	return eng, err
})

func sharedPDFEngine() (engine.Engine, error) {
	if _, dir := pdfCompilationCache(); dir != "" && pdfCacheWarm(dir) {
		return compiledPDFEngine()
	}
	return interpreterPDFEngine()
}

var pdfCacheWarmup sync.Once

func (s *Shell) BindPDFCacheWorker(warm func(string) error) {
	s.pdf.cacheWorker = warm
}

func (s *Shell) warmPDFCache() {
	warm := s.pdf.cacheWorker
	if warm == nil {
		return
	}
	pdfCacheWarmup.Do(func() {
		_, dir := pdfCompilationCache()
		if dir == "" || pdfCacheWarm(dir) {
			return
		}
		go func() {
			start := time.Now()
			if err := warm(dir); err != nil {
				log.Printf("PDFium compilation cache warmup: %v", err)
				return
			}
			log.Printf("PDFium compilation cache warmup: %s", time.Since(start))
		}()
	})
}

// Wazero writes temporary files before publishing a 64-hex-digit cache
// entry. Check the active version directory so an interrupted warmup or an
// old wazero installation does not make the viewer compile on first open.
func pdfCacheWarm(dir string) bool {
	entries, err := os.ReadDir(filepath.Join(dir, pdfCacheVersionDir()))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != 64 || !entry.Type().IsRegular() {
			continue
		}
		if _, err := hex.DecodeString(name); err == nil {
			if info, err := entry.Info(); err == nil && info.Size() > 0 {
				return true
			}
		}
	}
	return false
}

func pdfCacheVersionDir() string {
	version := "dev"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/tetratelabs/wazero" && dep.Version != "" && dep.Version != "(devel)" {
				version = dep.Version
				break
			}
		}
	}
	return "wazero-" + version + "-" + runtime.GOARCH + "-" + runtime.GOOS
}

type pdfShell struct {
	cacheWorker                                  func(string) error
	observe                                      perftrace.Observer
	thumbPost                                    func(func())
	post                                         func(func())
	images                                       *cache.Cache
	opening                                      map[string]bool
	locked                                       []string
	passwordOpen, passwordRetry, passwordPending bool
	loads                                        sync.WaitGroup
	sessions                                     sync.Map
	pickCertificate                              func() ([]string, error)
	pickImage                                    func() ([]byte, error)
	pickPageImport                               func(pdfImportSource) ([]string, error)
	pickAnnotations                              func() ([]string, error)
	ocrRecognizer                                func(context.Context, string) (ocr.Recognizer, error)
	openURL                                      func(string) error
	signAfterOpen                                bool
	convertWordPath                              string
	output                                       func(title, name string, folder bool) (string, error)
	conflict                                     *workspace.Doc
	conflictOpen, closeAfterSave                 bool
	print                                        func([]byte, int) error
	tools                                        pdfToolView
	batch                                        batchView
	ai                                           aiView
	markdownOutput                               func(string) (string, error)
	exportOutput                                 func(name, ext string) (string, error)
	passwordState                                *ui.Signal[string]
}

func (d *pdfShell) passwordSignal() *ui.Signal[string] {
	return formSignal(&d.passwordState)
}

type pdfDocument struct {
	fixed     *ofd.Document
	exporting bool
	pdfview.View
	viewportRevision       *ui.Signal[struct{}]
	gestureRevision        *ui.Signal[struct{}]
	pageRevision           *ui.Signal[struct{}]
	reader                 pdfReader
	pageAdjust             pdfPageAdjustments
	catalog                pdfCatalogDialog
	contentDialog          pdfContentDialog
	pictureOCR             pdfPictureOCR
	ribbonBatch            pdfRibbonBatch
	formView               pdfFormView
	formEditor             pdfFormEditor
	id                     string
	bytes                  int64
	renderer               pdfRenderer
	renderError            string
	closed                 bool
	thumbRevision          *ui.Signal[struct{}]
	thumbOffset            float32
	thumbDrag              int
	thumbDragging          bool
	thumbY                 float32
	thumbDrop              int
	thumbs                 pdfRenderer
	findCancel             context.CancelFunc
	findFocus              bool
	findResultsQuery       string
	pageTexts              map[int]engine.PageText
	accessibleTextPending  bool
	accessibleTextCancel   context.CancelFunc
	selectPage             int
	selectStart            engine.Point
	selecting              bool
	annotations            []pdfAnnotation
	annotationsRev         int
	exportOpen             bool
	annotGesture           *pdfGesture
	annotDraft             *pdfAnnotation
	inlineText             *pdfInlineText
	annotOpen              bool
	deleteAllAnnots        bool
	deleteLinksOpen        bool
	toolInk                color.NRGBA
	toolWidth              float64
	colorSample            func(color.NRGBA)
	colorDialog            pdfColorDialog
	annotationColors       map[string]color.NRGBA
	graphic                engine.Graphic
	correctionInk          color.NRGBA
	panX, panY             float32
	panOrigin              geom.Point
	panning                bool
	annotationFieldFocused bool
	signature              pdfSignature
	stamp                  pdfStamp
	stampOpen              bool
	pagesDialog            pdfPagesDialog
	printView              pdfPrintView
	geometryPending        bool
	geometryCancel         context.CancelFunc
	infoOpen               bool
	redact                 pdfRedactView
	advanced               pdfAdvanced
	appearance             pdfAppearance
	conversion             pdfConvertView
	ownerPassword          string
	stampNameState         *ui.Signal[string]
	exportFormatState      *ui.Signal[string]
	filterForm             *ui.Signal[pdfDocumentFilterFormValues]
	annotationForm         *ui.Signal[pdfDocumentAnnotationFormValues]
}

type pdfDocumentAnnotationFormValues struct {
	annotLinkType string
	annotEditor   string
}

type pdfDocumentFilterFormValues struct {
	filterType   string
	filterAuthor string
}

func (d *pdfDocument) annotLinkTypeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.annotationForm), func(v *pdfDocumentAnnotationFormValues) *string { return &v.annotLinkType })
}

func (d *pdfDocument) annotEditorSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.annotationForm), func(v *pdfDocumentAnnotationFormValues) *string { return &v.annotEditor })
}

func (d *pdfDocument) filterTypeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.filterForm), func(v *pdfDocumentFilterFormValues) *string { return &v.filterType })
}

func (d *pdfDocument) filterAuthorSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.filterForm), func(v *pdfDocumentFilterFormValues) *string { return &v.filterAuthor })
}

func (d *pdfDocument) exportFormatSignal() *ui.Signal[string] {
	return formSignal(&d.exportFormatState)
}

func (d *pdfDocument) stampNameSignal() *ui.Signal[string] {
	return formSignal(&d.stampNameState)
}

func (s *Shell) BindRunner(runner *ui.Runner) {
	s.pdf.thumbPost = runner.Post
	s.pdf.post = s.notifyAfterPost(runner.Post)
	s.keyboardPointer.send = runner.HandleEvent
	s.pptCPU = uihost.Renderer(runner) == "cpu"
}

func (s *Shell) activePDF() *pdfDocument {
	d, _ := s.ws.Active().Payload.(*pdfDocument)
	return d
}

func (s *Shell) openPDF(filename string) {
	path, err := filepath.Abs(filename)
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	if d := s.ws.FindPath(path); d != nil && d.Payload != nil {
		s.ws.Activate(d.ID)
		s.addRecent(path)
		return
	}
	if s.pdf.opening[path] {
		return
	}
	if s.pdf.opening == nil {
		s.pdf.opening = make(map[string]bool)
		s.pdf.images = cache.New(144 << 20)
	}
	s.tryOpenPDF(path, "", false)
}

func (s *Shell) tryOpenPDF(path, password string, retry bool) {
	s.pdf.opening[path] = true
	post := s.pdf.post
	work := func() {
		ctx := perftrace.WithObserver(context.Background(), s.pdf.observe)
		view, err := loadFixedLayout(ctx, path, password, post != nil)
		if view != nil {
			s.pdf.sessions.Store(view.Session, struct{}{})
		}
		complete := func() {
			delete(s.pdf.opening, path)
			if retry {
				s.pdf.passwordPending = false
				s.pdf.passwordSignal().Set("")
				if !s.pdf.passwordOpen {
					s.finishPDFPassword()
					if view != nil {
						s.pdf.sessions.Delete(view.Session)
						_ = view.Session.Close()
					}
					return
				}
			}
			if errors.Is(err, engine.ErrPassword) {
				if retry {
					s.pdf.passwordRetry = true
				} else {
					s.pdf.locked = append(s.pdf.locked, path)
					s.pdf.passwordOpen = true
				}
				return
			}
			if retry {
				s.finishPDFPassword()
			}
			if err != nil {
				if s.pdf.convertWordPath == path {
					s.pdf.convertWordPath = ""
				}
				widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
				return
			}
			doc, err := s.ws.OpenAs(path, kind.PDF)
			if err != nil {
				s.pdf.sessions.Delete(view.Session)
				_ = view.Session.Close()
				widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
				return
			}
			view.id = doc.ID
			doc.Payload = view
			s.addRecent(path)
			s.finishHomePDFConversion(path, view)
			if s.pdf.signAfterOpen && view.fixed == nil {
				s.pdf.signAfterOpen = false
				s.initPDFSignature(view)
			}
		}
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		s.pdf.loads.Go(work)
	}
}

func loadPDF(ctx context.Context, path, password string, quick bool) (*pdfDocument, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	init := perftrace.Start(ctx, "pdfium.viewer_init")
	eng, err := sharedPDFEngine()
	init()
	if err != nil {
		return nil, err
	}
	open := perftrace.Start(ctx, "pdf.session_open")
	session, err := pdfview.Open(ctx, eng, path, password)
	open()
	if err != nil {
		return nil, err
	}
	doc := &pdfDocument{View: pdfview.View{Session: session}, bytes: st.Size(), renderer: pdfRenderer{previous: make(map[int]cache.Key)}}
	load := doc.LoadPages
	if quick {
		load = doc.LoadFirstPage
	}
	geometry := perftrace.Start(ctx, "pdf.first_geometry")
	err = load()
	geometry()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	doc.geometryPending = quick && len(doc.Sizes) > 1
	return doc, nil
}

func (s *Shell) finishPDFPassword() {
	s.pdf.locked = s.pdf.locked[1:]
	s.pdf.passwordOpen = len(s.pdf.locked) != 0
	s.pdf.passwordRetry = false
	s.pdf.passwordSignal().Set("")
}

func (s *Shell) drawPDFPassword(c *ui.Context) {
	if len(s.pdf.locked) == 0 {
		return
	}
	path := s.pdf.locked[0]
	submit := func() bool {
		if !s.pdf.passwordPending {
			s.pdf.passwordPending = true
			s.tryOpenPDF(path, s.pdf.passwordSignal().Peek(), true)
		}
		return false
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.enterPassword"), Width: 420, OK: i18n.T("shell.protection.open"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(path), 13, s.palette().Ink2)
				entry := ui.Input(c, s.pdf.passwordSignal()).Password().A11yLabel(i18n.T("shell.protection.passwordToOpen")).Placeholder(i18n.T("shell.protection.passwordToOpen")).Layout(layout.Self(layout.AlignStretch))
				entry.Changed()
				if entry.Submitted() {
					submit()
				}
				if s.pdf.passwordRetry {
					label(c, i18n.T("shell.protection.incorrectPasswordTryAgain"), 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: submit,
	}, &s.pdf.passwordOpen)
	if !s.pdf.passwordOpen && len(s.pdf.locked) != 0 && s.pdf.locked[0] == path && !s.pdf.passwordPending {
		s.finishPDFPassword()
	}
}

func (s *Shell) ClosePDFs() {
	for doc := range s.aiChats {
		s.closeAIConversation(doc)
	}
	s.cancelPDFTool()
	if s.pdf.ai.cancel != nil {
		s.pdf.ai.cancel()
	}
	s.pdf.loads.Wait()
	for _, d := range s.ws.Docs() {
		s.releasePDF(d)
	}
	s.pdf.sessions.Range(func(k, _ any) bool {
		_ = k.(*pdfview.Session).Close()
		s.pdf.sessions.Delete(k)
		return true
	})
}

func (s *Shell) releasePDF(d *workspace.Doc) {
	if view, ok := d.Payload.(*pdfDocument); ok {
		view.closed = true
		if view.conversion.cancel != nil {
			view.conversion.cancel()
		}
		view.renderer.queue.stop()
		if view.geometryCancel != nil {
			view.geometryCancel()
		}
		if view.accessibleTextCancel != nil {
			view.accessibleTextCancel()
		}
		view.thumbs.queue.stop()
		if view.findCancel != nil {
			view.findCancel()
		}
		s.pdf.images.Purge(view.id)
		_ = view.Session.Close()
		s.pdf.sessions.Delete(view.Session)
		d.Payload = nil
	}
}

func (s *Shell) drawPDF(c *ui.Context, doc *workspace.Doc, view *pdfDocument) {
	view.annotationFieldFocused = false
	p := s.palette()
	left, right, _ := s.paperGeometry(c.Size().W, doc.Kind)
	sidebar := s.aiSidebarWidth(c, doc)
	width := c.Size().W
	if sidebar > 0 {
		width -= sidebar + 1
		right = 0
	}
	height := c.Size().H - theme.TabBarHeight - theme.MenuBarHeight - theme.StatusBarHeight
	if !s.collapsed {
		height -= theme.RibbonHeight
	}
	ui.Row(c, func() {
		if left > 0 {
			s.drawPDFSide(c, view, left, height)
		}
		ui.Column(c, func() {
			deskHeight := height
			if view.advanced.editing {
				deskHeight -= 39
				s.drawPDFOriginalTextBar(c, view)
			}
			ui.StackBox(c, func() {
				s.drawPDFDesk(c, view, width-left-right, deskHeight, doc.Zoom, view.Dual)
			}, layout.Grow(1), layout.MinW(0), layout.MinH(0))
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0))
		if right > 0 {
			s.drawPDFProperties(c, view, right)
		}
		if sidebar > 0 {
			s.drawAISidebar(c, doc, sidebar)
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
	s.drawPDFAnnotDialog(c, view)
	s.drawPDFDeleteLinks(c, view)
	s.drawPDFColorDialog(c, view)
	s.drawPDFExport(c, view)
	s.drawPDFSignature(c, view)
	s.drawPDFStamp(c, view)
	s.drawPDFPageDialogs(c, view)
	s.drawPDFPageAdjustments(c, view)
	s.drawPDFCatalogDialog(c, view)
	s.drawPDFPageContent(c, view)
	s.drawPDFInfoDialog(c, view)
	s.drawPDFRedactionDialogs(c, view)
	s.drawPDFAdvanced(c, view)
	s.drawPDFAppearanceDialogs(c, view)
	s.drawPDFConversion(c, view)
	s.drawPDFPictureOCR(c, view)
	s.drawPDFRibbonBatch(c, view)
	s.drawPDFFormFilling(c, view)
	s.drawPDFFormEditor(c, view)
}

func (v *pdfDocument) pdfParityDialogOpen() bool {
	return v.catalog.open || v.colorDialog.open || v.deleteLinksOpen || v.pageAdjust.open || v.contentDialog.open || v.pictureOCR.open ||
		v.ribbonBatch.open || v.formView.open || v.formEditor.open
}

func (s *Shell) drawPDFReading(c *ui.Context, doc *workspace.Doc, view *pdfDocument) {
	if view.reader.playing {
		s.drawPDFPlayback(c, view)
		return
	}
	ui.StackBox(c, func() {
		zoom := int(math.Round(float64(min(820, c.Size().W*.92)) / 6))
		s.drawPDFDesk(c, view, c.Size().W, c.Size().H, zoom, false)
		ui.Row(c, func() {
			label(c, i18n.T("pdf.readModeScrollToTurnPagesEscTo"), 12, s.palette().Panel)
		}, layout.Abs(layout.Unset, layout.Unset, 18, 18), layout.Pad(8)).Bg(s.palette().Ink).Radius(6)
	}, layout.Fill())
}

func (s *Shell) drawPDFDesk(c *ui.Context, view *pdfDocument, width, height float32, zoom int, dual bool) {
	formSignal(&view.viewportRevision).Get(c)
	p := s.palette()
	s.preparePDFFormHighlight(view)
	bg := p.Desk
	if view.Reading {
		bg = color.NRGBA{R: 43, G: 45, B: 49, A: 255}
	}
	view.Place(width, height, zoom, dual)
	if !view.HasJump {
		view.SetScroll(view.ScrollX, view.ScrollY)
	}
	pages := view.Layout.Visible(view.ScrollY, height, 1)
	pixelScale := c.PixelScale()
	s.requestPDFImages(view, pages, pixelScale, true)
	if c.A11yEnabled() && view.Session != nil {
		s.requestPDFAccessibleText(view)
	}
	ui.Key(c, view.id, func() {
		scroll := ui.Scroll(c, func() {
			ui.StackBox(c, func() {
				for _, i := range pages {
					pb := view.Layout.Pages[i]
					img, key := s.pdfRaster(view, i)
					ui.Key(c, i, func() {
						box := ui.StackBox(c, func() {
							if c.A11yEnabled() && view.Session != nil {
								content := strings.TrimSpace(string(view.pageTexts[i].Runes))
								if content != "" {
									ui.Div(c, layout.Fill()).Semantics(a11y.RoleParagraph, content)
								}
							}
						}, layout.Abs(pb.X, pb.Y, layout.Unset, layout.Unset), layout.Size(pb.W, pb.H)).Bg(p.Paper)
						if c.A11yEnabled() {
							box.Semantics(a11y.RoleGroup, fmt.Sprintf(i18n.T("pdf.pdfPage"), i+1))
						}
						box.Paint(func(l *paint.List, r geom.Rect) {
							formSignal(&view.gestureRevision).Get(c)
							paintPDFPaperEdge(l, r)
							if img != nil {
								s.drawPDFPageBitmap(l, view, i, img, pdfRasterRect(r, key, pixelScale), pixelScale)
							}
							view.reader.paintTint(l, r)
							s.paintPDFText(l, view, pb, r)
							s.paintPDFAnnots(l, view, pb, r)
							paintPDFFormHighlight(l, view.formView, pb, r)
						})
						s.interactPDFPage(c, view, pb, box)
					})
				}
				s.drawPDFInlineText(c, view)
			}, layout.Size(view.Layout.Width, view.Layout.Height), layout.Shrink(0))
		}, layout.Grow(1), layout.MinW(0), layout.MinH(0)).Both()
		scroll.Bg(bg)
		if view.HasJump {
			view.HasJump = false
			x, y := view.JumpX(), view.JumpY()
			scroll.ScrollTo(float64(x), float64(y))
			view.SetScroll(x, y)
		}
		s.handlePDFPan(c, view, scroll)
		view.reader.autoScroll(c, view, scroll)
		x, y := scroll.Offset()
		if float32(x) != view.ScrollX || float32(y) != view.ScrollY {
			view.SetScroll(float32(x), float32(y))
		}
	})
	if view.FindOpen && !view.Reading {
		s.drawPDFFind(c, view, width)
	}
	if view.renderError != "" {
		widget.Toast(view.renderError)
		view.renderError = ""
	}
}

func (v *pdfDocument) SetScroll(x, y float32) {
	oldX, oldY, oldPage := v.ScrollX, v.ScrollY, v.Current
	v.View.SetScroll(x, y)
	if oldX != v.ScrollX || oldY != v.ScrollY {
		formSignal(&v.viewportRevision).Notify()
	}
	if oldPage != v.Current {
		formSignal(&v.pageRevision).Notify()
	}
}

func (s *Shell) drawPDFInfo(c *ui.Context, view *pdfDocument, width float32) {
	p := s.palette()
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
	ui.Column(c, func() {
		s.drawPDFToolOptions(c, view)
		label(c, i18n.T("pdf.documentInformation"), 11.5, p.Ink3).Layout(layout.PadSE(10, 12, 12))
		ui.Column(c, func() {
			fields := [][2]string{{i18n.T("shell.properties.title"), view.Metadata.Title}, {i18n.T("shell.properties.author"), view.Metadata.Author}, {i18n.T("word.commands.pages"), fmt.Sprintf(i18n.T("pdf.pages"), len(view.Sizes))}, {i18n.T("pdf.createdWith"), view.Metadata.Producer}}
			if !view.Metadata.Created.IsZero() {
				fields = append(fields, [2]string{i18n.T("pdf.createdOn"), view.Metadata.Created.Local().Format("2006-01-02 15:04")})
			}
			for _, f := range fields {
				ui.Row(c, func() {
					label(c, f[0], 12, p.Ink3).Layout(layout.W(65))
					label(c, strings.TrimSpace(f[1]), 12, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
				}, layout.Gap(8), layout.Middle())
			}
		}, layout.PadVH(8, 12), layout.Gap(8))
		if view.fixed != nil {
			s.drawOFDSignatures(c, view.fixed)
			return
		}
		ui.Column(c, func() {
			ui.Text(c, i18n.T("pdf.clickAHighlightUnderlineOrStickyNoteTo")).Size(12.5).Color(p.Ink2).LineHeight(18).
				Layout(layout.W(width - 45))
			ui.Row(c, func() {
				for _, shortcut := range [][2]string{{"V", i18n.T("ribbon.toolbar.select")}, {"H", i18n.T("ribbon.toolbar.handTool")}, {"N", i18n.T("ribbon.toolbar.stickyNote")}} {
					ui.Row(c, func() { label(c, shortcut[0], 11, p.Ink2).Code() }, layout.PadVH(2, 4)).Bg(p.Panel).Border(1, p.Line).Radius(4)
					label(c, shortcut[1], 12, p.Ink2)
				}
			}, layout.Gap(5), layout.Middle())
		}, layout.Pad(10), layout.Margin(geom.VH(5, 12)), layout.Gap(12)).Bg(p.Panel2).Radius(8)
	}, layout.W(width-1), layout.Shrink(0)).Bg(p.Panel)
}

func pdfStatus(doc *workspace.Doc, view *pdfDocument) (left, indicators []string) {
	state := i18n.T("word.save.allChangesSaved")
	if view.fixed != nil {
		state = ofdStatus(view.fixed)
	} else if doc.Dirty {
		state = i18n.T("pdf.unsavedChanges")
	}
	size := ""
	if view.Current < len(view.Sizes) {
		w, h := view.Sizes[view.Current][0], view.Sizes[view.Current][1]
		mm := 25.4 / 72
		size = fmt.Sprintf("%.0f × %.0f mm", w*mm, h*mm)
		if math.Abs(min(w, h)*mm-210) < 1 && math.Abs(max(w, h)*mm-297) < 1 {
			size = "A4"
		}
	}
	if view.bytes >= 1<<20 {
		size += fmt.Sprintf(" · %.1f MB", float64(view.bytes)/(1<<20))
	} else {
		size += fmt.Sprintf(" · %.0f KB", float64(view.bytes)/1024)
	}
	selection := i18n.T("pdf.nothingSelected")
	for _, a := range view.annotations {
		if a.ID == view.SelectedAnnot {
			selection = fmt.Sprintf(i18n.T("pdf.selectedPage"), pdfAnnotLabels()[a.Type], a.page+1)
			break
		}
	}
	return []string{fmt.Sprintf(i18n.T("pdf.page"), view.Current+1, len(view.Sizes)), selection}, []string{state, size}
}

func pdfDeskTitle(c *ui.Context, title string, p theme.Palette) {
	label(c, title, 12, p.Ink).Weight(text.Weight(600))
}
