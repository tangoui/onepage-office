package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/fontfallback"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type wordFontForm struct {
	font                                        docx.RunProps
	fontSize, fontShape, fontUnder, fontSpacing string
}

type wordParagraphForm struct {
	para                                          docx.ParaProps
	left, right, first, before, after, line, tabs string
	align, rule, outline                          string
	widow                                         bool
}

type wordFormatDialog struct {
	fontOpen, paraOpen, countOpen bool
	fontForm                      *ui.Signal[wordFontForm]
	paraForm                      *ui.Signal[wordParagraphForm]
}

var wordFonts = []struct{ label, east, latin string }{
	{"宋体", "SimSun", "Times New Roman"}, {"微软雅黑", "Microsoft YaHei", "Arial"},
	{"黑体", "SimHei", "Arial"}, {"楷体", "KaiTi", "Times New Roman"}, {"仿宋", "FangSong", "Times New Roman"},
	{"等线", "DengXian", "Arial"}, {"Arial", "Arial", "Arial"}, {"Times New Roman", "Times New Roman", "Times New Roman"},
}

var wordSizes = i18n.ByLocale(func() []struct {
	name       string
	halfPoints int
} {
	return []struct {
		name       string
		halfPoints int
	}{
		{i18n.T("word.commands.42Pt"), 84}, {i18n.T("word.commands.36Pt"), 72}, {i18n.T("word.commands.26Pt"), 52}, {i18n.T("word.commands.24Pt"), 48}, {i18n.T("ribbon.toolbar.22Pt"), 44}, {i18n.T("word.commands.18Pt"), 36},
		{i18n.T("ribbon.toolbar.16Pt"), 32}, {i18n.T("word.commands.15Pt"), 30}, {i18n.T("ribbon.toolbar.14Pt"), 28}, {i18n.T("ribbon.toolbar.12Pt"), 24}, {i18n.T("ribbon.toolbar.105Pt"), 21}, {i18n.T("ribbon.toolbar.9Pt"), 18},
	}
})

var wordAlign = []string{"left", "center", "right", "both"}
var wordAlignLabels = i18n.ByLocale(func() []string {
	return []string{i18n.T("ribbon.toolbar.alignLeft"), i18n.T("word.commands.center"), i18n.T("ribbon.toolbar.alignRight"), i18n.T("ribbon.toolbar.justify")}
})
var wordUnderline = []string{"none", "single", "double", "thick", "dotted", "wave"}
var wordUnderlineLabels = i18n.ByLocale(func() []string {
	return []string{i18n.T("ribbon.toolbar.none"), i18n.T("word.appearance.singleLine"), i18n.T("word.appearance.doubleLine"), i18n.T("word.commands.thickLine"), i18n.T("word.commands.dottedLine"), i18n.T("word.commands.wavyLine")}
})

var wordStyleOptions = i18n.ByLocale(func() []struct{ label, value, id string } {
	return []struct{ label, value, id string }{
		{i18n.T("ribbon.toolbar.normal2"), "p", "Normal"}, {i18n.T("ribbon.toolbar.heading1"), "h2", "Heading1"}, {i18n.T("ribbon.toolbar.heading2"), "h3", "Heading2"},
		{i18n.T("word.commands.heading3"), "h4", "Heading3"},
		{fmt.Sprintf(i18n.T("doc.parity.heading"), 4), "h5", "Heading4"},
		{fmt.Sprintf(i18n.T("doc.parity.heading"), 5), "h6", "Heading5"},
		{fmt.Sprintf(i18n.T("doc.parity.heading"), 6), "h7", "Heading6"},
		{i18n.T("ribbon.toolbar.quote"), "blockquote", "Quote"},
	}
})

var wordFormatCommands = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"d:border":              i18n.T("ribbon.toolbar.pageBorders"),
		"exec:increaseFontSize": i18n.T("ribbon.toolbar.increaseFontSize"), "exec:decreaseFontSize": i18n.T("ribbon.toolbar.decreaseFontSize"), "exec:removeFormat": i18n.T("ribbon.toolbar.clearFormatting"),
		"exec:bold": i18n.T("ribbon.toolbar.bold"), "exec:italic": i18n.T("ribbon.toolbar.italic"), "exec:underline": i18n.T("ribbon.toolbar.underline"), "exec:strikeThrough": i18n.T("ribbon.toolbar.strikethrough"),
		"exec:superscript": i18n.T("ribbon.toolbar.superscript"), "exec:subscript": i18n.T("ribbon.toolbar.subscript"), "exec:insertUnorderedList": i18n.T("ribbon.toolbar.bullets"),
		"exec:insertOrderedList": i18n.T("ribbon.toolbar.numbering"), "exec:outdent": i18n.T("ribbon.toolbar.decreaseIndent"), "exec:indent": i18n.T("ribbon.toolbar.increaseIndent"),
		"exec:justifyLeft": i18n.T("ribbon.toolbar.alignLeft"), "exec:justifyCenter": i18n.T("ribbon.toolbar.center"), "exec:justifyRight": i18n.T("ribbon.toolbar.alignRight"), "exec:justifyFull": i18n.T("ribbon.toolbar.justify"),
		"d:font": i18n.T("ribbon.toolbar.font"), "d:size": i18n.T("ribbon.toolbar.fontSize"), "d:fontdlg": i18n.T("ribbon.toolbar.font2"), "d:para": i18n.T("ribbon.toolbar.paragraph"),
		"d:fcolor": i18n.T("ribbon.toolbar.fontColor"), "d:hilite": i18n.T("ribbon.toolbar.highlight"), "d:count": i18n.T("ribbon.toolbar.wordCount"), "brush": i18n.T("ribbon.toolbar.formatPainter"),
	}
})

func (s *Shell) registerWordFormat(add func(command.Command)) {
	s.registerWordChinese(add)
	s.registerWordMailMerge(add)
	s.registerWordSpeech(add)
	s.registerWordTranslation(add)
	keys := make([]string, 0, len(wordFormatCommands()))
	for key := range wordFormatCommands() {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		add(command.Command{
			ID: key, Label: wordFormatCommands()[key], Enabled: s.wordReady,
			Checked: func() bool { return s.wordChecked(key) },
			Run: func(arg string) {
				// Registry arguments begin after the first colon.
				if key == "exec:underline" && arg == "underline" {
					arg = ""
				}
				s.wordFormatCommand(key, arg)
			},
		})
	}
	for _, option := range wordStyleOptions() {
		add(command.Command{
			ID: "d:block:" + option.value, Label: option.label, Enabled: s.wordReady,
			Run: func(string) { s.applyWordStyle(option.id) },
		})
	}
}

func (s *Shell) wordReady() bool {
	v := s.activeDocument()
	return v != nil && v.editor != nil
}

func (s *Shell) wordRibbonEnabled(it ribbon.Item) bool {
	if !s.wordReady() {
		return false
	}
	if _, ok := wordFormatCommands()[it.Action]; ok {
		return true
	}
	switch it.Label {
	case i18n.T("ribbon.toolbar.paste"), i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.copy"), i18n.T("ribbon.toolbar.select"), i18n.T("ribbon.toolbar.textTools"), i18n.T("ribbon.toolbar.pageFormatting"):
		return true
	}
	return false
}

func (s *Shell) wordChecked(action string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e := v.editor
	f := e.CurrentFont()
	switch action {
	case "brush":
		return e.PainterActive()
	case "exec:bold":
		return f.Bold
	case "exec:italic":
		return f.Italic
	case "exec:underline":
		return f.Underline != "" && f.Underline != "none"
	case "exec:strikeThrough":
		return f.Strike
	case "exec:superscript":
		return f.VertAlign == "superscript"
	case "exec:subscript":
		return f.VertAlign == "subscript"
	case "exec:insertUnorderedList", "exec:insertOrderedList":
		p := e.CurrentParagraph()
		level := e.Document.Numbering.Level(p.NumID, p.NumLevel)
		return p.NumID != 0 && (level.Format == "bullet") == strings.HasSuffix(action, "UnorderedList")
	case "exec:justifyLeft", "exec:justifyCenter", "exec:justifyRight", "exec:justifyFull":
		align := string(e.CurrentParagraph().Align)
		return align == wordJustify(action) || align == "" && action == "exec:justifyLeft"
	}
	return false
}

func wordJustify(action string) string {
	switch action {
	case "exec:justifyCenter":
		return "center"
	case "exec:justifyRight":
		return "right"
	case "exec:justifyFull":
		return "both"
	default:
		return "left"
	}
}

func wordHalfPoints(value string) int {
	for _, size := range wordSizes() {
		if size.name == value {
			return size.halfPoints
		}
	}
	n, _ := strconv.ParseFloat(value, 64)
	return int(math.Round(n * 2))
}

func wordSizeDisplay(half int) string {
	if half <= 0 {
		return i18n.T("ribbon.toolbar.105Pt")
	}
	for _, size := range wordSizes() {
		if size.halfPoints == half {
			return size.name
		}
	}
	return strconv.FormatFloat(float64(half)/2, 'f', -1, 64)
}

func wordFontDisplay(font docx.RunProps) string {
	name := font.FontEastAsia
	if name == "" {
		name = font.FontASCII
	}
	if name == "" {
		return "宋体"
	}
	display := name
	for _, option := range wordFonts {
		if name == option.east || name == option.label {
			display = option.label
			break
		}
	}
	available := text.Families()
	for _, family := range available {
		if strings.EqualFold(family, name) {
			return display
		}
	}
	return name + i18n.T("word.commands.replaced")
}

func (s *Shell) applyWordStyle(id string) {
	if v := s.activeDocument(); v != nil && v.editor != nil {
		v.editor.ApplyStyle(id)
		s.wordChanged(v)
	}
}

func (s *Shell) wordFormatCommand(key, arg string) {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return
	}
	e := v.editor
	active := e.CurrentFont()
	switch key {
	case "brush":
		e.StartPainter(arg == "sticky")
	case "d:border":
		s.openWordBorder(v)
	case "d:fontdlg":
		form := wordFontForm{font: active, fontSize: wordSizeDisplay(active.SizeHalfPt), fontShape: fontShape(active), fontUnder: active.Underline, fontSpacing: wordPoints(active.SpacingTwips)}
		if form.fontUnder == "" {
			form.fontUnder = "none"
		}
		v.format.fontForm = ui.NewSignal(form)
		v.format.fontOpen = true
	case "d:para":
		v.format.beginParagraph(e.CurrentParagraph())
	case "d:count":
		v.format.countOpen = true
	case "exec:insertUnorderedList", "exec:insertOrderedList":
		if s.wordChecked(key) {
			e.SetList("", "")
		} else if key == "exec:insertUnorderedList" {
			e.SetList("bullet", "•")
		} else {
			e.SetList("decimal", "%1.")
		}
	case "exec:justifyLeft", "exec:justifyCenter", "exec:justifyRight", "exec:justifyFull":
		e.FormatParagraphs(func(p *docx.ParaProps) { p.Align = docx.Align(wordJustify(key)) })
	case "exec:indent", "exec:outdent":
		delta := 360
		if key == "exec:outdent" {
			delta = -delta
		}
		e.FormatParagraphs(func(p *docx.ParaProps) { p.IndentLeftTwips = max(0, p.IndentLeftTwips+delta) })
	default:
		e.FormatText(func(p *docx.RunProps) {
			switch key {
			case "d:font":
				p.FontASCIITheme, p.FontEastAsiaTheme = "", ""
				for _, option := range wordFonts {
					if option.label == arg {
						p.FontEastAsia, p.FontASCII = option.east, option.latin
						return
					}
				}
				if arg != "" {
					p.FontEastAsia, p.FontASCII = arg, arg
				}
			case "d:size":
				if size := wordHalfPoints(arg); size > 0 {
					p.SizeHalfPt = size
				}
			case "d:fcolor":
				if arg == "none" || arg == "fcolor" || arg == "" {
					arg = "auto"
				}
				p.Color, p.ColorTheme = arg, ""
			case "d:hilite":
				if arg == "hilite" || arg == "" {
					arg = "yellow"
				}
				p.Highlight = arg
			case "exec:increaseFontSize", "exec:decreaseFontSize":
				size := active.SizeHalfPt
				if size <= 0 {
					size = 21
				}
				if key == "exec:increaseFontSize" {
					size += 2
				} else {
					size -= 2
				}
				p.SizeHalfPt = max(2, min(512, size))
			case "exec:removeFormat":
				*p = docx.RunProps{}
			case "exec:bold":
				p.Bold = !active.Bold
				p.BoldOff = active.Bold
			case "exec:italic":
				p.Italic = !active.Italic
				p.ItalicOff = active.Italic
			case "exec:strikeThrough":
				p.Strike = !active.Strike
				p.StrikeOff = active.Strike
			case "exec:underline":
				switch {
				case arg != "":
					p.Underline = arg
				case active.Underline == "" || active.Underline == "none":
					p.Underline = "single"
				default:
					p.Underline = "none"
				}
			case "exec:superscript", "exec:subscript":
				value := strings.TrimPrefix(key, "exec:")
				p.VertAlign = "baseline"
				if active.VertAlign != value {
					p.VertAlign = value
				}
			}
		})
	}
	s.wordChanged(v)
}

func (s *Shell) wordChanged(v *wordDocument) {
	if v == s.activeDocument() && v.editor != nil {
		v.speech.stop()
		s.ws.Active().Dirty = v.editor.Dirty()
		v.blinkStart = time.Now()
		s.refreshOtherWordWindows(s.ws.Active())
	}
}

func (s *Shell) handleWordButton(c *ui.Context, it ribbon.Item, hit ui.Interaction, bounds geom.Rect) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil || !s.wordRibbonEnabled(it) {
		return false
	}
	if (it.Dropdown || it.Kind == ribbon.Select) && s.openWordDropdown(c, bounds, it.Label) {
		return true
	}
	e := v.editor
	switch it.Label {
	case i18n.T("ribbon.toolbar.paste"):
		e.Paste(c.Window().ReadClipboard())
	case i18n.T("ribbon.toolbar.cut"), i18n.T("ribbon.toolbar.copy"):
		if txt := e.SelectedText(); txt != "" {
			c.Window().WriteClipboard(txt)
			s.wordClipboard.text, s.wordClipboard.format = txt, e.CurrentFont()
			if it.Label == i18n.T("ribbon.toolbar.cut") {
				e.Delete(false)
			}
		}
	case i18n.T("ribbon.toolbar.select"):
		e.SelectAll()
	case i18n.T("ribbon.toolbar.textTools"):
		s.wordFormatCommand("d:fontdlg", "")
	case i18n.T("ribbon.toolbar.pageFormatting"):
		s.wordFormatCommand("d:para", "")
	case i18n.T("ribbon.toolbar.formatPainter"):
		e.StartPainter(hit.Clicks >= 2)
	default:
		s.run(c, it.Action)
	}
	s.wordChanged(v)
	widget.Changed(c)
	return true
}

func (s *Shell) openWordDropdown(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e := v.editor
	var items []widget.MenuItem
	add := func(label, key, arg string) {
		items = append(items, widget.MenuItem{
			Label: label, Run: func() { s.wordFormatCommand(key, arg); widget.Changed(c) },
		})
	}
	switch title {
	case i18n.T("ribbon.toolbar.font"):
		for _, font := range wordFonts {
			add(font.label, "d:font", font.label)
		}
	case i18n.T("ribbon.toolbar.fontSize"):
		for _, size := range wordSizes() {
			add(size.name+"　"+wordSizeDisplayNumber(size.halfPoints), "d:size", size.name)
		}
	case i18n.T("word.commands.moreStyles"):
		items = s.wordStyleMenu(c, v)
	case i18n.T("ribbon.toolbar.select"):
		items = s.wordSelectionMenu(c, v)
	case i18n.T("ribbon.toolbar.underline"):
		for i, label := range wordUnderlineLabels() {
			add(label, "exec:underline", wordUnderline[i])
		}
	case i18n.T("ribbon.toolbar.fontColor"), i18n.T("ribbon.toolbar.highlight"):
		key := "d:fcolor"
		if title == i18n.T("ribbon.toolbar.highlight") {
			key = "d:hilite"
		}
		add(i18n.T("word.commands.noColor"), key, "none")
		for _, color := range []struct{ name, hex, highlight string }{
			{i18n.T("word.commands.black"), "000000", "black"}, {i18n.T("word.commands.red"), "ff0000", "red"}, {i18n.T("word.commands.yellow"), "ffff00", "yellow"}, {i18n.T("ribbon.toolbar.green"), "00ff00", "green"},
			{i18n.T("word.commands.cyan"), "00ffff", "cyan"}, {i18n.T("ribbon.toolbar.blue"), "0000ff", "blue"}, {i18n.T("word.commands.purple"), "ff00ff", "magenta"}, {i18n.T("word.commands.gray"), "c0c0c0", "lightGray"},
		} {
			value := color.hex
			if key == "d:hilite" {
				value = color.highlight
			}
			swatch := wordColor(color.hex, s.palette().Ink)
			items = append(items, widget.MenuItem{Label: color.name, Swatch: &swatch, Run: func() {
				s.wordFormatCommand(key, value)
				widget.Changed(c)
			}})
		}
	case i18n.T("ribbon.toolbar.bullets"), i18n.T("ribbon.toolbar.numbering"):
		var styles []struct{ label, format, pattern string }
		if title == i18n.T("ribbon.toolbar.bullets") {
			styles = []struct{ label, format, pattern string }{{i18n.T("word.commands.filledCircle"), "bullet", "•"}, {i18n.T("word.commands.hollowCircle"), "bullet", "○"}, {i18n.T("word.commands.square"), "bullet", "▪"}}
		} else {
			styles = []struct{ label, format, pattern string }{{"1. 2. 3.", "decimal", "%1."}, {"a) b) c)", "lowerLetter", "%1)"}, {i18n.T("word.commands.message513"), "chineseCounting", "%1、"}, {"I. II. III.", "upperRoman", "%1."}}
		}
		for _, sty := range styles {
			items = append(items, widget.MenuItem{Label: sty.label, Run: func() { e.SetList(sty.format, sty.pattern); s.wordChanged(v); widget.Changed(c) }})
		}
		items = append(items, widget.MenuItem{Label: i18n.T("ribbon.toolbar.none"), Run: func() { e.SetList("", ""); s.wordChanged(v); widget.Changed(c) }})
	case i18n.T("ribbon.toolbar.lineSpacing"):
		for _, factor := range []float64{1, 1.15, 1.5, 2, 2.5, 3} {
			items = append(items, widget.MenuItem{Label: fmt.Sprintf(i18n.T("word.commands.message514"), factor), Run: func() {
				e.FormatParagraphs(func(p *docx.ParaProps) { p.LineRule = "auto"; p.Line = int(math.Round(factor * 240)) })
				s.wordChanged(v)
				widget.Changed(c)
			}})
		}
		add(i18n.T("word.commands.paragraphOptions"), "d:para", "")
	case i18n.T("ribbon.toolbar.paste"):
		items = s.wordPasteMenu(c, v)
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func wordSizeDisplayNumber(half int) string {
	return strconv.FormatFloat(float64(half)/2, 'f', -1, 64)
}

func fontShape(p docx.RunProps) string {
	if p.Bold && p.Italic {
		return i18n.T("word.commands.boldItalic")
	}
	if p.Bold {
		return i18n.T("ribbon.toolbar.bold")
	}
	if p.Italic {
		return i18n.T("ribbon.toolbar.italic")
	}
	return i18n.T("ribbon.toolbar.general")
}

func wordOptions(values, labels []string) []ui.Option {
	result := make([]ui.Option, len(values))
	for i, value := range values {
		name := value
		if len(labels) > i {
			name = labels[i]
		}
		result[i] = ui.Option{Label: name, Value: value}
	}
	return result
}

func wordField(c *ui.Context, labelText string, field func()) {
	ui.Row(c, func() {
		label(c, labelText, 12, c.Theme.TextSecondary).Layout(uilayout.W(92), uilayout.Shrink(0))
		ui.Column(c, field, uilayout.Grow(1), uilayout.MinW(0))
	}, uilayout.Middle(), uilayout.Gap(8), uilayout.Grow(1), uilayout.MinW(0))
}

func wordTextValue(c *ui.Context, title string, read func() string, commit func(string)) {
	wordField(c, title, func() {
		value := controlDraft(c, "word-text", read())
		if ui.Input(c, value).A11yLabel(title).Layout(uilayout.Stretch()).Changed() {
			commit(value.Peek())
			widget.Changed(c)
		}
	})
}

func wordSelectValue(c *ui.Context, title string, read func() string, commit func(string), options []ui.Option) {
	wordField(c, title, func() {
		value := controlDraft(c, "word-select", read())
		if ui.Select(c, value, options).A11yLabel(title).Layout(uilayout.Stretch()).Changed() {
			commit(value.Peek())
			widget.Changed(c)
		}
	})
}

func wordTextSignal(c *ui.Context, title string, value *ui.Signal[string]) {
	wordField(c, title, func() {
		ui.Input(c, value).A11yLabel(title).Layout(uilayout.Stretch()).Changed()
	})
}

func wordSelectSignal(c *ui.Context, title string, value *ui.Signal[string], options []ui.Option) {
	wordField(c, title, func() {
		ui.Select(c, value, options).A11yLabel(title).Layout(uilayout.Stretch()).Changed()
	})
}

func (p *wordFormatDialog) beginParagraph(props docx.ParaProps) {
	form := wordParagraphForm{para: props}
	form.align = string(props.Align)
	if form.align == "" {
		form.align = "left"
	}
	form.rule = string(props.LineRule)
	if form.rule == "" {
		form.rule = "auto"
	}
	form.left, form.right, form.first = wordPoints(props.IndentLeftTwips), wordPoints(props.IndentRightTwips), wordPoints(props.IndentFirstTwips)
	form.before, form.after = wordPoints(props.SpacingBeforeTwips), wordPoints(props.SpacingAfterTwips)
	form.line = wordPoints(props.Line)
	if form.rule == "auto" {
		form.line = fmt.Sprintf("%g", float64(max(props.Line, 240))/240)
	}
	form.widow = props.WidowControl == nil || *props.WidowControl
	form.outline = "9"
	if props.OutlineSet {
		form.outline = strconv.Itoa(props.OutlineLevel)
	}
	form.tabs = ""
	for i, tab := range props.TabStopsTwips {
		if i > 0 {
			form.tabs += ", "
		}
		form.tabs += wordPoints(tab)
	}
	p.paraForm = ui.NewSignal(form)
	p.paraOpen = true
}

func wordPoints(twips int) string { return fmt.Sprintf("%g", float64(twips)/20) }
func parseWordNumber(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return max(-1e4, min(1e4, f))
}

func (s *Shell) drawWordFormatDialogs(c *ui.Context, v *wordDocument) {
	p := &v.format
	e := v.editor
	fontForm := formSignal(&p.fontForm)
	paraForm := formSignal(&p.paraForm)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.font"), Width: 520, Centered: true, Tabs: []string{i18n.T("ribbon.toolbar.font"), i18n.T("word.commands.characterSpacing")},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				if tab == 0 {
					var east, names []string
					for _, font := range wordFonts {
						east = append(east, font.east)
						names = append(names, font.label)
					}
					ui.Row(c, func() {
						wordSelectSignal(c, i18n.T("word.commands.eastAsianFont"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.font.FontEastAsia }), wordOptions(east, names))
						wordSelectSignal(c, i18n.T("word.commands.latinFont"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.font.FontASCII }), wordOptions([]string{"", "Arial", "Times New Roman", "Calibri"}, []string{i18n.T("word.commands.useEastAsianFont")}))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordSelectSignal(c, i18n.T("word.commands.fontStyle"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.fontShape }), wordOptions([]string{i18n.T("ribbon.toolbar.general"), i18n.T("ribbon.toolbar.italic"), i18n.T("ribbon.toolbar.bold"), i18n.T("word.commands.boldItalic")}, nil))
						wordTextSignal(c, i18n.T("ribbon.toolbar.fontSize"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.fontSize }))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordTextSignal(c, i18n.T("ribbon.toolbar.fontColor"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.font.Color }))
						wordSelectSignal(c, i18n.T("ribbon.toolbar.underline"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.fontUnder }), wordOptions(wordUnderline, wordUnderlineLabels()))
					}, uilayout.Gap(12))
					label(c, i18n.T("word.commands.effects"), 12, s.palette().Ink2)
					ui.Row(c, func() {
						ui.Checkbox(c, i18n.T("ribbon.toolbar.strikethrough"), ui.Field(fontForm, func(v *wordFontForm) *bool { return &v.font.Strike })).Changed()
						ui.Checkbox(c, i18n.T("word.commands.smallCaps"), ui.Field(fontForm, func(v *wordFontForm) *bool { return &v.font.SmallCaps })).Changed()
						wordSelectSignal(c, i18n.T("word.commands.position"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.font.VertAlign }), wordOptions([]string{"baseline", "superscript", "subscript"}, []string{i18n.T("word.commands.normal"), i18n.T("ribbon.toolbar.superscript"), i18n.T("ribbon.toolbar.subscript")}))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						emphasis := fontForm.Peek().font.Emphasis != "" && fontForm.Peek().font.Emphasis != "none"
						emphasisDraft := controlDraft(c, "word-font-emphasis", emphasis)
						if ui.Checkbox(c, i18n.T("word.commands.emphasisMarks"), emphasisDraft).Changed() {
							value := "none"
							if emphasisDraft.Peek() {
								value = "dot"
							}
							ui.Field(fontForm, func(v *wordFontForm) *string { return &v.font.Emphasis }).Set(value)
						}
						ui.Checkbox(c, i18n.T("word.commands.hidden"), ui.Field(fontForm, func(v *wordFontForm) *bool { return &v.font.Hidden })).Changed()
					}, uilayout.Gap(12))
				} else {
					wordTextSignal(c, i18n.T("word.commands.spacingPt"), ui.Field(fontForm, func(v *wordFontForm) *string { return &v.fontSpacing }))
				}
				label(c, i18n.T("ribbon.toolbar.preview"), 12, s.palette().Ink2)
				sample := e.SelectedText()
				if sample == "" {
					sample = i18n.T("word.commands.aabbcc")
				}
				preview, _ := docTextStyle(docFontSpec(fontForm.Peek().font), float64(max(14, wordHalfPoints(fontForm.Peek().fontSize)))/2, fontfallback.Chinese)
				ui.Row(c, func() {
					label(c, sample, max(12, preview.Size), wordColor(fontForm.Peek().font.Color, s.palette().Ink)).FontFamily(preview.FontFamily).
						Weight(preview.Weight).Ellipsis()
				}, uilayout.H(58), uilayout.Center(), uilayout.Middle()).Bg(s.palette().Panel2).Border(1, s.palette().Line)
			}, uilayout.Pad(16), uilayout.Gap(9))
		},
		OnOK: func() bool {
			form := fontForm.Peek()
			form.font.SizeHalfPt = max(2, wordHalfPoints(form.fontSize))
			form.font.Bold, form.font.Italic = strings.Contains(form.fontShape, i18n.T("ribbon.toolbar.bold")), strings.Contains(form.fontShape, i18n.T("ribbon.toolbar.italic"))
			form.font.BoldOff, form.font.ItalicOff, form.font.StrikeOff = !form.font.Bold, !form.font.Italic, !form.font.Strike
			form.font.Underline = form.fontUnder
			form.font.SmallCapsOff, form.font.HiddenOff = !form.font.SmallCaps, !form.font.Hidden
			form.font.SpacingTwips = int(math.Round(parseWordNumber(form.fontSpacing) * 20))
			fontForm.Set(form)
			e.FormatText(func(props *docx.RunProps) { *props = form.font })
			s.wordChanged(v)
			return true
		},
	}, &p.fontOpen)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("word.commands.paragraph"), Width: 520, Centered: true, Tabs: []string{i18n.T("word.commands.indentsAndSpacing"), i18n.T("word.commands.lineAndPageBreaks")},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				if tab == 0 {
					label(c, i18n.T("ribbon.toolbar.general"), 12, s.palette().Ink2)
					ui.Row(c, func() {
						wordSelectSignal(c, i18n.T("word.commands.alignment"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.align }), wordOptions(wordAlign, wordAlignLabels()))
						wordSelectSignal(c, i18n.T("word.commands.outlineLevel"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.outline }), wordOptions([]string{"9", "0", "1", "2"}, []string{i18n.T("word.commands.bodyText"), i18n.T("word.commands.level1"), i18n.T("word.commands.level2"), i18n.T("word.commands.level3")}))
					}, uilayout.Gap(12))
					label(c, i18n.T("word.commands.indentationPt"), 12, s.palette().Ink2)
					ui.Row(c, func() {
						wordTextSignal(c, i18n.T("word.commands.beforeText"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.left }))
						wordTextSignal(c, i18n.T("word.commands.firstLineIndent"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.first }))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordTextSignal(c, i18n.T("word.commands.afterText"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.right }))
						wordTextSignal(c, i18n.T("word.commands.tabs"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.tabs }))
					}, uilayout.Gap(12))
					label(c, i18n.T("word.commands.spacing"), 12, s.palette().Ink2)
					ui.Row(c, func() {
						wordTextSignal(c, i18n.T("word.commands.beforePt"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.before }))
						wordSelectSignal(c, i18n.T("ribbon.toolbar.lineSpacing"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.rule }), wordOptions([]string{"auto", "atLeast", "exact"}, []string{i18n.T("word.commands.multiple"), i18n.T("word.commands.atLeast"), i18n.T("word.commands.exactly")}))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordTextSignal(c, i18n.T("word.commands.afterPt"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.after }))
						wordTextSignal(c, i18n.T("word.commands.at"), ui.Field(paraForm, func(v *wordParagraphForm) *string { return &v.line }))
					}, uilayout.Gap(12))
					label(c, i18n.T("ribbon.toolbar.preview"), 12, s.palette().Ink2)
					ui.Column(c, func() {
						for _, width := range []float32{246, 231, 246, 150} {
							ui.Div(c, uilayout.Size(width, 3)).Bg(s.palette().Ink3)
						}
					}, uilayout.H(76), uilayout.Pad(10), uilayout.Gap(7)).Bg(s.palette().Panel2)
				} else {
					label(c, i18n.T("ribbon.toolbar.pageBreak"), 12, s.palette().Ink2)
					ui.Checkbox(c, i18n.T("word.commands.widowOrphanControl"), ui.Field(paraForm, func(v *wordParagraphForm) *bool { return &v.widow })).Changed()
					ui.Checkbox(c, i18n.T("word.commands.keepWithNext"), ui.Field(paraForm, func(v *wordParagraphForm) *bool { return &v.para.KeepNext })).Changed()
					ui.Checkbox(c, i18n.T("word.commands.pageBreakBefore"), ui.Field(paraForm, func(v *wordParagraphForm) *bool { return &v.para.PageBreakBefore })).Changed()
				}
			}, uilayout.Pad(16), uilayout.Gap(9))
		},
		OnOK: func() bool {
			form := paraForm.Peek()
			form.para.Align = docx.Align(form.align)
			form.para.LineRule = docx.LineRule(form.rule)
			form.para.Line = int(math.Round(parseWordNumber(form.line) * 20))
			if form.rule == "auto" {
				form.para.Line = int(math.Round(parseWordNumber(form.line) * 240))
			}
			form.para.OutlineLevel, _ = strconv.Atoi(form.outline)
			form.para.OutlineSet = true
			form.para.IndentLeftTwips = int(math.Round(parseWordNumber(form.left) * 20))
			form.para.IndentRightTwips = int(math.Round(parseWordNumber(form.right) * 20))
			form.para.IndentFirstTwips = int(math.Round(parseWordNumber(form.first) * 20))
			form.para.SpacingBeforeTwips = int(math.Round(parseWordNumber(form.before) * 20))
			form.para.SpacingAfterTwips = int(math.Round(parseWordNumber(form.after) * 20))
			widow := form.widow
			form.para.WidowControl = &widow
			form.para.TabStopsTwips = nil
			for _, value := range strings.FieldsFunc(form.tabs, func(r rune) bool { return r == ',' || r == '，' }) {
				if n := parseWordNumber(value); n > 0 {
					form.para.TabStopsTwips = append(form.para.TabStopsTwips, int(math.Round(n*20)))
				}
			}
			paraForm.Set(form)
			e.FormatParagraphs(func(props *docx.ParaProps) { *props = form.para })
			s.wordChanged(v)
			return true
		},
	}, &p.paraOpen)
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.wordCount"), Width: 360, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			n := e.WordCount()
			ui.Column(c, func() {
				for _, item := range []struct {
					name  string
					value int
				}{{i18n.T("word.commands.pages"), len(e.Layout.Pages)}, {i18n.T("word.commands.words"), n.Words},
					{i18n.T("word.commands.charactersNoSpaces"), n.NonSpace}, {i18n.T("word.commands.charactersWithSpaces"), n.Characters}, {i18n.T("word.commands.paragraphs"), n.Paragraphs},
					{i18n.T("word.commands.chineseCharacters"), n.CJK}, {i18n.T("word.commands.westernWords"), n.Western}} {
					ui.Row(c, func() {
						label(c, item.name, 13, s.palette().Ink2)
						ui.Div(c, uilayout.Grow(1))
						label(c, fmt.Sprint(item.value), 13, s.palette().Ink)
					}, uilayout.Middle())
				}
			}, uilayout.Gap(8), uilayout.Pad(16))
		},
	}, &p.countOpen)
}

func docFontSpec(font docx.RunProps) layout.FontSpec {
	return layout.FontSpec{Family: font.FontASCII, EastAsia: font.FontEastAsia, Bold: font.Bold, Italic: font.Italic}
}
