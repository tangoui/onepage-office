package shell

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/slideview"
)

func (a *ribbonAudit) preparePicture() {
	a.t.Helper()
	a.picture = filepath.Join(a.dir, "audit.png")
	f, err := os.Create(a.picture)
	if err != nil {
		a.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := range 24 {
		for x := range 32 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 140, A: 255})
		}
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		a.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		a.t.Fatal(err)
	}
	if a.kind == kind.PPT {
		// Mono 8-bit PCM at 8 kHz, with a short square wave.
		audio := make([]byte, 44+800)
		copy(audio, "RIFF")
		binary.LittleEndian.PutUint32(audio[4:], uint32(len(audio)-8))
		copy(audio[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(audio[16:], 16)
		binary.LittleEndian.PutUint16(audio[20:], 1)
		binary.LittleEndian.PutUint16(audio[22:], 1)
		binary.LittleEndian.PutUint32(audio[24:], 8000)
		binary.LittleEndian.PutUint32(audio[28:], 8000)
		binary.LittleEndian.PutUint16(audio[32:], 1)
		binary.LittleEndian.PutUint16(audio[34:], 8)
		copy(audio[36:], "data")
		binary.LittleEndian.PutUint32(audio[40:], 800)
		for i := range audio[44:] {
			audio[44+i] = uint8(120 + (i/8)%2*16)
		}
		if err := os.WriteFile(filepath.Join(a.dir, "audit.wav"), audio, 0600); err != nil {
			a.t.Fatal(err)
		}
		// The video insertion command embeds container bytes. Playback is outside
		// this check. Use an ISO base media file-type box as an opaque payload.
		video := []byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isommp41")
		if err := os.WriteFile(filepath.Join(a.dir, "audit.mp4"), video, 0600); err != nil {
			a.t.Fatal(err)
		}
	}
	if a.kind == kind.DOC {
		model := docx.New()
		model.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Generated import source"}}})
		if err := model.Save(a.t.Context(), filepath.Join(a.dir, "source.docx")); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *ribbonAudit) fixture(tab string) *Shell {
	a.t.Helper()
	s := newTestShell(a.t, a.kind)
	doc := s.ws.Active()
	picture, err := os.ReadFile(a.picture)
	if err != nil {
		a.t.Fatal(err)
	}
	record := func(event string) { s.tabTitles["audit:external"] += event + " " }
	s.opener = func(kind.Kind) ([]string, error) { record("open"); return nil, nil }
	s.pdf.pickImage = func() ([]byte, error) { return picture, nil }
	s.pdf.output = func(string, string, bool) (string, error) {
		record("save PDF")
		return filepath.Join(a.dir, "pictures.pdf"), nil
	}
	s.pptSave.attachments.pick = func(string) (string, error) { return a.picture, nil }
	s.pptSave.media.openFile = func(opts dialog.FileOptions) ([]string, error) {
		name := "audit.wav"
		if len(opts.Filters) > 0 && slices.Contains(opts.Filters[0].Patterns, "*.mp4") {
			name = "audit.mp4"
		}
		return []string{filepath.Join(a.dir, name)}, nil
	}
	s.pptSave.media.message = func(dialog.MessageOptions) (int, error) { return 0, nil }
	s.pptSave.media.saveFile = func(dialog.FileOptions) (string, error) {
		record("save video")
		return "", dialog.ErrCanceled
	}
	s.xlsPickPictures = func(string) ([]string, error) { return []string{a.picture}, nil }
	s.xlsReadPicture = func() ([]byte, error) { return picture, nil }
	s.xlsWritePicture = func([]byte) error { record("copy image"); return nil }
	s.pptWindows.open = func(*workspace.Doc) { record("open window") }
	s.pptWindows.arrange = func(*workspace.Doc) { record("arrange windows") }
	s.pptWindows.arrangePPT = func(*workspace.Doc, string) { record("arrange PPT windows") }
	s.xlsArrangeAvailable = func() bool { return true }
	s.xlsArrangeWindows = func(xlsWindowLayout) { record("arrange sheets") }
	s.capture.source = func(context.Context, string) (image.Image, error) {
		return image.NewRGBA(image.Rect(0, 0, 32, 24)), nil
	}
	s.capture.excludeSource = s.capture.source
	s.docSave.attachmentPick = func() (string, error) { return a.picture, nil }
	s.docSave.objectPick = func() (string, error) { return filepath.Join(a.dir, "source.docx"), nil }
	s.docSave.importPick = s.docSave.objectPick
	s.docSave.mediaPick = func(bool) (string, error) { record("pick media"); return "", dialog.ErrCanceled }
	s.docSave.mergePick = func() (string, error) { record("pick merge source"); return "", dialog.ErrCanceled }

	switch a.kind {
	case kind.DOC:
		v := newWordDocument()
		doc.Payload = v
		e := v.editor
		e.Type("Alpha 中文審閱 audit text", time.Time{})
		e.Document.InsertParagraph(1, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Second paragraph: alpha and totals"}}})
		e.InsertTable(3, 3, true)
		e.Type("Table cell", time.Time{})
		tableSelection := e.Selection
		e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
		rel := e.Document.AddImage(picture, "png")
		img := &docx.Image{RelID: rel, WidthEMU: 457200, HeightEMU: 342900}
		e.InsertInline(img)
		v.insert.image = img
		if tab == "ribbon.tab.tableTools" || tab == "" {
			e.Selection = tableSelection
		} else {
			e.SetCaret(docview.Pos{Path: []int{0}}, false)
			e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, true)
		}
		if tab != "ribbon.tab.tableTools" && tab != "ribbon.tab.pictureTools" {
			e.FormatText(func(props *docx.RunProps) { props.Italic = true })
			e.FormatParagraphs(func(props *docx.ParaProps) { props.IndentLeftTwips = 360 })
		}
		s.wordClipboard.text = "Audit clipboard"
		e.MarkSaved()
	case kind.XLS:
		str := func(value string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: value}} }
		num := func(value float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: value}} }
		book := sheet.NewWorkbook()
		x := newXLSDocument(doc, book)
		doc.Payload = x
		if err := x.mutate(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{
			{str("Product"), str("Price"), str("Count")},
			{str("Apple 中文"), num(9), num(3)},
			{str("Pear"), num(5), num(2)},
			{str("Apple 中文"), num(9), {Formula: "SUM(C2:C3)"}},
		}}); err != nil {
			a.t.Fatal(err)
		}
		ws, view := x.current()
		if err := view.GoTo(ws, "A1:C4"); err != nil {
			a.t.Fatal(err)
		}
		x.updateSelection()
		x.clip, err = x.buildClip(false)
		if err != nil {
			a.t.Fatal(err)
		}
		book.MarkSaved()
	case kind.PPT:
		p := pptx.New()
		v := newPPTDocument(p)
		doc.Payload = v
		p.AddSlide(nil, len(p.Slides))
		// Apply-to-all must change a saved slide even when widget IDs are stable.
		p.Slides[1].Background = dml.Paint{Kind: "solidFill", Color: pptRGB("DBEAFE")}
		p.Slides[1].Touch()
		if !v.insertText("Alpha 中文審閱 audit slide", false) {
			a.t.Fatal("could not seed a presentation text box")
		}
		v.edit = nil
		textID := v.view().Selected[0]
		img, err := v.current().AddPicture(picture, "audit.png", v.fraction(.62, .19, .2, .2))
		if err != nil {
			a.t.Fatal(err)
		}
		if !v.insertTable(2, 2) {
			a.t.Fatal("could not seed a presentation table")
		}
		tableID := v.view().Selected[0]
		v.view().Selected = []int{textID}
		switch tab {
		case "ribbon.tab.pictureTools":
			v.view().Selected = []int{img.ID}
		case "ribbon.tab.tableTools":
			v.view().Selected = []int{tableID}
		case "ribbon.tab.textTools", "":
			v.startText(textID, slideview.Point{}, false)
		}
		s.pptClipboard = pptClipboardState{shapes: []pptx.Shape{v.view().Shape(textID)}, slide: v.current()}
		v.current().Transition = &pptx.Transition{Kind: "fade", DurMs: 500}
		v.current().Touch()
	}
	doc.Zoom = 110
	doc.Dirty = false
	return s
}

func (s *Shell) closeRibbonAuditFixture() {
	for _, doc := range s.ws.Docs() {
		if x, ok := doc.Payload.(*xlsDocument); ok && x.book != nil {
			_ = x.book.Close()
		}
	}
}

func (a *ribbonAudit) snapshot(s *Shell) (map[string]uint32, error) {
	for _, tab := range s.ws.Docs() {
		if tab.Kind != a.kind {
			continue
		}
		path := filepath.Join(a.dir, "snapshot."+map[kind.Kind]string{kind.DOC: "docx", kind.XLS: "xlsx", kind.PPT: "pptx"}[a.kind])
		var err error
		switch view := tab.Payload.(type) {
		case *wordDocument:
			err = view.editor.Document.Save(a.t.Context(), path)
		case *xlsDocument:
			err = view.book.WriteCopy(a.t.Context(), path)
		case *pptDocument:
			err = view.p.Save(a.t.Context(), path)
		default:
			return nil, fmt.Errorf("missing generated %s document", a.kind.Label())
		}
		if err != nil {
			return nil, err
		}
		z, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		parts := make(map[string]uint32)
		for _, file := range z.File {
			if !strings.HasPrefix(file.Name, "docProps/") && file.Name != "xl/calcChain.xml" {
				parts[file.Name] = file.CRC32
			}
		}
		return parts, nil
	}
	return nil, nil
}

func ribbonAuditView(s *Shell, d *ui.Driver) string {
	tab := s.ws.Active()
	state := fmt.Sprintf("%s|%d|%v|%s|%s|%s|%t|%t|%t", tab.ID, tab.Zoom, s.flags, d.Clipboard(),
		s.wordClipboard.text, s.tabTitles["audit:external"], s.capture.open, s.capture.busy, s.macros.disabled)
	if v := s.activeDocument(); v != nil {
		state += fmt.Sprintf("|%v|%v|%v|%v|%d|%f|%f|%t", v.mode, v.wordViewFlags,
			v.editor.Selection, v.editor.CurrentFont(), v.page, v.scrollX, v.scrollY, v.selectionOpen)
		state += fmt.Sprintf("|%t|%v|%d|%d|%d", v.editor.PainterActive(), v.review.mode,
			v.review.commentID, v.review.revisionID, v.review.sources.mode)
		state += fmt.Sprintf("|%t|%t|%t", v.review.hasComment, v.review.hasRevision, v.outlineOnRight)
	}
	if x := s.activeXLS(); x != nil {
		ws, v := x.current()
		state += fmt.Sprintf("|%s|%v|%t|%t|%t|%t|%t|%t|%t|%s|%t|%t", ws.Name(), v.Selection,
			v.hideGrid, v.showFormulas, v.eye, v.reading, x.hideFormulaBar, v.pageBreakPreview,
			x.shapeInsert.open, x.shapeInsert.preset, x.painter != nil, x.clip != nil)
		state += fmt.Sprintf("|%t|%v|%v|%v|%t", v.HideHeaders, v.precedentTrace, v.dependentTrace, v.invalidCells, v.showNotes)
	}
	if v := s.activePPT(); v != nil {
		state += fmt.Sprintf("|%d|%v|%d|%t|%t|%v|%t|%t|%t|%v", v.index, v.view().Selected, v.viewMode,
			v.hideNotes, v.fitWidth, v.flags, v.show != nil, v.brush != nil, v.edit != nil, v.home.mode)
		state += fmt.Sprintf("|%s|%t|%t|%t|%d|%v", v.home.align, v.home.intersect,
			!v.anim.transition.IsZero(), v.anim.preview.Active(d.Now()), v.anim.at, s.pptClipboard.shapes)
		state += fmt.Sprintf("|%d|%t|%t", len(v.wps.animationBrush), v.anim.noAnimationPreview, v.anim.noTransitionPreview)
	}
	return state
}

func ribbonAuditDisabledReason(s *Shell, control ribbonAuditControl, path []ribbonAuditStep) string {
	label := control.label
	if len(path) > 0 {
		label = path[len(path)-1].label
	}
	if control.action == "d:arrange-windows" {
		return "当前文档只有一个窗口"
	}
	if control.action == "p:record:screen" || strings.Contains(label, "录屏") {
		return "需要桌面录制服务与屏幕权限，样例中也没有录屏"
	}
	switch label {
	case "全部刷新", "数据查询":
		return "样例工作簿没有外部查询"
	case "取消隐藏…":
		return "样例工作簿没有隐藏工作表"
	case "删除工作表", "移动工作表", "隐藏工作表", "选定全部工作表", "跨工作表填充":
		return "样例工作簿只有一张工作表"
	case "取消冻结窗格":
		return "样例工作表尚未冻结窗格"
	case "删除背景图片":
		return "样例工作表没有背景图片"
	case "删除水印":
		return "样例工作表没有已设置的水印"
	case "此工作簿没有定义的名称":
		return "菜单说明，样例工作簿没有定义名称"
	case "没有可用的表格加载项":
		return "菜单说明，测试配置没有安装表格加载项"
	case "预设水印":
		return "分组标题，下方各个水印预设独立可点"
	case "删除节":
		if s.activePPT() != nil {
			return "当前演示没有节"
		}
		return "当前文档只有一节"
	case "重命名节", "删除所有节", "全部折叠", "全部展开":
		return "当前演示没有节"
	case "选择表格虚框", "将表格转换成文字":
		return "光标未位于表格内"
	case "显示源文档":
		return "尚未生成比较结果"
	case "同步滚动", "重设位置":
		return "当前文档未处于并排比较模式"
	case "等高", "等宽", "等大小":
		return "等尺寸至少需要选中两个对象"
	case "图片转PDF", "分页插入图片", "链接音频", "背景音乐", "链接背景音乐",
		"链接视频", "本地文件", "另存背景图片":
		return "该项依赖真实桌面文件对话框，headless 未绑定"
	case "截图时隐藏当前窗口":
		return "该项需要可被排除的真实桌面窗口"
	case "删除批注", "删除当前幻灯片中的所有批注", "删除演示文稿中的所有批注", "上一条批注", "下一条批注",
		"重置批注", "重置所有批注", "显示/隐藏批注", "显示所有批注":
		return "当前样例或选区没有可操作的批注"
	default:
		return "该项在当前样例状态下由应用标为禁用"
	}
}

func (a *ribbonAudit) prepareContext(s *Shell, tab string, control ribbonAuditControl, path []ribbonAuditStep) {
	a.t.Helper()
	label := control.label
	if len(path) > 0 {
		label = path[len(path)-1].label
	}
	switch a.kind {
	case kind.DOC:
		v := s.activeDocument()
		if label == i18n.T("ribbon.toolbar.onePage") {
			v.wordViewFlags.twoPages = true
		}
		if control.action == "d:view:page" {
			v.mode = wordWeb
		}
		e := v.editor
		switch label {
		case "清除样式":
			e.ApplyStyle("Heading1")
		case "嵌入型":
			s.setWordImageWrap(v, "left")
		case "删除页码":
			if err := e.SetHeaderFooter(0, "default", true, "", true); err != nil {
				a.t.Fatal(err)
			}
		case "纵向", "Letter", "一栏":
			e.EditSections(func(sections []docx.Section) []docx.Section {
				sections[0].Landscape = true
				sections[0].PageWTwips, sections[0].PageHTwips = 16838, 11906
				sections[0].Cols = 2
				return sections
			})
		case "删除目录":
			e.InsertTOC(3)
		case "更新目录":
			e.InsertFigureTable("Figure")
			e.InsertCaption("Figure", "Updated caption")
		case "更新索引":
			e.InsertIndex()
			e.MarkIndexEntry("Audit entry")
		case "删除水印":
			if err := e.SetWatermark(0, docx.Watermark{Text: "Audit watermark"}); err != nil {
				a.t.Fatal(err)
			}
		case "上一条脚注", "下一条脚注":
			e.InsertNote(false, "Footnote text")
			e.SetCaret(docview.Pos{Path: []int{0}}, false)
		case "上一条尾注", "下一条尾注":
			e.InsertNote(true, "Endnote text")
			e.SetCaret(docview.Pos{Path: []int{0}}, false)
		case "无":
			switch control.label {
			case "项目符号选项", "编号选项":
				e.SetList("decimal", "%1.")
			case "首字下沉":
				e.SetDropCap("drop")
			}
		}
		if tab == "ribbon.tab.review" {
			comment := e.AddComment("Audit", "Review example")
			e.SetTrackChanges(true)
			e.FormatText(func(p *docx.RunProps) { p.Bold = !p.Bold })
			e.SetTrackChanges(false)
			if label == "删除当前批注" {
				s.selectWordComment(v, comment)
			}
		}
	case kind.XLS:
		x := s.activeXLS()
		ws, view := x.current()
		position := ""
		var ops []sheet.Op
		area, name := view.Primary(), ws.Name()
		switch label {
		case "取消合并单元格":
			ops = append(ops, sheet.Merge{Sheet: name, Rng: xlsRange(1, 0, 1, 1)})
		case "取消隐藏行":
			ops = append(ops, sheet.SetHidden{Sheet: name, IsRow: true, Index: 2, Hidden: true})
		case "重新应用":
			criteria := xlsRange(0, 4, 1, 4)
			header := sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: "Product"}}
			pear := sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: "Pear"}}
			apple := sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: "Apple 中文"}}
			ops = append(ops,
				sheet.SetCells{Sheet: name, At: criteria.Start, Cells: [][]sheet.Cell{{header}, {pear}}},
				sheet.AdvancedFilter{Sheet: name, Source: area, Criteria: criteria},
				sheet.SetCells{Sheet: name, At: criteria.End, Cells: [][]sheet.Cell{{apple}}},
			)
		case "全部显示":
			ops = append(ops, sheet.SetFilter{Sheet: name, Rng: area, Col: 0, Allowed: []string{"Pear"}})
		case "清除高亮重复项":
			if err := x.addCondition(area, sheet.CondRule{Kind: sheet.CondDuplicate, Style: sheet.StylePatch{Fill: xlsPtr("FF0000")}}); err != nil {
				a.t.Fatal(err)
			}
		case "清除拒绝录入限制":
			ops = append(ops, sheet.SetDuplicateEntryRule{Sheet: name, Range: area})
		case "清除所选单元格的规则", "清除整个工作表的规则":
			if err := x.addCondition(area, sheet.CondRule{Kind: sheet.CondGreater, First: sheet.Value{Kind: sheet.Number, Num: 5}, Style: sheet.StylePatch{Fill: xlsPtr("FF0000")}}); err != nil {
				a.t.Fatal(err)
			}
		case "取消打印区域":
			ops = append(ops, sheet.SetPrintArea{Sheet: name, Range: &area})
		case "删除分页符", "重置所有分页符":
			ops = append(ops, sheet.ChangePageBreak{Sheet: name, At: sheet.Ref{Row: 2, Col: 1}})
		case "清除追踪", "移去引用箭头", "移去从属箭头":
			view.precedentTrace = []sheet.Range{xlsRange(1, 2, 2, 2)}
			view.dependentTrace = []sheet.Range{xlsRange(3, 2, 3, 2)}
		case "智能分列":
			position = "E2"
			ops = append(ops, sheet.SetCells{Sheet: name, At: sheet.Ref{Row: 1, Col: 4}, Cells: [][]sheet.Cell{
				{{Value: sheet.Value{Kind: sheet.String, Str: "red,blue,green"}}},
			}})
		case "圈释无效数据":
			ops = append(ops, sheet.SetValidation{Sheet: name, Range: xlsRange(1, 1, 1, 1),
				Rule: &sheet.ValidationRule{Type: "whole", Operator: "lessThan", First: "8"}})
		case "清除验证标识圈":
			view.invalidCells = []sheet.Ref{{Row: 1, Col: 1}}
		case "删除批注", "上一条", "下一条":
			if tab == "ribbon.tab.review" {
				ops = append(ops, sheet.SetSheetNote{Sheet: name, At: sheet.Ref{Row: 1, Col: 1}, Text: "Audit note"})
				if label == "删除批注" {
					position = "B2"
				}
			}
		case "折叠", "展开", "清除分级显示", "行", "列":
			if tab == "ribbon.tab.data" && (control.label == "取消组合" || label == "折叠" || label == "展开") {
				row := label != "列"
				ops = append(ops, sheet.ModifyOutline{Sheet: name, Mode: "group", Rows: row, First: 1, Last: 2})
				if label == "展开" {
					ops = append(ops, sheet.ModifyOutline{Sheet: name, Mode: "collapse", Rows: true, First: 1, Last: 2})
				}
			}
		case "普通":
			view.eye = true
		}
		if len(ops) > 0 {
			if err := x.mutate(ops...); err != nil {
				a.t.Fatal(err)
			}
		}
		switch {
		case control.action == "x:slicer":
			if err := x.mutate(sheet.InsertTable{Sheet: ws.Name(), Range: view.Primary()}); err != nil {
				a.t.Fatal(err)
			}
		case control.action == "x:evaluate-formula":
			position = "C4"
		case control.label == i18n.T("ribbon.toolbar.freezePanes"),
			tab == "ribbon.tab.page" && strings.Contains(label, "分页符"):
			position = "B3"
		}
		if position != "" {
			if err := view.GoTo(ws, position); err != nil {
				a.t.Fatal(err)
			}
			x.updateSelection()
		}
	case kind.PPT:
		v := s.activePPT()
		if control.action == "p:color" && len(path) == 0 && len(v.view().Selected) == 1 {
			if shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape); ok &&
				shape.Text != nil && len(shape.Text.Paras) > 0 && len(shape.Text.Paras[0].Runs) > 0 {
				shape.Text.Paras[0].Runs[0].Color = pptRGB("AB0255")
			}
		}
		switch label {
		case "组合", "横向分布", "纵向分布", "相对于最后选中的对象":
			v.view().SelectAll()
		case "取消组合":
			v.view().SelectAll()
			v.view().Group()
		case "置于底层", "下移一层":
			v.insertText("Topmost shape", false)
			v.edit = nil
		case "重置":
			v.current().Layout = v.p.Layouts[1]
		case "减少缩进":
			shape := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
			shape.Text.Paras[0].Level = 1
		case "水平居中":
			v.view().Move(slideview.Point{X: 1000000})
		case "无效果":
			v.setPPTShadow(true)
		case "跟随主题":
			v.current().Background = dml.Paint{Kind: "solidFill", Color: pptRGB("21A3CE")}
		case "宽屏（16:9）":
			v.resizeSlides(9144000, 6858000)
		}
		v.current().Touch()
		if tab == "ribbon.tab.animations" && control.action != "p:wps:smart-animation" {
			v.setAnimation(slideview.Effect{Kind: "entr", Preset: "1"})
		}
		if control.action == "p:view:normal" {
			v.viewMode = 2
		}
		if label == "相交选择" {
			v.home.intersect = false
		}
		if label == "相对于幻灯片" {
			v.home.align = "selected"
		}
		if label == "淡出" {
			v.current().Transition = &pptx.Transition{Kind: "push", DurMs: 500}
			v.current().Touch()
		}
	}
}

func TestRibbonFunctionalAuditRoundTrips(t *testing.T) {
	for _, k := range []kind.Kind{kind.DOC, kind.XLS, kind.PPT} {
		t.Run(k.Label(), func(t *testing.T) {
			a := &ribbonAudit{t: t, kind: k, dir: t.TempDir()}
			a.preparePicture()
			s := a.fixture("")
			defer s.closeRibbonAuditFixture()
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 900, Scale: .5, Accessibility: true})
			defer d.Runner().Close()
			d.Settle()
			switch k {
			case kind.DOC:
				v := s.activeDocument()
				v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
				v.editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, true)
				d.Settle()
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.bold"))
				path := filepath.Join(a.dir, "bold.docx")
				if err := v.editor.Document.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := docx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				run := model.Body[0].(*docx.Paragraph).Inlines[0].(*docx.Run)
				if run.Text != "Alpha" || !run.Props.Bold {
					t.Fatalf("reopened Word run = %+v", run)
				}
			case kind.XLS:
				click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.orientation"))
				click(t, d, a11y.RoleMenuItem, i18n.T("word.view.landscape"))
				path := filepath.Join(a.dir, "landscape.xlsx")
				if err := s.activeXLS().book.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := sheet.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				defer model.Close()
				if !model.ActiveSheet().PrintSettings().Landscape {
					t.Fatal("reopened sheet did not retain landscape orientation")
				}
			case kind.PPT:
				click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.transitions"))
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.push"))
				path := filepath.Join(a.dir, "transition.pptx")
				if err := s.activePPT().p.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := pptx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				if tr := model.Slides[0].Transition; tr == nil || tr.Kind != "push" {
					t.Fatalf("reopened slide transition = %+v", tr)
				}
			}
		})
	}
}
