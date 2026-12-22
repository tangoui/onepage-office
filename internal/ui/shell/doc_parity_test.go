package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/ribbon"
)

func TestWordParityReviewCommandsDoNotAccumulate(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driverFor(s)
	for range 3 {
		for _, tab := range s.wordTabs(s.ws.Active()) {
			if tab.Name != "ribbon.tab.review" {
				continue
			}
			var speech, translation int
			for _, action := range tab.Items {
				switch action.Action {
				case "d:readAloud":
					speech++
				case "d:translate":
					translation++
				}
			}
			if speech != 1 || translation != 1 {
				t.Fatalf("review has %d speech and %d translation controls", speech, translation)
			}
		}
	}
	for _, action := range ribbon.Actions(kind.DOC) {
		if action == "d:readAloud" || action == "d:translate" {
			t.Fatalf("dynamic action %s leaked into the shared ribbon", action)
		}
	}
}

func TestWordParityRibbonCommands(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	v := s.activeDocument()

	click(t, d, a11y.RoleButton, i18n.T("word.review.replace"))
	if !v.review.findOpen || v.review.findTab != 1 {
		t.Fatal("Replace did not open its own tab")
	}
	v.review.findOpen = false
	s.changed()
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	click(t, d, a11y.RoleButton, i18n.T("m6d.manuscript"))
	if !v.chinese.open || v.chinese.action != "grid" {
		t.Fatal("Manuscript grid did not open")
	}
	v.chinese.open = false
	s.changed()
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("m6d.mailMerge"))
	if !v.merge.openSignal().Peek() {
		t.Fatal("Mail merge did not open")
	}
	v.merge.openSignal().Set(false)
	s.changed()
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.reviewDisplay"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.review.original"))
	if v.review.mode != layout.Original {
		t.Fatal("Original revision display did not activate")
	}

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.tools"))
	click(t, d, a11y.RoleButton, i18n.T("policy.macros"))
	if !s.macros.open {
		t.Fatal("Macro manager did not open")
	}
}

func TestWordParityParagraphAndView(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	v := s.activeDocument()
	v.editor.Paste("First line")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.shading"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.appearance.lightBlue"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.border"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.bottomBorder"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.editMarks"))
	props := v.editor.CurrentParagraph()
	if props.Shading != "DBEAFE" || props.Borders["bottom"].Style != "single" || !v.wordViewFlags.editMarks {
		t.Fatalf("paragraph formatting or editing marks missing: %+v", props)
	}

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.tocLevel"))
	click(t, d, a11y.RoleMenuItem, "2 级")
	if headings := v.editor.Layout.Headings; len(headings) != 1 || headings[0].Level != 2 {
		t.Fatalf("TOC level did not reach the layout: %v", headings)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.noteSeparator"))
	if v.wordViewFlags.noteSeparator {
		t.Fatal("note separator did not toggle off")
	}

	v.editor.InsertBreak("page")
	v.editor.Paste("Second page")
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.twoPages"))
	pages := v.pageGeometry.positions
	if len(pages) != 2 || pages[0].y != pages[1].y || pages[0].x+pages[0].w >= pages[1].x {
		t.Fatalf("pages are not side by side: %+v", pages)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.eyeProtection"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.tableGridlines"))
	if !v.wordViewFlags.eyeProtection || v.wordViewFlags.tableGuides {
		t.Fatalf("view toggles = %+v", v.wordViewFlags)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.fullScreen"))
	if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("doc.parity.exitFullScreen")); !ok {
		t.Fatal("full-screen controls missing")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	if v.wordViewFlags.fullScreen {
		t.Fatal("Esc did not exit full-screen mode")
	}
}

func TestWordParityStylesAndImport(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	v := s.activeDocument()
	click(t, d, a11y.RoleButton, i18n.T("word.commands.moreStyles"))
	click(t, d, a11y.RoleMenuItem, fmt.Sprintf(i18n.T("doc.parity.heading"), 6))
	if got := v.editor.CurrentParagraph().StyleID; got != "Heading6" {
		t.Fatalf("heading style = %s", got)
	}
	click(t, d, a11y.RoleButton, i18n.T("word.commands.moreStyles"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.newStyle"))
	click(t, d, a11y.RoleTextbox, i18n.T("doc.parity.styleName"))
	d.Type("Editorial")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	click(t, d, a11y.RoleButton, i18n.T("word.commands.moreStyles"))
	click(t, d, a11y.RoleMenuItem, "Editorial")
	current := v.editor.CurrentParagraph().StyleID
	if current != "OnePageStyle1" {
		t.Fatalf("new style = %q", current)
	}
	click(t, d, a11y.RoleButton, i18n.T("word.commands.moreStyles"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.modifyStyle"))
	if !v.styleDialog.open || v.styleDialog.style.Peek().ID != current {
		t.Fatal("current style did not open for editing")
	}
	v.styleDialog.size.Set("24")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if size := v.editor.Document.Styles.ByID[current].Run.SizeHalfPt; size != 48 {
		t.Fatalf("modified style size = %v", size)
	}

	file := filepath.Join(t.TempDir(), "import.txt")
	if err := os.WriteFile(file, []byte("Imported one\nImported two"), 0600); err != nil {
		t.Fatal(err)
	}
	s.docSave.importPick = func() (string, error) { return file, nil }
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.insertDocument"))
	if got := v.editor.Document.BodyText(); got != "Imported one\nImported two" {
		t.Fatalf("imported body = %q", got)
	}

	v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.breaks"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.continuousSection"))
	sections := v.editor.Document.Sections
	if len(sections) != 2 || sections[0].EndBlock != 1 || sections[1].BreakType != "continuous" {
		t.Fatalf("inserted sections = %+v", sections)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.deleteSection"))
	if len(v.editor.Document.Sections) != 1 || v.editor.Document.BodyText() != "Imported one\nImported two" {
		t.Fatal("deleting the section break changed the document text")
	}
}

func TestWordParityCoverAndBookmark(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("Document body")
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.coverPage"))
	click(t, d, a11y.RoleTextbox, i18n.T("shell.properties.title"))
	d.Type("Report cover")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.insert"))
	if len(v.pages()) != 2 || !strings.HasPrefix(v.editor.Document.BodyText(), "Report cover") {
		t.Fatalf("cover did not precede the body on its own page: %d pages, %q", len(v.pages()), v.editor.Document.BodyText())
	}

	v.editor.SetCaret(docview.Pos{Path: []int{1}, Offset: 3}, false)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.bookmark"))
	click(t, d, a11y.RoleTextbox, i18n.T("doc.parity.bookmarkName"))
	d.Type("Body")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.bookmarkAdd"))
	if marks := v.editor.Bookmarks(); len(marks) != 1 || marks[0].Name != "Body" ||
		docview.Compare(marks[0].Position, docview.Pos{Path: []int{1}, Offset: 3}) != 0 {
		t.Fatalf("bookmark list = %+v", marks)
	}
	v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("word.review.goTo"))
	if got := v.editor.Selection.Focus; docview.Compare(got, docview.Pos{Path: []int{1}, Offset: 3}) != 0 {
		t.Fatalf("bookmark navigation jumped to %+v", got)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.bookmark"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.delete"))
	if len(v.editor.Bookmarks()) != 0 || !v.editor.Undo() || len(v.editor.Bookmarks()) != 1 {
		t.Fatal("bookmark deletion did not participate in undo")
	}
}

func TestWordParityBlankPageAndNotes(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	e := v.editor
	e.Paste("FirstSecond")
	e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.blankPage"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.view.portrait"))
	if len(v.pages()) != 3 {
		t.Fatalf("expected a blank page between the two text sections, got %d pages", len(v.pages()))
	}
	if !e.Undo() {
		t.Fatal("could not undo blank page")
	}
	e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
	first := e.InsertNote(false, "First note")
	e.SetCaret(docview.Pos{Path: []int{0}, Offset: 9}, false)
	second := e.InsertNote(false, "Second note")
	e.SetCaret(docview.Pos{Path: []int{0}}, false)
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.nextFootnote"))
	if pos := e.Selection.Focus; docview.Compare(pos, e.NoteAnchors()[0].Pos) != 0 || e.NoteAnchors()[0].ID != first {
		t.Fatalf("first footnote: position %+v", pos)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.nextFootnote"))
	if pos := e.Selection.Focus; docview.Compare(pos, e.NoteAnchors()[1].Pos) != 0 || e.NoteAnchors()[1].ID != second {
		t.Fatalf("second footnote: position %+v", pos)
	}
}

func TestWordParityRibbonScreenshots(t *testing.T) {
	dir := os.Getenv("ONEPAGE_DOC_RIBBON_SCREENSHOTS")
	if dir == "" {
		t.Skip("ONEPAGE_DOC_RIBBON_SCREENSHOTS is unset")
	}
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	for _, tab := range []string{"home", "insert", "page", "references", "review", "view", "tools"} {
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab."+tab))
		if err := d.SavePNG(filepath.Join(dir, tab+".png")); err != nil {
			t.Fatal(err)
		}
	}
}
