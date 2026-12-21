package shell

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/ai"
	"onepage-office/internal/core/convert/markdown"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/policy"
	"onepage-office/internal/core/store"
)

func wordAIDriver(t *testing.T, disabled bool) (*ui.Driver, *Shell) {
	t.Helper()
	s := newTestShell(t, kind.DOC)
	if disabled {
		s.st, _ = store.OpenWithPolicy(s.st.DataDir(), policy.Rules{DisableAI: true})
	}
	// Driver's Runner.Post executes inline. Drain worker callbacks on the
	// driver thread before building the frame, as the native host does.
	posted := make(chan func(), 32)
	d := ui.NewDriver(func(c *ui.Context) {
		for {
			select {
			case fn := <-posted:
				fn()
			default:
				s.Draw(c)
				return
			}
		}
	}, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	s.BindRunner(d.Runner())
	s.pdf.post = func(fn func()) {
		posted <- fn
		s.changed()
	}
	d.Settle()
	view := s.activeDocument()
	view.editor.Type("The source text.", time.Time{})
	view.editor.SelectAll()
	t.Cleanup(func() { s.closeAIConversation(s.ws.Active()) })
	d.Settle()
	return d, s
}

func TestAISidebarSetup(t *testing.T) {
	d, s := wordAIDriver(t, false)
	if err := s.reg.Run("ai:polish"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	saveAISidebarShot(t, d, "docx-ai-setup.png")
	waitAISidebarText(t, d, i18n.T("ai.setupGuide"))
	aiClick(t, d, "ai.openSettings")
	if !s.settingsOpen || s.settingsTab != aiSettingsTab {
		t.Fatal("setup did not open the AI settings tab")
	}
}

func TestAISidebarConsentStopRetry(t *testing.T) {
	requests := make(chan string, 4)
	canceled := make(chan struct{}, 1)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(r.Body)
		requests <- string(payload)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Revised text.\"}}]}\n\n")
		w.(http.Flusher).Flush()
		if count.Add(1) == 1 {
			<-r.Context().Done()
			canceled <- struct{}{}
			return
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	d, s := wordAIDriver(t, false)
	defer func() {
		if chat := s.aiChats[s.ws.Active()]; chat != nil {
			chat.stop()
		}
	}()
	endpoint := "http://configured.example/v1"
	s.aiHTTP = server.Client()
	s.aiHTTP.Transport = rewriteAIHost{server.URL, http.DefaultTransport}
	if err := s.st.UpdateAI(func(settings *store.AISettings) error {
		settings.Providers = []ai.Provider{{ID: "test", Endpoint: endpoint, Model: "mock"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.reg.Run("ai:polish"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	saveAISidebarShot(t, d, "docx-ai-consent.png")
	waitAISidebarText(t, d, i18n.T("ai.firstSend", "host", "configured.example"))
	if len(requests) != 0 {
		t.Fatal("document sent before consent")
	}
	click(t, d, a11y.RoleCheckbox, i18n.T("ai.trustService"))
	aiClick(t, d, "ai.send")
	waitAISidebarText(t, d, "Revised text.")
	waitAISidebarText(t, d, i18n.T("ai.sentTo", "host", "configured.example"))
	saveAISidebarShot(t, d, "docx-ai-stream.png")
	aiClick(t, d, "ai.stop")
	waitAISidebarText(t, d, i18n.T("ai.canceled"))
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not cancel the HTTP request")
	}
	if !slices.Equal(s.st.Settings().AI.TrustedIDs, []string{"test"}) {
		t.Fatal("the remembered service was not saved")
	}
	aiClick(t, d, "ai.retry")
	if _, visible := d.FindText(i18n.T("ai.firstSend", "host", "configured.example")); visible {
		t.Fatal("remembered service prompted again")
	}
	aiClick(t, d, "ai.send")
	chat := s.aiChats[s.ws.Active()]
	deadline := time.Now().Add(2 * time.Second)
	for chat.active != nil && time.Now().Before(deadline) {
		d.Frame()
		time.Sleep(time.Millisecond)
	}
	if len(chat.entries) != 2 || !chat.entries[1].complete || chat.entries[1].output.String() != "Revised text." {
		t.Fatal("retry did not produce a complete second result")
	}
	first, second := <-requests, <-requests
	var sent struct{ Messages []ai.Message }
	if err := json.Unmarshal([]byte(first), &sent); err != nil {
		t.Fatal(err)
	}
	if first != second || len(sent.Messages) != 2 || !strings.Contains(sent.Messages[1].Content, "<document>\nThe source text.") {
		t.Fatal("request and retry did not use the original document snapshot")
	}
	d.Frame()
	saveAISidebarShot(t, d, "docx-ai-result.png")
	view := s.activeDocument()
	choices := d.A11yFindAll(a11y.RoleButton, i18n.T("ai.replace"))
	if len(choices) < 2 || choices[len(choices)-1].States&a11y.Disabled != 0 {
		t.Fatalf("missing active Replace action: %v", choices)
	}
	d.Click(center(choices[len(choices)-1].Bounds))
	d.Settle()
	view.editor.SelectAll()
	if got := view.editor.SelectedText(); got != "Revised text." {
		t.Fatalf("writeback = %q", got)
	}
	doc := s.ws.Active()
	s.finishClose(doc)
	if _, ok := s.aiChats[doc]; ok {
		t.Fatal("document close kept the session")
	}
	bytes, err := os.ReadFile(filepath.Join(s.st.DataDir(), "settings.json"))
	if err != nil || strings.Contains(string(bytes), "The source text.") || strings.Contains(string(bytes), "Revised text.") {
		t.Fatal("settings contained conversation data or could not be read")
	}
}

type rewriteAIHost struct {
	target    string
	transport http.RoundTripper
}

func (r rewriteAIHost) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.URL.Host = strings.TrimPrefix(r.target, "http://")
	return r.transport.RoundTrip(copy)
}

func TestAISidebarPolicyAndSelectionMenu(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		t.Run(fmt.Sprint(disabled), func(t *testing.T) {
			d, s := wordAIDriver(t, disabled)
			view := s.activeDocument()
			editor, found := d.A11yFind(a11y.RoleTextbox, i18n.T("word.documentEditingArea"))
			if !found {
				t.Fatal("could not locate document editor")
			}
			d.Click(center(editor.Bounds))
			d.Key(input.KeyA, input.ModCtrl)
			view.editor.SelectAll()
			s.changed()
			d.Settle()
			_, floating := d.A11yFind(a11y.RoleButton, i18n.T("ai.selectionMenu"))
			if floating == disabled {
				t.Fatalf("floating selection menu visible = %v, focus = %v", floating, d.A11yFocused())
			}
			if floating {
				saveAISidebarShot(t, d, "docx-ai-selection.png")
				aiClick(t, d, "ai.selectionMenu")
				if _, open := d.A11yFind(a11y.RoleMenuItem, i18n.T("ai.translate")); !open {
					t.Fatalf("floating menu did not open, menu items %v", d.A11yFindAll(a11y.RoleMenuItem, ""))
				}
				d.Key(input.KeyEscape, 0)
				d.Settle()
			}
			d.RightClick(center(editor.Bounds))
			d.Settle()
			_, menu := d.A11yFind(a11y.RoleMenuItem, i18n.T("ai.tab"))
			if menu == disabled {
				t.Fatalf("AI context menu visible = %v", menu)
			}
			if disabled {
				if _, found := d.A11yFind(a11y.RoleButton, i18n.T("ai.summarize")); found {
					t.Fatal("AI ribbon visible under policy")
				}
				if err := s.reg.Run("ai:summarize"); err == nil || s.aiChats != nil {
					t.Fatal("AI command available under policy")
				}
				s.paletteQuery = "ai:"
				if len(s.paletteItems()) != 0 {
					t.Fatal("AI commands visible in the palette")
				}
				s.openAI()
				if s.ws.Active().Kind == kind.AI {
					t.Fatal("Markdown panel opened under policy")
				}
			}
		})
	}
}

func TestAIDOCXFixtureSegments(t *testing.T) {
	path := os.Getenv("ONEPAGE_AI_DOCX_FIXTURE")
	if path == "" {
		t.Skip("set ONEPAGE_AI_DOCX_FIXTURE to the 200-page performance fixture")
	}
	doc, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	parts, err := markdown.WordSections(t.Context(), doc, markdown.Options{OmitImages: true})
	if err != nil || len(parts) != 200 {
		t.Fatalf("Markdown sections = %d, err = %v", len(parts), err)
	}
	sections := make([]ai.Section, 0, len(parts))
	for _, part := range parts {
		sections = append(sections, ai.Section{Text: part})
	}
	plan, err := ai.Prepare("zh-CN", ai.Task{Operation: ai.Summarize}, sections, ai.DefaultContextTokens)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sections=%d characters=%d sends=%d", len(parts), plan.Characters(), plan.RequestCount())
	if plan.RequestCount() != 10 {
		t.Fatalf("sends = %d, want 9 summaries and one merge", plan.RequestCount())
	}
}

func saveAISidebarShot(t *testing.T, d *ui.Driver, name string) {
	t.Helper()
	if dir := os.Getenv("ONEPAGE_AI_SIDEBAR_SHOTS"); dir != "" {
		if err := d.SavePNG(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func waitAISidebarText(t *testing.T, d *ui.Driver, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		d.Frame()
		if _, found := d.FindText(want); found {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("never saw sidebar text %q", want)
}

func TestAISidebarMarkdownTab(t *testing.T) {
	d, s := wordAIDriver(t, false)
	if err := s.reg.Run("ai:assistant"); err != nil {
		t.Fatal(err)
	}
	doc := s.ws.Active()
	d.Settle()
	aiClick(t, d, "ai.markdownTab")
	waitAISidebarText(t, d, "The source text.")
	if s.ws.Active() != doc || !s.aiChats[doc].markdown || strings.TrimSpace(s.aiChats[doc].markdownView.output) != "The source text." {
		t.Fatal("Markdown tab did not convert the in-memory document in the sidebar")
	}
	saveAISidebarShot(t, d, "docx-ai-markdown.png")
	second := s.ws.New(kind.DOC)
	s.changed()
	d.Settle()
	s.activeDocument().editor.Type("Independent text.", time.Time{})
	s.openAI()
	s.changed()
	d.Settle()
	waitAISidebarText(t, d, "Independent text.")
	s.ws.Activate(doc.ID)
	s.changed()
	d.Settle()
	if s.aiChats[doc].markdownView == s.aiChats[second].markdownView ||
		strings.TrimSpace(s.aiChats[doc].markdownView.output) != "The source text." {
		t.Fatal("document reused another document's Markdown output")
	}
	aiClick(t, d, "ai.assistant")
	if s.aiChats[doc].markdown {
		t.Fatal("could not return to assistant")
	}
}
