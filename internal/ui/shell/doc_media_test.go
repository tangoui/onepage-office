package shell

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordMediaRibbon(t *testing.T) {
	for _, media := range []struct {
		ext, key string
		video    bool
	}{
		{".wav", "ribbon.toolbar.audio", false},
		{".mp4", "ribbon.toolbar.video", true},
	} {
		t.Run(media.ext, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, "sample"+media.ext)
			want := []byte("embedded media bytes")
			if err := os.WriteFile(input, want, 0600); err != nil {
				t.Fatal(err)
			}
			s := newTestShell(t, kind.DOC)
			t.Cleanup(s.cleanWordMedia)
			s.docSave.mediaPick = func(video bool) (string, error) {
				if video != media.video {
					t.Errorf("unexpected media selector %v", video)
				}
				return input, nil
			}
			var played string
			s.docSave.mediaOpen = func(path string) error {
				played = path
				return nil
			}
			d := driverFor(s)
			click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
			click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
			click(t, d, a11y.RoleButton, i18n.T(media.key))
			name := filepath.Join(root, "media.docx")
			if err := s.activeDocument().editor.Document.Save(t.Context(), name); err != nil {
				t.Fatal(err)
			}
			reopened, err := docx.Open(t.Context(), name)
			if err != nil {
				t.Fatal(err)
			}
			s.ws.Active().Payload = newWordDocumentFor(reopened)
			s.changed()
			d.Settle()
			click(t, d, a11y.RoleButton, i18n.T("doc.parity.attachment"))
			click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.addAttachment"))
			click(t, d, a11y.RoleButton, i18n.T("doc.parity.playMedia"))
			got, err := os.ReadFile(played)
			if err != nil || filepath.Ext(played) != media.ext || !bytes.Equal(got, want) {
				t.Fatalf("player received invalid file %q: %v", played, err)
			}
		})
	}
}
