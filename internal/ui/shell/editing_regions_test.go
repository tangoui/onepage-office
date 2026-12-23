package shell

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestEditingRegions(t *testing.T) {
	t.Run("PPT typing and drag", func(t *testing.T) {
		s := newTestShell(t, kind.PPT)
		tab := s.ws.Active()
		v := testPresentation(t)
		tab.Payload = v
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		at := geom.Pt(460, 285)
		d.Click(at)
		d.Key(input.KeyEnter, 0)
		d.Settle()
		clear(runs)
		d.Type("春季")
		d.Settle()
		if shape := v.editShape(); shape == nil || !strings.HasSuffix(shape.Text.PlainText(), "春季") || !tab.Dirty {
			t.Fatal("typing did not update the selected shape and save marker")
		}
		assertEditingRegions(t, d, runs, "PPT typing", "ribbon", "document", "status", "menubar", "ppt_notes")
		d.Key(input.KeyEscape, 0)
		d.Settle()

		d.Inject(input.Pointer{Kind: input.Press, Pos: at, Button: input.ButtonLeft})
		d.Settle()
		if len(v.view().Selected) != 1 || v.drag.mode != "move" {
			t.Fatalf("expected a shape drag, got %q", v.drag.mode)
		}
		id := v.view().Selected[0]
		before := v.view().Frame(id)
		clear(runs)
		next := geom.Pt(at.X+42, at.Y+25)
		d.Move(next)
		d.Settle()
		if v.view().Frame(id) == before {
			t.Fatal("shape did not move")
		}
		// The notes divider also listens for raw pointer movement.
		if os.Getenv("ONEPAGE_EDIT_REGION_BASELINE") == "" && runs["ppt_notes"] > 2 {
			t.Errorf("PPT drag rebuilt the notes divider %d times", runs["ppt_notes"])
		}
		assertEditingRegions(t, d, runs, "PPT drag", "ribbon", "document", "status", "menubar")
		d.Inject(input.Pointer{Kind: input.Release, Pos: next, Button: input.ButtonLeft})
		d.Settle()
	})

	t.Run("XLS editing and selection", func(t *testing.T) {
		s := newTestShell(t, kind.XLS)
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		x := s.activeXLS()
		t.Cleanup(func() { _ = x.book.Close() })
		grid, ok := d.A11yFind(a11y.RoleGrid, i18n.T("sheet.grid.worksheetGrid"))
		if !ok {
			t.Fatal("missing worksheet grid")
		}
		_, view := x.current()
		clear(runs)
		d.Move(geom.Pt(grid.Bounds.X+view.grid.Cols()[0].End, grid.Bounds.Y+view.grid.HeaderHeight/2))
		d.Settle()
		if d.Cursor() != input.CursorResizeEW {
			t.Fatal("column resize hover did not change the cursor")
		}
		assertEditingRegions(t, d, runs, "XLS header hover", "ribbon", "document", "status")
		d.Click(geom.Pt(grid.Bounds.X+58, grid.Bounds.Y+34))
		d.Settle()
		clear(runs)
		d.Type("a")
		d.Settle()
		if x.edit == nil {
			t.Fatal("typing did not open the editor")
		}
		assertEditingRegions(t, d, runs, "XLS start editor", "ribbon", "document")
		clear(runs)
		d.Type("字")
		d.Settle()
		if value := x.edit.cell.Snapshot().String(); value != "a字" {
			t.Fatalf("editor text = %q", value)
		}
		assertEditingRegions(t, d, runs, "XLS typing", "ribbon", "document", "status")
		d.Key(input.KeyEscape, 0)
		d.Settle()
		if x.edit != nil {
			t.Fatal("Escape did not close the editor")
		}
		before := view.Active()
		clear(runs)
		d.Key(input.KeyRight, 0)
		d.Settle()
		if got := view.Active(); got.Col != before.Col+1 || got.Row != before.Row {
			t.Fatalf("selection = %+v after %+v", got, before)
		}
		assertEditingRegions(t, d, runs, "XLS selection", "document")
	})

	t.Run("PDF annotation preview", func(t *testing.T) {
		s := openPDFParityFixture(t)
		v := s.activePDF()
		s.setPDFTool(v, "rect")
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		page, ok := d.A11yFind(a11y.RoleGroup, fmt.Sprintf(i18n.T("pdf.pdfPage"), 1))
		if !ok {
			t.Fatal("missing first PDF page")
		}
		start := geom.Pt(page.Bounds.X+100, page.Bounds.Y+120)
		d.Inject(input.Pointer{Kind: input.Press, Pos: start, Button: input.ButtonLeft})
		d.Settle()
		if v.annotGesture == nil {
			t.Fatal("missing rectangle gesture")
		}
		clear(runs)
		end := geom.Pt(start.X+80, start.Y+45)
		d.Move(end)
		d.Settle()
		if g := v.annotGesture; g == nil || g.start == g.end {
			t.Fatal("rectangle preview did not move")
		}
		assertEditingRegions(t, d, runs, "PDF preview", "ribbon", "document", "status", "tabs", "menubar")
		d.Inject(input.Pointer{Kind: input.Release, Pos: end, Button: input.ButtonLeft})
		d.Settle()
	})

	t.Run("Word selection drag", func(t *testing.T) {
		s := viewportTestShell(t, kind.DOC)
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		var para *a11y.Node
		for _, node := range d.AccessibilityTree().Nodes() {
			if node.Role == a11y.RoleParagraph && strings.HasPrefix(node.Name, "A word document") {
				para = node
				break
			}
		}
		if para == nil {
			t.Fatal("missing document paragraph")
		}
		start := geom.Pt(para.Bounds.X+5, para.Bounds.Y+7)
		end := geom.Pt(start.X+85, start.Y)
		d.Inject(input.Pointer{Kind: input.Press, Pos: start, Button: input.ButtonLeft})
		d.Settle()
		clear(runs)
		d.Move(end)
		d.Settle()
		if s.activeDocument().editor.Selection.Empty() {
			t.Fatal("drag did not extend the selection")
		}
		assertEditingRegions(t, d, runs, "Word selection drag", "document", "status", "menubar")
		d.Inject(input.Pointer{Kind: input.Release, Pos: end, Button: input.ButtonLeft})
		d.Settle()
	})

	t.Run("Word dialog tab", func(t *testing.T) {
		s := viewportTestShell(t, kind.DOC)
		s.openWordPageSettings(s.activeDocument(), 0)
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		clear(runs)
		click(t, d, a11y.RoleTab, i18n.T("word.view.paper"))
		if node, ok := d.A11yFind(a11y.RoleTab, i18n.T("word.view.paper")); !ok || node.States&a11y.Selected == 0 {
			t.Fatal("paper tab is not selected")
		}
		// The dialog's outside-hit check may rebuild the outer chrome once.
		if os.Getenv("ONEPAGE_EDIT_REGION_BASELINE") == "" && (runs["menubar"] > 1 || runs["tabs"] > 1) {
			t.Errorf("dialog tab switch rebuilt the chrome more than once: %v", runs)
		}
		assertEditingRegions(t, d, runs, "Word dialog tab", "ribbon", "document", "status")
	})

	t.Run("XLS read-only dialog close", func(t *testing.T) {
		s := newTestShell(t, kind.XLS)
		runs := countRegionRuns(s)
		d := driverFor(s)
		t.Cleanup(d.Runner().Close)
		x := s.activeXLS()
		t.Cleanup(func() { _ = x.book.Close() })
		if err := x.setCellInput("Sheet1", sheet.Ref{}, "=1/0"); err != nil {
			t.Fatal(err)
		}
		if err := x.openFormulaTool("x:formula-errors"); err != nil {
			t.Fatal(err)
		}
		s.changed()
		d.Settle()
		name := i18n.T("sheet.parity.errorCheck")
		if _, ok := d.A11yFind(a11y.RoleDialog, name); !ok {
			t.Fatal("error checker did not open")
		}
		clear(runs)
		d.Key(input.KeyEscape, 0)
		d.Settle()
		if _, ok := d.A11yFind(a11y.RoleDialog, name); ok {
			t.Fatal("error checker did not close")
		}
		assertEditingRegions(t, d, runs, "XLS dialog close", "ribbon", "document", "status")
	})
}

func assertEditingRegions(t *testing.T, d *ui.Driver, runs map[string]int, name string, unaffected ...string) {
	t.Helper()
	if os.Getenv("ONEPAGE_EDIT_REGION_BASELINE") == "" {
		for _, region := range unaffected {
			if runs[region] != 0 {
				t.Errorf("%s rebuilt unrelated %s %d times", name, region, runs[region])
			}
		}
	}
	// The old formula bar leaves one glyph stale until an invalidation.
	// Compare its rebuilt pixels with the candidate's retained frame.
	if name == "XLS typing" && os.Getenv("ONEPAGE_EDIT_REGION_BASELINE") != "" {
		d.Runner().Invalidate()
		d.Settle()
	}
	t.Logf("%s regions %v", name, runs)
	t.Logf("%s snapshot pixels=%x accessibility=%x", name, sha256.Sum256(d.Image().Pix), editingTreeDigest(t, d.AccessibilityTree()))
	if os.Getenv("ONEPAGE_EDIT_REGION_BASELINE") == "" {
		assertViewportMatchesFullBuild(t, d)
	}
}

// Match the structure across two commits without comparing runner-assigned IDs.
func editingTreeDigest(t *testing.T, tree *a11y.Tree) [32]byte {
	t.Helper()
	nodes := tree.Nodes()
	order := make(map[a11y.NodeID]a11y.NodeID, len(nodes))
	for i, node := range nodes {
		order[node.ID] = a11y.NodeID(i + 1)
	}
	normalized := make([]a11y.Node, 0, len(nodes))
	for _, node := range nodes {
		n := *node
		n.ID, n.Parent = order[n.ID], order[n.Parent]
		n.LabelledBy, n.DescribedBy = order[n.LabelledBy], order[n.DescribedBy]
		n.Controls, n.ActiveDescendant = order[n.Controls], order[n.ActiveDescendant]
		n.Children = make([]a11y.NodeID, len(node.Children))
		for i, child := range node.Children {
			n.Children[i] = order[child]
		}
		normalized = append(normalized, n)
	}
	body, err := json.Marshal(struct {
		Nodes []a11y.Node
		Focus a11y.NodeID
	}{normalized, order[tree.Focus]})
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(body)
}
