package shell

import (
	"image/color"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-text/typesetting/segmenter"
	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"
	uitheme "github.com/tangoui/tango/ui/theme"

	"onepage-office/internal/core/history"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/theme"
	"onepage-office/internal/ui/widget"
)

type Shell struct {
	revision      *ui.Signal[struct{}]
	pdfReplyDraft *ui.Signal[string]

	wordClipboard struct {
		text   string
		format docx.RunProps
	}
	frameObserve    func(string, time.Duration)
	macros          macroShell
	commandLocale   string
	ofdOutput       func(string) (string, error)
	shareFile       func(string) error
	pptDisplays     func() []screen.Display
	pptSave         pptSaveState
	pptWindows      pptWindowState
	wordWindowViews map[*workspace.Doc]*wordDocument
	pptLaunch       func(*pptDocument, *pptShowState)
	pptClipboard    pptClipboardState
	pptCPU          bool
	reg             *command.Registry
	ws              *workspace.Workspace
	st              *store.Store
	versions        *history.Store
	backup          autoBackup
	history         historyDrawer
	templates       templateLibrary
	protection      documentProtection
	properties      documentProperties
	lockedOffice    lockedOffice
	officePasswords map[*workspace.Doc]string

	chrome              keys.Platform
	themeName           string
	themeDark           bool
	themeContrast       bool
	fontThemeBase       *uitheme.Theme
	fontTheme           *uitheme.Theme
	ribbonRevision      *ui.Signal[struct{}]
	ribbonKeys          ribbonKeyState
	keyboardPointer     keyboardPointer
	collapsed           bool
	flags               map[string]bool
	tabTitles           map[string]string
	tabDragFrom         int
	tabBarPressAt       time.Time
	testFrame           ui.WindowFrame // 仅测试：替代真实窗口的标题栏控制
	lastWidth           float32
	closeDoc            *workspace.Doc
	diagramOutput       func(title, name, ext string) (string, error)
	formDesigner        formDesigner
	posterTemplatesOpen bool
	closeOpen           bool
	pdf                 pdfShell
	capture             captureView
	desktop             desktopCapture
	plugins             pluginState
	docOpen             map[string]bool
	docSave             wordSaveState
	xlsSystemClipboard  bool
	xlsReadPicture      func() ([]byte, error)
	xlsWritePicture     func([]byte) error
	xlsPickPictures     func(string) ([]string, error)
	xlsArrangeWindows   func(xlsWindowLayout)
	xlsArrangeAvailable func() bool
	xlsOutput           func(string) (string, error)
	xlsSaveDoc          *xlsDocument
	xlsExternal         xlsExternalServices

	opener             func(kind.Kind) ([]string, error)
	revealPath         func(string) error
	openWindow         func(string)
	queuedKeys         []input.KeyEvent
	queuedZoom         []float32 // Ctrl+wheel deltas, zoomwheel.go
	zoomInput          *ui.Signal[struct{}]
	zoomWheel          float32
	homeFilter         kind.Kind
	homeStars          bool
	settingsOpen       bool
	settingsTab        int
	proofing           officeProofing
	xlsSettings        xlsPrintSettingsDialog
	preferences        preferenceDialogs
	aiHTTP             *http.Client
	aiChats            map[*workspace.Doc]*aiConversation
	aiSettings         aiSettingsState
	aiServices         aiSettingsServices
	translation        wordTranslationSettings
	about              aboutState
	paletteOpen        bool
	paletteNew         bool
	paletteIndex       int
	paletteScroll      float64
	paletteResetScroll bool
	missingPath        string
	missingOpen        bool
	legacy             legacyOpenState

	historyLimitTextState *ui.Signal[string]
	paletteQueryState     *ui.Signal[string]
	homeQueryState        *ui.Signal[string]
	recordingForm         *ui.Signal[ShellRecordingFormValues]
}

type ShellRecordingFormValues struct {
	recordingMinutes  string
	recordingShortcut string
}

func (d *Shell) recordingMinutesSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.recordingForm), func(v *ShellRecordingFormValues) *string { return &v.recordingMinutes })
}

func (d *Shell) recordingShortcutSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.recordingForm), func(v *ShellRecordingFormValues) *string { return &v.recordingShortcut })
}

func (d *Shell) homeQuerySignal() *ui.Signal[string] {
	return formSignal(&d.homeQueryState)
}

func (d *Shell) paletteQuerySignal() *ui.Signal[string] {
	return formSignal(&d.paletteQueryState)
}

func (d *Shell) historyLimitTextSignal() *ui.Signal[string] {
	return formSignal(&d.historyLimitTextState)
}

func New(reg *command.Registry, ws *workspace.Workspace, st *store.Store) *Shell {
	s := &Shell{
		revision:      ui.NewSignal(struct{}{}),
		pdfReplyDraft: ui.NewSignal(""),
		reg:           reg, ws: ws, st: st, chrome: keys.Current(), tabTitles: make(map[string]string),
		flags:       map[string]bool{"pdfSide": true, "pdfRight": true, "docSide": true, "docCmt": true, "ruler": true},
		tabDragFrom: -1,
	}
	s.versions = history.NewDirectory(s.backupDirectory(st.Settings()))
	s.SetMacrosDisabled(s.st.Settings().UserDisableMacros)
	s.BindPluginRunner(s)
	s.officePasswords = make(map[*workspace.Doc]string)
	settings := st.Settings()
	s.SetTheme(settings.Theme)
	switch settings.Chrome {
	case "mac":
		s.SetChrome(keys.Mac)
	case "win":
		s.SetChrome(keys.Win)
	}
	return s
}

func (s *Shell) SetChrome(p keys.Platform) {
	s.chrome = p
	s.changed()
}

func (s *Shell) SetTheme(name string) {
	s.themeName = name
	s.changed()
}

func (s *Shell) changed() {
	if s.revision != nil {
		s.revision.Notify()
	}
}

func (s *Shell) notifyAfterPost(post func(func())) func(func()) {
	return func(fn func()) {
		post(func() {
			fn()
			s.changed()
		})
	}
}

func (s *Shell) palette() theme.Palette {
	switch s.themeName {
	case "highContrast":
		return theme.HighContrast()
	case "dark":
		return theme.Dark()
	case "light":
		return theme.Light()
	default:
		if s.themeContrast {
			return theme.HighContrast()
		}
		if s.themeDark {
			return theme.Dark()
		}
		return theme.Light()
	}
}

func (s *Shell) accent() color.NRGBA {
	return s.palette().Kind(s.ws.Active().Kind)
}

func (s *Shell) Draw(c *ui.Context) {
	widget.BeginFrame(c, s.revision)
	s.keyboardPointer.size = c.Size()
	if !s.keyboardPointer.enabled {
		ui.Scope(c, "keyboard-pointer-position", func() {
			s.keyboardPointer.start = geom.Pt(c.Size().W/2, c.Size().H/2)
			if point, ok := c.Pointer(); ok {
				s.keyboardPointer.start = point
			}
		})
	}
	s.themeDark, s.themeContrast = c.Theme.Dark, c.Theme.HighContrast
	var appearance *uitheme.Theme
	switch s.themeName {
	case "light":
		appearance = lightTangoTheme()
	case "dark":
		appearance = darkTangoTheme()
	case "highContrast":
		appearance = highContrastTangoTheme()
	}
	if size := s.st.Settings().InterfaceFontSize; size != 0 && size != 14 {
		if appearance == nil {
			appearance = c.Theme
		}
		if s.fontThemeBase != appearance || s.fontTheme.FontSize != float32(size) {
			s.fontThemeBase, s.fontTheme = appearance, resizeInterfaceTheme(appearance, float32(size))
		}
		appearance = s.fontTheme
	}
	if appearance == nil {
		s.draw(c)
		return
	}
	// A root override replaces the system theme on the runner. Scope the
	// app appearance to its controls so the system theme remains available.
	ui.ConfigProvider(c).Body(func() {
		ui.ConfigProvider(c).Theme(appearance).Body(func() { s.draw(c) })
	})
}

func (s *Shell) draw(c *ui.Context) {
	s.tickBackup(c)
	if s.commandLocale != "" && s.commandLocale != i18n.Locale() {
		localized := command.New()
		RegisterCommands(localized, s)
		s.reg.RefreshLabels(localized)
	}
	s.lastWidth = c.Size().W
	p := s.palette()
	widget.Configure(c, p, s.accent(), s.chrome)
	for _, key := range s.queuedKeys {
		s.handleShortcut(c, key)
	}
	s.queuedKeys = s.queuedKeys[:0]
	ui.Comp(c, applyZoomInput, s)
	if s.ws.Active().Kind != kind.PDF {
		s.resetRibbonTabs()
	}
	if view := s.activePDF(); view != nil && view.inlineText != nil {
		ui.Scope(c, "pdf-inline-text-outside", func() {
			if edit := view.inlineText; edit != nil {
				if bounds, ok := c.RectOf(edit.field); ok && c.PointerDownOutside(bounds) {
					s.finishPDFInlineText(view)
					widget.Changed(c)
				}
			}
		})
	}
	zone := ui.DropZone(c, func(bool) {
		root := ui.Column(c, func() {
			doc := s.ws.Active()
			if v := s.activeDocument(); v != nil && v.editor != nil && v.mode == wordReading {
				s.drawWordReading(c, v)
				return
			}
			if v := s.activeDocument(); v != nil && v.wordViewFlags.fullScreen {
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("doc.parity.exitFullScreen")).Text().Clicked() {
						v.wordViewFlags.fullScreen = false
					}
				}, layout.H(36), layout.PadSE(0, 12, 12), layout.Middle())
				s.drawWordDocument(c, doc, v)
				return
			}
			if view := s.activePDF(); view != nil && view.Reading {
				s.drawPDFReading(c, doc, view)
				return
			}
			if doc.Kind == kind.XLS {
				ui.Column(c, func() { s.drawTabs(c) }, layout.Shrink(0)).Clip()
			} else if doc.Kind == kind.PDF {
				ui.Comp(c, drawPDFTabs, shellDocument{s, doc})
			} else {
				s.measureDraw("tabs", func() { s.drawTabs(c) })
			}
			s.drawLegacyProgress(c)
			s.drawMacroNotice(c, doc)
			if v, ok := doc.Payload.(*versionPreview); ok {
				s.drawVersionPreview(c, v)
				return
			}
			if x := s.activeXLS(); x != nil && x.printView.open {
				s.drawXLSPrint(c, x)
				return
			}
			if v := s.activeDocument(); v != nil && v.print.open {
				s.drawWordPrint(c, v)
				return
			}
			if view := s.activePDF(); view != nil && view.printView.open {
				s.drawPDFPrint(c, view)
				return
			}
			if doc.Kind == kind.AI {
				if s.aiEnabled() {
					s.drawAI(c, &s.pdf.ai, 0)
				}
				return
			}
			if doc.Kind == kind.Tools {
				s.drawPDFTools(c)
				return
			}
			if doc.Kind == kind.Home {
				s.drawHome(c)
				return
			}
			if doc.Kind == kind.XLS {
				ui.Column(c, func() { s.drawMenuBar(c, doc) }, layout.Shrink(0)).Clip()
			} else if doc.Kind == kind.PDF {
				ui.Comp(c, drawPDFMenu, shellDocument{s, doc})
			} else {
				s.measureDraw("menubar", func() { s.drawMenuBar(c, doc) })
			}
			if !s.collapsed {
				ui.Comp(c, drawRibbonRegion, shellDocument{s, doc})
			} else {
				s.ribbonKeys.commands = s.ribbonKeys.commands[:0]
			}
			ui.Comp(c, drawDocumentRegion, shellDocument{s, doc})
			ui.Comp(c, drawStatusRegion, shellDocument{s, doc})
		}, layout.Grow(1), layout.Stretch()).Bg(p.App)
		root.PaintOver(s.keyboardPointer.paint)
		root.Focusable(input.CursorDefault)
		if c.Focused() == 0 {
			c.SetFocus(root.ID())
		}
	}).Highlight(false).Layout(layout.Grow(1))
	if paths := zone.Dropped(); len(paths) != 0 {
		switch s.ws.Active().Kind {
		case kind.Tools:
			if !s.pdf.tools.busy {
				s.addPDFToolFiles(paths)
			}
		case kind.AI:
			if s.aiEnabled() {
				s.convertAI(&s.pdf.ai, paths[0])
			}
		case kind.DOC:
			if chat := s.aiChats[s.ws.Active()]; s.aiEnabled() && chat != nil && chat.open && chat.markdown {
				s.convertAI(chat.markdownView, paths[0])
			} else {
				s.OpenPaths(paths)
			}
		default:
			s.OpenPaths(paths)
		}
		widget.Changed(c)
	}
	s.drawMacroManager(c)
	s.drawClose(c)
	s.drawSettings(c)
	s.drawOfficeProofing(c)
	s.drawXLSPrintSettings(c)
	s.drawHistory(c)
	s.drawTemplates(c)
	s.drawFormDesigner(c)
	s.drawPosterTemplates(c)
	s.drawDocumentProtection(c)
	s.drawLockedOffice(c)
	s.drawDocumentProperties(c)
	s.drawMissing(c)
	s.drawPalette(c)
	s.drawPDFPassword(c)
	s.drawBatch(c)
	s.drawCapture(c)
	s.drawPDFSaveConflict(c)
	s.drawWordSaveConflict(c)
	s.drawWordTextSave(c)
	s.drawXLSSave(c)
	s.drawPPTSaveConflict(c)
	widget.DrawPopups(c)
	s.ribbonKeys.execute = 0
	c.TerminalEvents(c.Focused(), s.captureKey)
}

func (s *Shell) measureDraw(phase string, draw func()) {
	if s.frameObserve == nil {
		draw()
		return
	}
	start := time.Now()
	draw()
	s.frameObserve(phase, time.Since(start))
}

var (
	lightTangoTheme        = sync.OnceValue(func() *uitheme.Theme { return NewTangoTheme(false, nil) })
	darkTangoTheme         = sync.OnceValue(func() *uitheme.Theme { return NewTangoTheme(true, nil) })
	highContrastTangoTheme = sync.OnceValue(func() *uitheme.Theme { return uitheme.HighContrast(darkTangoTheme()) })
)

func NewTangoTheme(dark bool, _ *uitheme.Color) *uitheme.Theme {
	p := theme.Light()
	options := []uitheme.Option{uitheme.WithPrimary(p.Accent)}
	if dark {
		p = theme.Dark()
		options = []uitheme.Option{uitheme.Dark(), uitheme.WithPrimary(p.Accent)}
	}
	t := uitheme.AntDesign(options...)
	t.BgLayout, t.BgContainer, t.BgElevated = p.App, p.Panel, p.Panel
	t.Text, t.TextSecondary, t.TextTertiary = p.Ink, p.Ink2, p.Ink3
	t.Border, t.BorderSecondary = p.Line, p.Hair
	t.FontFamily = "PingFang SC, Microsoft YaHei, Segoe UI, sans-serif"
	return t
}

func (s *Shell) symbol(c *ui.Context, name string, size float32, ink color.NRGBA) {
	accent := s.accent()
	xls := s.activeXLS()
	ui.Div(c, layout.Size(size, size), layout.Shrink(0)).Paint(func(list *paint.List, bounds geom.Rect) {
		if xls != nil {
			xls.paintSymbol(list, xlsSymbolKey{name, bounds, ink, accent, size == 26})
			return
		}
		icons.Draw(list, name, bounds, ink, accent, color.NRGBA{}, size == 26)
	})
}

func label(c *ui.Context, title string, size float32, ink color.NRGBA) *ui.Label {
	size = interfaceTextSize(c, size)
	return ui.Text(c, title).NoWrap().Size(size).LineHeight(size * 1.35).Color(ink)
}

func interfaceTextSize(c *ui.Context, size float32) float32 {
	return size * c.Theme.FontSize / 14
}

func resizeInterfaceTheme(base *uitheme.Theme, size float32) *uitheme.Theme {
	alias := uitheme.Alias{FontSize: size, FontSizeSM: size - 2, FontSizeLG: size + 2}
	t := *base
	t.FontSize, t.FontSizeSM, t.FontSizeLG, t.FontSizeXL = size, size-2, size+2, size+6
	return t.Override(uitheme.Components{
		Button:  uitheme.ButtonToken{Alias: alias, ContentFontSize: size},
		Input:   uitheme.InputToken{Alias: alias, InputFontSize: size, InputFontSizeSM: size, InputFontSizeLG: size + 2},
		Select:  uitheme.SelectToken{Alias: alias, OptionFontSize: size},
		Tooltip: uitheme.TooltipToken{Alias: alias, ContentFontSize: size - 2},
	})
}

func fitLabel(c *ui.Context, title string, width, size float32) string {
	if width <= 0 {
		return ""
	}
	style, options := c.TextStyle(interfaceTextSize(c, size), text.Regular), c.TextOpts(text.Options{NoWrap: true})
	if text.Measure(title, style, options).W <= width {
		return title
	}
	breaks := []int{0}
	var seg segmenter.Segmenter
	_ = seg.InitWithString(title)
	iter := seg.GraphemeIterator()
	for iter.Next() {
		g := iter.Grapheme()
		breaks = append(breaks, g.OffsetInBytes+g.LengthInBytes)
	}
	for lo, hi := 0, len(breaks); lo < hi; {
		mid := lo + (hi-lo)/2
		if text.Measure(title[:breaks[mid]]+"…", style, options).W <= width {
			lo = mid + 1
		} else {
			hi = mid
		}
		if lo == hi {
			return title[:breaks[max(0, lo-1)]] + "…"
		}
	}
	return "…"
}

func buttonHit(c *ui.Context, box *ui.Box, name string, disabled bool, bg color.NRGBA) ui.Interaction {
	box.Semantics(a11y.RoleButton, name)
	if disabled {
		box.A11yState(a11y.Disabled).Opacity(.45)
		return box.Interact(input.CursorDefault)
	}
	hit := box.Focusable(input.CursorPointer)
	if hit.Hovered() || hit.FocusVisible() {
		box.Bg(bg)
	}
	if hit.FocusVisible() {
		box.Border(2, popupFocusColor(c))
	}
	return hit
}

func popupFocusColor(c *ui.Context) color.NRGBA {
	if c.Theme.HighContrast {
		return theme.HighContrast().Accent
	}
	if c.Theme.Dark {
		return theme.Dark().Accent
	}
	return theme.Light().AccentH
}

func (s *Shell) close(id string) {
	for _, d := range s.ws.Docs() {
		if d.ID == id {
			if v, ok := d.Payload.(*pdfDocument); ok {
				s.finishPDFInlineText(v)
			}
			if x, ok := d.Payload.(*xlsDocument); ok && x.edit != nil {
				if !x.commitBeforeSave() {
					return
				}
			}
			defer s.changed()
			if s.ws.Close(id) {
				s.closeDoc, s.closeOpen = d, true
			} else {
				s.releaseOfficeWindow(d)
				s.releasePDF(d)
				s.releaseXLS(d)
				releaseVersionPreview(d)
			}
			return
		}
	}
}

func (s *Shell) drawClose(c *ui.Context) {
	if s.closeDoc == nil {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("pdf.unsavedChanges"), OK: i18n.T("shell.commands.save"), Alternate: i18n.T("shell.shell.donTSave"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Text(c, i18n.T("tabs.unsavedDocument", "title", s.closeDoc.DisplayTitle())).Color(s.palette().Ink)
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			if v, ok := s.closeDoc.Payload.(*diagramDocument); ok {
				if !s.saveDiagram(s.closeDoc, v, false) {
					return false
				}
				s.finishClose(s.closeDoc)
				return true
			}
			if v, ok := s.closeDoc.Payload.(*pptDocument); ok {
				return s.savePPT(s.closeDoc, v, false, false, true) || s.pptSave.open
			}
			if v, ok := s.closeDoc.Payload.(*wordDocument); ok {
				if !s.saveWord(s.closeDoc, v, false, false, true) {
					return s.docSave.conflictOpen
				}
				return true
			}
			if x, ok := s.closeDoc.Payload.(*xlsDocument); ok {
				if s.saveXLS(x, false, true) {
					s.finishXLSClose(x)
					return true
				}
				return s.xlsSaveDoc == x
			}
			if v, ok := s.closeDoc.Payload.(*pdfDocument); ok {
				if !s.savePDF(s.closeDoc, v, false, true) {
					return s.pdf.conflictOpen
				}
			}
			s.finishClose(s.closeDoc)
			return true
		},
		OnAlternate: func() bool {
			if x, ok := s.closeDoc.Payload.(*xlsDocument); ok {
				s.finishXLSClose(x)
			} else {
				s.finishClose(s.closeDoc)
			}
			return true
		},
	}, &s.closeOpen)
	if !s.closeOpen {
		s.closeDoc = nil
		s.pptWindows.closing = false
	}
}

func (s *Shell) finderLabel() string {
	if s.chrome == keys.Mac {
		return i18n.T("shell.shell.showInFinder")
	}
	return i18n.T("shell.shell.showInFileExplorer")
}

func (s *Shell) reveal(path string) {
	if s.revealPath != nil {
		if err := s.revealPath(path); err != nil {
			widget.Toast(i18n.T("shell.shell.couldnTShowTheFile") + err.Error())
		}
	}
}

func (s *Shell) run(c *ui.Context, action string) {
	if err := s.reg.Run(strings.TrimSpace(action)); err == nil {
		widget.Changed(c)
	}
}
