package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfToolFile struct {
	path       string
	pages      int
	size       int64
	selection  string
	mergeRange *ui.Signal[string]
	password   string
	bookmarks  []int
}
type pdfToolJob struct {
	mode           string
	files          []pdfToolFile
	out            string
	ranges         [][2]int
	stripBookmarks bool
	compression    ops.CompressionProfile
	language       string
	progress       func(string)
}
type pdfToolResult struct {
	before, after int64
	paths         []string
}
type pdfToolView struct {
	mode                        string
	merge                       []pdfToolFile
	split, compress, scan       []pdfToolFile
	initialized                 bool
	busy                        bool
	cancel                      context.CancelFunc
	message                     string
	dragFrom                    int
	compression                 ops.CompressionProfile
	passwordOpen, passwordRetry bool
	language                    string
	passwordPaths               []string
	passwordState               *ui.Signal[string]
	preserveBookmarksState      *ui.Signal[bool]
	splitForm                   *ui.Signal[pdfToolViewSplitFormValues]
}

type pdfToolViewSplitFormValues struct {
	splitMode string
	rangeText string
	countText string
}

func (d *pdfToolView) splitModeSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.splitForm), func(v *pdfToolViewSplitFormValues) *string { return &v.splitMode })
}

func (d *pdfToolView) rangeTextSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.splitForm), func(v *pdfToolViewSplitFormValues) *string { return &v.rangeText })
}

func (d *pdfToolView) countTextSignal() *ui.Signal[string] {
	return ui.Field(formSignal(&d.splitForm), func(v *pdfToolViewSplitFormValues) *string { return &v.countText })
}

func (d *pdfToolView) preserveBookmarksSignal() *ui.Signal[bool] {
	return formSignal(&d.preserveBookmarksState)
}

func (d *pdfToolView) passwordSignal() *ui.Signal[string] {
	return formSignal(&d.passwordState)
}

func runPDFTool(ctx context.Context, job pdfToolJob) (pdfToolResult, error) {
	if len(job.files) == 0 {
		return pdfToolResult{}, errors.New(i18n.T("pdf.toolpage.selectAPdfFile"))
	}
	switch job.mode {
	case "merge":
		if len(job.files) < 2 {
			return pdfToolResult{}, errors.New(i18n.T("pdf.toolpage.selectAtLeastTwoPdfFiles"))
		}
		dir, err := os.MkdirTemp("", "onepage-office-merge-")
		if err != nil {
			return pdfToolResult{}, err
		}
		defer os.RemoveAll(dir)
		paths := make([]string, 0, len(job.files))
		for i, f := range job.files {
			path := f.path
			fileCtx := ops.WithPassword(ctx, f.password)
			if f.password != "" {
				path = filepath.Join(dir, fmt.Sprintf("%d-unlocked.pdf", i))
				if err := ops.Unlock(fileCtx, f.path, path); err != nil {
					return pdfToolResult{}, err
				}
			}
			if f.selection != "" && f.selection != i18n.T("home.all") {
				pages := parsePDFRange(f.selection, f.pages)
				if len(pages) == 0 {
					return pdfToolResult{}, errors.New(i18n.T("pdf.annot.invalidPageRange"))
				}
				selected := filepath.Join(dir, fmt.Sprintf("%d.pdf", i))
				if err := ops.Extract(ctx, path, selected, pages); err != nil {
					return pdfToolResult{}, err
				}
				path = selected
			}
			paths = append(paths, path)
		}
		return pdfToolResult{paths: []string{job.out}}, ops.MergeWithBookmarks(ctx, job.out, !job.stripBookmarks, paths...)
	case "split":
		paths, err := ops.Split(ops.WithPassword(ctx, job.files[0].password), job.files[0].path, job.out, job.ranges)
		return pdfToolResult{paths: paths}, err
	case "compress":
		before, after, err := ops.CompressImages(ops.WithPassword(ctx, job.files[0].password), job.files[0].path, job.out, job.compression)
		return pdfToolResult{before: before, after: after, paths: []string{job.out}}, err
	case "ocr":
		return ocrPDFTool(ctx, job)
	default:
		return pdfToolResult{}, errors.New(i18n.T("pdf.toolpage.unknownPdfTool"))
	}
}

func (s *Shell) registerPDFToolPages(add func(command.Command)) {
	for _, item := range []struct {
		id, title string
		aliases   []string
	}{
		{"merge", i18n.T("home.mergePdf"), []string{"tools:merge", "merge"}}, {"split", i18n.T("home.splitPdf"), []string{"tools:split", "split"}},
		{"compress", i18n.T("home.compressPdf"), []string{"tools:compress", "zip"}},
		{"ocr", i18n.T("ribbon.toolbar.recognizeScans"), []string{"tools:ocr", "ocr"}},
	} {
		for _, id := range item.aliases {
			add(command.Command{ID: id, Label: item.title, Run: func(string) { s.openPDFTools(item.id) }})
		}
	}
}

func (s *Shell) openPDFTools(mode string) {
	t := &s.pdf.tools
	if !t.initialized {
		t.initialized = true
		t.preserveBookmarksSignal().Set(true)
		t.splitModeSignal().Set(i18n.T("pdf.toolpage.oneFilePerPage"))
		t.compression = ops.Balanced
		t.language = "chi_sim+eng"
		t.countTextSignal().Set("1")
	}
	if !t.busy {
		t.mode = mode
	}
	s.ws.OpenPanel(kind.Tools)
}

func (s *Shell) addPDFToolFiles(paths []string) {
	defer s.changed()
	t := &s.pdf.tools
	t.passwordPaths = append(t.passwordPaths[:0], paths...)
	t.passwordOpen = false
	t.passwordRetry = false
	t.passwordSignal().Set("")
	s.loadPDFToolFiles()
}

func (s *Shell) loadPDFToolFiles() {
	t := &s.pdf.tools
	for len(t.passwordPaths) != 0 {
		path := t.passwordPaths[0]
		if k, _ := kind.FromPath(path); k != kind.PDF {
			widget.Toast(i18n.T("pdf.toolpage.selectAPdfFile"))
			t.passwordPaths = t.passwordPaths[1:]
			continue
		}
		eng, err := compiledPDFEngine()
		if err != nil {
			widget.Toast(err.Error())
			return
		}
		doc, err := eng.Open(context.Background(), path, t.passwordSignal().Peek())
		if errors.Is(err, engine.ErrPassword) {
			t.passwordOpen, t.passwordRetry = true, t.passwordOpen
			return
		}
		t.passwordPaths = t.passwordPaths[1:]
		password := t.passwordSignal().Peek()
		t.passwordOpen = false
		t.passwordRetry = false
		t.passwordSignal().Set("")
		if err != nil {
			widget.Toast(err.Error())
			continue
		}
		f := pdfToolFile{path: path, pages: doc.PageCount(), selection: i18n.T("home.all"), password: password}
		for _, entry := range doc.Outline() {
			if entry.Page >= 0 {
				f.bookmarks = append(f.bookmarks, entry.Page+1)
			}
		}
		_ = doc.Close()
		if st, err := os.Stat(path); err == nil {
			f.size = st.Size()
		}
		switch t.mode {
		case "merge":
			f.mergeRange = ui.NewSignal(f.selection)
			t.merge = append(t.merge, f)
		case "split":
			t.split = []pdfToolFile{f}
		case "compress":
			t.compress = []pdfToolFile{f}
		case "ocr":
			t.scan = []pdfToolFile{f}
		}
		if t.mode != "merge" {
			t.passwordPaths = nil
			return
		}
	}
}

func (s *Shell) pickPDFToolFiles() {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	s.addPDFToolFiles(paths)
}

func (s *Shell) currentPDFToolFiles() []pdfToolFile {
	t := &s.pdf.tools
	switch t.mode {
	case "split":
		return t.split
	case "compress":
		return t.compress
	case "ocr":
		return t.scan
	default:
		return t.merge
	}
}

func pdfSplitRanges(file pdfToolFile, mode, rangeText, countText string) [][2]int {
	var ranges [][2]int
	switch mode {
	case i18n.T("pdf.toolpage.byPageRange"):
		for _, part := range strings.FieldsFunc(rangeText, func(r rune) bool { return r == ',' || r == '，' }) {
			p := parsePDFRange(strings.ReplaceAll(strings.TrimSpace(part), " ", ""), file.pages)
			if len(p) > 0 {
				ranges = append(ranges, [2]int{p[0], p[len(p)-1]})
			}
		}
	case i18n.T("pdf.toolpage.byBookmark"):
		starts := append([]int{1}, file.bookmarks...)
		slices.Sort(starts)
		starts = slices.Compact(starts)
		for i, start := range starts {
			end := file.pages
			if i+1 < len(starts) {
				end = starts[i+1] - 1
			}
			ranges = append(ranges, [2]int{start, end})
		}
	default:
		n, err := strconv.Atoi(countText)
		if err != nil || n < 1 {
			return nil
		}
		n = min(n, file.pages)
		for page := 1; page <= file.pages; page += n {
			ranges = append(ranges, [2]int{page, min(file.pages, page+n-1)})
		}
	}
	return ranges
}

func formatPDFBytes(size int64) string {
	if size >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	}
	return fmt.Sprintf("%.1f KB", float64(size)/1024)
}

func (s *Shell) drawPDFTools(c *ui.Context) {
	t := &s.pdf.tools
	p := s.palette()
	ui.Scroll(c, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				s.drawBadge(c, kind.PDF, 38, 36, 13)
				ui.Column(c, func() {
					label(c, i18n.T("home.pdfTools"), 19, p.Ink).Weight(text.Weight(700))
					label(c, i18n.T("pdf.toolpage.allProcessingHappensOnThisDeviceFilesStay"), 13, p.Ink3)
				}, layout.Gap(2))
			}, layout.Gap(12), layout.Middle())
			ui.Row(c, func() {
				for _, entry := range [][2]string{{"merge", i18n.T("ribbon.toolbar.merge")}, {"split", i18n.T("ribbon.toolbar.split")}, {"compress", i18n.T("ribbon.toolbar.compress")}, {"ocr", i18n.T("ribbon.toolbar.recognizeScans")}} {
					box := ui.Row(c, func() { label(c, entry[1], 13, p.Ink2) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Radius(7)
					if t.mode == entry[0] {
						box.Bg(p.Panel).Border(1, p.Line).A11yState(a11y.Selected)
					}
					hit := buttonHit(c, box, entry[1], t.busy, p.Hover)
					if hit.Clicked && !t.busy {
						t.mode = entry[0]
						t.message = ""
						widget.Changed(c)
					}
				}
			}, layout.Gap(4))
			s.drawPDFToolCard(c)
		}, layout.W(min(900, c.Size().W-56)), layout.Gap(16))
	}, layout.Grow(1), layout.MinH(0), layout.PadVH(24, 28), layout.AlignItems(layout.AlignCenter)).Bg(p.App)
	s.drawPDFToolPassword(c)
}

func (s *Shell) drawPDFToolPassword(c *ui.Context) {
	t := &s.pdf.tools
	if len(t.passwordPaths) == 0 || !t.passwordOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("pdf.enterPassword"), Width: 420, Centered: true, OK: i18n.T("shell.protection.open"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(t.passwordPaths[0]), 13, s.palette().Ink2)
				s.pdfFormRow(c, i18n.T("shell.protection.passwordToOpen"), func() {
					ui.Input(c, t.passwordSignal()).Password().A11yLabel(i18n.T("shell.protection.passwordToOpen")).Layout(layout.Grow(1)).Changed()
				})
				if t.passwordRetry {
					label(c, i18n.T("shell.protection.incorrectPasswordTryAgain"), 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			s.loadPDFToolFiles()
			return !t.passwordOpen
		}}, &t.passwordOpen)
	if !t.passwordOpen {
		t.passwordSignal().Set("")
		t.passwordPaths = nil
	}
}

func (s *Shell) drawPDFToolCard(c *ui.Context) {
	t := &s.pdf.tools
	p := s.palette()
	files := s.currentPDFToolFiles()
	ui.Column(c, func() {
		var action func()
		for i, f := range files {
			if t.mode == "merge" {
				ui.Key(c, fmt.Sprintf("%p", f.mergeRange), func() {
					if run := s.drawPDFToolFile(c, i, f); run != nil {
						action = run
					}
				})
			} else {
				s.drawPDFToolFile(c, i, f)
			}
		}
		if action != nil {
			action()
			widget.Changed(c)
		}
		if t.mode == "merge" || len(files) == 0 {
			ui.Row(c, func() {
				if ui.Button(c, i18n.T("pdf.toolpage.addFiles")).Disabled(t.busy).Clicked() {
					s.pickPDFToolFiles()
					widget.Changed(c)
				}
			}, layout.PadVH(10, 14))
		}
		if t.mode == "split" && len(files) > 0 {
			ui.Column(c, func() {
				ui.Select(c, t.splitModeSignal(), ui.Opts(i18n.T("pdf.toolpage.oneFilePerPage"), i18n.T("pdf.toolpage.byPageRange"), i18n.T("pdf.toolpage.byBookmark"))).A11yLabel(i18n.T("pdf.toolpage.splitMethod")).Disabled(t.busy).Changed()
				if t.splitModeSignal().Peek() == i18n.T("pdf.toolpage.byPageRange") {
					ui.Input(c, t.rangeTextSignal()).A11yLabel(i18n.T("pdf.toolpage.pageRanges")).Placeholder(i18n.T("pdf.toolpage.forExample1348912")).Disabled(t.busy).Changed()
				} else if t.splitModeSignal().Peek() != i18n.T("pdf.toolpage.byBookmark") {
					ui.Row(c, func() {
						label(c, i18n.T("pdf.toolpage.splitEvery"), 13, p.Ink2)
						ui.Input(c, t.countTextSignal()).A11yLabel(i18n.T("pdf.toolpage.pagesPerFile")).Width(64).Disabled(t.busy).Changed()
						label(c, i18n.T("pdf.toolpage.pagesIntoAFile"), 13, p.Ink2)
					}, layout.Gap(6), layout.Middle())
				}
			}, layout.PadVH(6, 14), layout.Gap(8))
		}
		if t.mode == "compress" && len(files) > 0 {
			s.drawPDFCompressionProfiles(c, t)
			label(c, i18n.T("pdf.toolpage.compressionLowersImageResolutionAndPreservesTextAnd"), 13, p.Ink2).Layout(layout.PadVH(8, 14))
		}
		if t.mode == "ocr" && len(files) > 0 {
			s.drawPDFOCRLanguages(c, t)
			label(c, i18n.T("pdf.toolpage.ocrMakesTextSearchableSelectableAndCopyableThe"), 13, p.Ink2).Layout(layout.PadVH(8, 14))
		}
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			status := t.message
			if t.mode == "merge" && status == "" {
				count := 0
				for _, f := range files {
					selection := f.mergeRange.Get(c)
					if selection == "" || selection == i18n.T("home.all") {
						count += f.pages
					} else {
						count += len(parsePDFRange(selection, f.pages))
					}
				}
				status = fmt.Sprintf(i18n.T("pdf.toolpage.filesTotalPagesAfterMerging"), len(files), count)
			}
			label(c, status, 13, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
			if t.busy {
				if ui.Button(c, i18n.T("pdf.print.cancel")).Clicked() {
					t.cancel()
					t.message = i18n.T("pdf.toolpage.canceling")
					widget.Changed(c)
				}
				return
			}
			if t.mode == "merge" {
				ui.Checkbox(c, i18n.T("pdf.toolpage.keepBookmarks"), t.preserveBookmarksSignal()).Changed()
			}
			title, required := i18n.T("pdf.toolpage.mergeIntoOnePdf"), 2
			if t.mode == "split" {
				title, required = i18n.T("pdf.toolpage.startSplitting"), 1
			} else if t.mode == "compress" {
				title, required = i18n.T("ribbon.toolbar.compress"), 1
			} else if t.mode == "ocr" {
				title, required = i18n.T("pdf.toolpage.startRecognition"), 1
			}
			ui.ConfigProvider(c).PrimaryColor(p.PDF).Body(func() {
				if ui.Button(c, title).Primary().Disabled(len(files) < required).Clicked() {
					s.startPDFTool()
					widget.Changed(c)
				}
			})
		}, layout.PadVH(12, 14), layout.Middle(), layout.Gap(12))
	}, layout.Gap(2)).Bg(p.Panel).Border(1, p.Line).Radius(10)
}

func (s *Shell) drawPDFToolFile(c *ui.Context, index int, f pdfToolFile) (action func()) {
	p := s.palette()
	t := &s.pdf.tools
	row := ui.Row(c, func() {
		if t.mode == "merge" {
			label(c, "⋮⋮", 16, p.Ink3)
		}
		s.drawBadge(c, kind.PDF, 26, 20, 9)
		ui.Column(c, func() {
			label(c, filepath.Base(f.path), 13, p.Ink).Ellipsis()
			label(c, fmt.Sprintf(i18n.T("pdf.toolpage.pages"), f.pages, formatPDFBytes(f.size)), 11, p.Ink3)
		}, layout.Grow(1), layout.MinW(0), layout.Gap(3))
		if t.mode == "merge" {
			ui.Input(c, f.mergeRange).A11yLabel(i18n.T("pdf.toolpage.pageRanges")).Width(135).Disabled(t.busy).Changed()
			for i, item := range [][2]string{{i18n.T("ribbon.toolbar.moveUp"), "up"}, {i18n.T("ribbon.toolbar.moveDown"), "down"}, {i18n.T("pdf.toolpage.remove"), "x"}} {
				box := ui.Row(c, func() { s.symbol(c, item[1], 14, p.Ink2) }, layout.Size(24, 24), layout.Center(), layout.Middle()).Radius(5)
				if buttonHit(c, box, item[0], t.busy || i == 0 && index == 0 || i == 1 && index == len(t.merge)-1, p.Hover).Clicked {
					action = func() {
						if i == 2 {
							t.merge = slices.Delete(t.merge, index, index+1)
						} else {
							s.movePDFToolFile(index, index+2*i-1)
						}
					}
				}
			}
		} else if ui.Button(c, i18n.T("pdf.toolpage.chooseAnotherFile")).Disabled(t.busy).Clicked() {
			s.pickPDFToolFiles()
			widget.Changed(c)
		}
	}, layout.H(62), layout.PadVH(10, 14), layout.Middle(), layout.Gap(10))
	ui.Div(c, layout.H(1)).Bg(p.Hair)
	if t.mode != "merge" || t.busy {
		return
	}
	for _, e := range c.PointerEvents() {
		if !row.Rect().Contains(e.Pos) || e.Button != input.ButtonLeft {
			continue
		}
		if e.Kind == input.Press && e.Pos.X < row.Rect().X+40 {
			t.dragFrom = index + 1
		}
		if e.Kind == input.Release && t.dragFrom != 0 {
			from := t.dragFrom - 1
			t.dragFrom = 0
			action = func() { s.movePDFToolFile(from, index) }
		}
	}

	return action
}
func (s *Shell) movePDFToolFile(from, to int) {
	t := &s.pdf.tools
	if from < 0 || to < 0 || from >= len(t.merge) || to >= len(t.merge) || from == to {
		return
	}
	f := t.merge[from]
	t.merge = slices.Delete(t.merge, from, from+1)
	t.merge = slices.Insert(t.merge, to, f)
}

func (s *Shell) startPDFTool() {
	t := &s.pdf.tools
	files := s.currentPDFToolFiles()
	if s.pdf.output == nil || len(files) == 0 || t.busy {
		return
	}
	job := pdfToolJob{mode: t.mode, files: slices.Clone(files), stripBookmarks: !t.preserveBookmarksSignal().Peek(), compression: t.compression, language: t.language}
	if t.mode == "merge" {
		for i := range job.files {
			file := &job.files[i]
			file.selection = file.mergeRange.Peek()
			file.mergeRange = nil
		}
	}
	base := strings.TrimSuffix(filepath.Base(files[0].path), filepath.Ext(files[0].path))
	name := base + i18n.T("pdf.toolpage.mergedPdf")
	if t.mode == "split" {
		job.ranges = pdfSplitRanges(files[0], t.splitModeSignal().Peek(), t.rangeTextSignal().Peek(), t.countTextSignal().Peek())
		if len(job.ranges) == 0 {
			widget.Toast(i18n.T("pdf.annot.invalidPageRange"))
			return
		}
		name = i18n.T("pdf.toolpage.splitFiles")
	} else if t.mode == "compress" {
		name = base + i18n.T("pdf.toolpage.compressedPdf")
	} else if t.mode == "ocr" {
		name = base + "（OCR）.pdf"
	}
	out, err := s.pdf.output(i18n.T("pdf.toolpage.chooseAnOutputLocation"), name, t.mode == "split")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if t.mode != "split" {
		if filepath.Ext(out) == "" {
			out += ".pdf"
		}
		for _, f := range files {
			if samePDFPath(f.path, out) {
				widget.Toast(i18n.T("shell.ofd.chooseADifferentSaveLocation"))
				return
			}
		}
	}
	job.out = out
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.busy = true
	t.message = i18n.T("pdf.toolpage.processing")
	post := s.pdf.post
	job.progress = func(message string) {
		if post != nil {
			post(func() { t.message = message })
		} else {
			t.message = message
		}
	}
	work := func() {
		result, err := runPDFTool(ctx, job)
		complete := func() {
			t.busy = false
			t.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				t.message = i18n.T("pdf.toolpage.canceled")
			case err != nil:
				t.message = err.Error()
			case job.mode == "compress":
				t.message = fmt.Sprintf(i18n.T("pdf.toolpage.compressionComplete"), formatPDFBytes(result.before), formatPDFBytes(result.after))
			case job.mode == "ocr":
				t.message = i18n.T("pdf.toolpage.recognitionCompleteSavedAs") + filepath.Base(job.out) + "”"
			case job.mode == "split":
				t.message = fmt.Sprintf(i18n.T("pdf.toolpage.splitIntoFiles"), len(result.paths))
			default:
				t.message = i18n.T("pdf.toolpage.mergedInto") + filepath.Base(job.out) + "”"
			}
		}
		defer cancel()
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) cancelPDFTool() {
	if cancel := s.pdf.tools.cancel; cancel != nil {
		cancel()
	}
}

func (s *Shell) drawPDFCompressionProfiles(c *ui.Context, t *pdfToolView) {
	p := s.palette()
	ui.Row(c, func() {
		for i, profile := range [][2]string{
			{i18n.T("pdf.toolpage.highQuality"), i18n.T("pdf.toolpage.bestForPrintingWithAlmostNoVisibleDifference")},
			{i18n.T("pdf.toolpage.balancedRecommended"), i18n.T("pdf.toolpage.clearOnScreenAndSuitableForEmail")},
			{i18n.T("pdf.toolpage.smallestFile"), i18n.T("pdf.toolpage.textStaysSharpImagesMayLookBlurry")},
		} {
			selected := t.compression == ops.CompressionProfile(i)
			card := ui.Column(c, func() {
				label(c, profile[0], 13, p.Ink).Strong()
				ui.Text(c, profile[1]).Size(12).Color(p.Ink3)
			}, layout.Grow(1), layout.Basis(0), layout.Pad(12), layout.Gap(4)).Bg(p.Panel).Border(1, p.Line).Radius(7)
			if selected {
				card.Border(1, p.PDF).A11yState(a11y.Selected)
			}
			if buttonHit(c, card, profile[0], t.busy, p.Hover).Clicked {
				t.compression = ops.CompressionProfile(i)
				widget.Changed(c)
			}
		}
	}, layout.PadVH(12, 14), layout.Gap(8))
}
