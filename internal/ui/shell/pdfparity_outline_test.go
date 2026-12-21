package shell

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestPDFParityBookmarkTreeAndView(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("outline")})
	d := driverFor(s)
	v := s.activePDF()
	v.Jump(1, 80, false)
	d.Settle()
	click(t, d, a11y.RoleTab, "编辑")
	click(t, d, a11y.RoleButton, "书签")
	click(t, d, a11y.RoleCombobox, "书签操作")
	click(t, d, a11y.RoleOption, "添加子书签")
	click(t, d, a11y.RoleButton, "Chapter 1")
	click(t, d, a11y.RoleTextbox, "书签名称")
	d.Type("Review")
	click(t, d, a11y.RoleButton, "确定")
	if v.pageAdjust.open {
		t.Fatal("could not add child bookmark")
	}
	v.Jump(1, 155, false)
	d.Settle()
	click(t, d, a11y.RoleButton, "书签")
	click(t, d, a11y.RoleCombobox, "书签操作")
	click(t, d, a11y.RoleOption, "设为当前视图位置")
	if v.pageAdjust.bookmarkOpSignal().Peek() != "position" || len(v.Outline) == 0 {
		t.Fatalf("bookmark operation = %q, current outline = %+v", v.pageAdjust.bookmarkOpSignal().Peek(), v.Outline)
	}
	click(t, d, a11y.RoleButton, "Review")
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "13-bookmarks.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(t, d, a11y.RoleButton, "确定")
	path := filepath.Join(t.TempDir(), "bookmarked.pdf")
	if err := v.Session.WriteCopy(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	eng, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := eng.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	outline := reopened.Outline()
	if len(outline) != 1 || len(outline[0].Children) != 2 {
		t.Fatalf("reopened outline = %+v", outline)
	}
	child := outline[0].Children[1]
	if child.Title != "Review" || child.Page != 1 || math.Abs(child.Y-155) > 1 {
		t.Fatalf("child = %+v", child)
	}
}
