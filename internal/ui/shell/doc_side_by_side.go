package shell

import (
	"context"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type wordSideBySide struct {
	left, right *wordDocument
	title       string
	sync        bool
}

func (pair *wordSideBySide) follow(from *wordDocument, offset float32) {
	if !pair.sync {
		return
	}
	target := pair.left
	if from == pair.left {
		target = pair.right
	}
	target.scrollTarget = &offset
	formSignal(&target.viewportRevision).Notify()
}

func (s *Shell) registerWordSideBySide(add func(command.Command)) {
	pair := func() *wordSideBySide {
		if v := s.activeDocument(); v != nil {
			return v.sideBySide
		}
		return nil
	}
	add(command.Command{ID: "d:side-by-side", Label: i18n.T("doc.parity.sideBySide"), Enabled: func() bool {
		return s.wordReady() && (pair() != nil || s.opener != nil)
	}, Checked: func() bool { return pair() != nil }, Run: func(string) { s.toggleWordSideBySide() }})
	add(command.Command{ID: "d:sync-scrolling", Label: i18n.T("doc.parity.syncScrolling"), Enabled: func() bool {
		return pair() != nil
	}, Checked: func() bool {
		p := pair()
		return p != nil && p.sync
	}, Run: func(string) {
		p := pair()
		p.sync = !p.sync
		p.follow(p.left, p.left.scrollY)
	}})
	add(command.Command{ID: "d:reset-compare", Label: i18n.T("doc.parity.resetCompare"), Enabled: func() bool {
		return pair() != nil
	}, Run: func(string) {
		p := pair()
		start := float32(0)
		p.left.scrollTarget, p.right.scrollTarget = &start, &start
	}})
}

func (s *Shell) toggleWordSideBySide() {
	v := s.activeDocument()
	if pair := v.sideBySide; pair != nil {
		pair.right.sideBySide = nil
		v.sideBySide, v.scrollTarget = nil, nil
		return
	}
	paths, err := s.opener(kind.DOC)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	disk, _, _, err := loadWordFile(context.Background(), paths[0])
	if err != nil {
		widget.Toast(i18n.T("word.couldnTOpenTheFile") + err.Error())
		return
	}
	s.setWordView(v, wordPage)
	peer := newWordDocumentFor(disk)
	peer.comparisonPreview = true
	pair := &wordSideBySide{left: v, right: peer, title: filepath.Base(paths[0]), sync: true}
	v.sideBySide, peer.sideBySide = pair, pair
	pair.follow(v, v.scrollY)
}

func (s *Shell) drawWordSideBySide(c *ui.Context, tab *workspace.Doc, v *wordDocument, height float32) {
	pair := v.sideBySide
	const gap, titleHeight = 1, 30
	width := max(1, (c.Size().W-gap)/2)
	peerTab := workspace.Doc{ID: tab.ID + "-compare", Zoom: tab.Zoom}
	p := s.palette()
	ui.Row(c, func() {
		for _, side := range []struct {
			doc   *workspace.Doc
			view  *wordDocument
			title string
		}{{tab, v, tab.DisplayTitle()}, {&peerTab, pair.right, pair.title}} {
			ui.Key(c, side.doc.ID, func() {
				ui.Column(c, func() {
					label(c, fitLabel(c, side.title, width-16, 12), 12, p.Ink2).Layout(layout.Pad(8), layout.H(titleHeight))
					s.drawWordPages(c, side.doc, side.view, width, max(1, height-titleHeight))
				}, layout.W(width), layout.MinH(0)).Bg(p.Desk).Clip()
			})
			if side.doc == tab {
				ui.Div(c, layout.W(gap), layout.Shrink(0)).Bg(p.Line)
			}
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
}
