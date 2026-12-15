package shell

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

const (
	ribbonAuditDocument = "OK-改文档"
	ribbonAuditUI       = "OK-界面"
	ribbonAuditDisabled = "禁用"
	ribbonAuditStage    = "占位"
	ribbonAuditNoEffect = "无反应"
	ribbonAuditError    = "报错/错误结果"
)

type ribbonAuditResult struct {
	Tab, Control, Action, Outcome, Evidence string
	Path                                    []string
	Occurrence                              int
	FirstOpenNS                             time.Duration `json:",omitempty"`
	Surface                                 string        `json:",omitempty"`
}

type ribbonAuditControl struct {
	label, action string
	dropdown      bool
	occurrence    int
}

type ribbonAuditStep struct {
	label string
	index int
}

type ribbonAudit struct {
	t       *testing.T
	kind    kind.Kind
	dir     string
	picture string
	results []ribbonAuditResult
	timing  bool
}

func TestRibbonFunctionalAudit_DOC(t *testing.T) { runRibbonFunctionalAudit(t, kind.DOC) }
func TestRibbonFunctionalAudit_XLS(t *testing.T) { runRibbonFunctionalAudit(t, kind.XLS) }
func TestRibbonFunctionalAudit_PPT(t *testing.T) { runRibbonFunctionalAudit(t, kind.PPT) }

func runRibbonFunctionalAudit(t *testing.T, k kind.Kind) {
	locale := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(locale) })
	a := &ribbonAudit{t: t, kind: k, dir: t.TempDir(), timing: os.Getenv("ONEPAGE_RIBBON_AUDIT") != ""}
	a.preparePicture()
	s := a.fixture("")
	defer s.closeRibbonAuditFixture()
	tabs := s.wordTabs(s.ws.Active())
	if k == kind.PPT {
		for _, key := range []string{"pictureTools", "tableTools"} {
			context := a.fixture("ribbon.tab." + key)
			for _, tab := range context.wordTabs(context.ws.Active()) {
				if tab.Name == "ribbon.tab."+key {
					tabs = append(tabs, tab)
				}
			}
		}
	}
	for _, tab := range tabs {
		for _, control := range ribbonAuditControls(k, tab.Items) {
			a.exercise(tab, control, nil)
		}
	}
	if len(a.results) == 0 {
		t.Fatal("no ribbon controls audited")
	}
	if dir := os.Getenv("ONEPAGE_RIBBON_AUDIT"); dir != "" {
		data, err := json.MarshalIndent(a.results, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, t.Name()+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	counts := make(map[string]int)
	for _, row := range a.results {
		counts[row.Outcome]++
	}
	t.Logf("%d controls and options: %v", len(a.results), counts)
	if os.Getenv("ONEPAGE_RIBBON_AUDIT_BASELINE") == "" {
		if counts[ribbonAuditError]+counts[ribbonAuditNoEffect] != 0 {
			t.Errorf("detected %d wrong results and %d unresponsive controls", counts[ribbonAuditError], counts[ribbonAuditNoEffect])
		}
		minimum := map[kind.Kind]int{kind.DOC: 590, kind.XLS: 675, kind.PPT: 740}[k]
		if len(a.results) < minimum {
			t.Errorf("only %d controls or options exposed, want at least %d", len(a.results), minimum)
		}
	}
}

func ribbonAuditControls(k kind.Kind, items []ribbon.Item) []ribbonAuditControl {
	var controls []ribbonAuditControl
	occurrences := make(map[string]int)
	add := func(name, action string, dropdown bool) {
		controls = append(controls, ribbonAuditControl{name, action, dropdown, occurrences[name]})
		occurrences[name]++
	}
	var visit func([]ribbon.Item)
	visit = func(items []ribbon.Item) {
		for _, it := range items {
			switch it.Kind {
			case ribbon.Separator:
			case ribbon.Row, ribbon.Stack:
				visit(it.Children)
			case ribbon.Gallery:
				for _, item := range it.Gallery {
					add(item.Label, it.Action+":"+item.Value, false)
				}
				key := "word.commands.moreStyles"
				if k == kind.PPT {
					key = map[string]string{"p:theme": "slides.parity.themeGallery", "p:trans": "slides.parity.transitionGallery", "p:anim": "slides.parity.effectGallery"}[it.Action]
				}
				add(i18n.T(key), it.Action, true)
			case ribbon.Tiny:
				add(it.Label, it.Action, false)
				if it.Dropdown || k == kind.DOC && it.Action == "exec:underline" {
					add(i18n.T("ribbon.label.options", "label", it.Label), it.Action, true)
				}
			default:
				add(it.Label, it.Action, it.Dropdown || it.Kind == ribbon.Select)
			}
		}
	}
	visit(items)
	return controls
}

func (a *ribbonAudit) exercise(tab ribbon.Tab, control ribbonAuditControl, path []ribbonAuditStep) {
	result := ribbonAuditResult{Tab: i18n.T(tab.Name), Control: control.label, Action: control.action, Occurrence: control.occurrence}
	for _, step := range path {
		result.Path = append(result.Path, step.label)
	}
	var options []ribbonAuditStep
	func() {
		defer func() {
			if cause := recover(); cause != nil {
				result.Outcome, result.Evidence = ribbonAuditError, fmt.Sprintf("panic: %v", cause)
			}
		}()
		s := a.fixture(tab.Name)
		a.prepareContext(s, tab.Name, control, path)
		defer s.closeRibbonAuditFixture()
		widget.Toast("")
		d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 1100, Scale: 0.5, Accessibility: true})
		defer d.Runner().Close()
		d.SetClipboard("Audit clipboard")
		d.Settle()
		n, found := d.A11yFind(a11y.RoleTab, result.Tab)
		if !found {
			result.Outcome, result.Evidence = ribbonAuditError, "选项卡未暴露"
			return
		}
		d.Click(center(n.Bounds))
		trigger := ribbonAuditButton(d, control, n.Bounds.Y+n.Bounds.H)
		if trigger == nil {
			result.Outcome, result.Evidence = ribbonAuditError, "功能区按钮未暴露"
			return
		}
		target := trigger
		if len(path) > 0 {
			before := ribbonAuditNodes(d)
			d.Click(center(trigger.Bounds))
			current := ribbonAuditOptions(d, before, 0)
			for depth, step := range path {
				if step.index >= len(current) || current[step.index].Name != step.label {
					result.Outcome, result.Evidence = ribbonAuditError, "重新打开时找不到菜单项"
					return
				}
				target = current[step.index]
				if depth < len(path)-1 {
					if target.States.Has(a11y.HasPopup) {
						d.Move(center(target.Bounds))
						d.Settle()
						opened := d.AccessibilityTree().Node(target.ID)
						if opened == nil || opened.Controls == 0 {
							result.Outcome, result.Evidence = ribbonAuditError, "子菜单未展开"
							return
						}
						current = ribbonAuditOptions(d, nil, opened.Controls)
					} else {
						previous := ribbonAuditNodes(d)
						d.Click(center(target.Bounds))
						current = ribbonAuditMenuOptions(d, previous, 0)
					}
				}
			}
		}
		beforeNodes := ribbonAuditNodes(d)
		beforeView := ribbonAuditView(s, d)
		beforeFile, err := a.snapshot(s)
		if err != nil {
			result.Outcome, result.Evidence = ribbonAuditError, err.Error()
			return
		}
		if target.States.Has(a11y.Disabled) {
			if len(path) == 0 {
				d.Move(center(target.Bounds))
				d.Advance(time.Second)
				d.Settle()
			}
			d.Click(center(target.Bounds))
			if stage := ribbonAuditStageHint(d, target.Description); stage != "" {
				result.Outcome, result.Evidence = ribbonAuditStage, stage
			} else {
				result.Outcome, result.Evidence = ribbonAuditDisabled, ribbonAuditDisabledReason(s, control, path)
			}
			return
		}
		started := time.Now()
		d.Click(center(target.Bounds))
		elapsed := time.Since(started)
		if a.timing {
			for _, n := range d.AccessibilityTree().Nodes() {
				if old, exists := beforeNodes[n.ID]; exists && old.Name == n.Name {
					continue
				}
				if n.Role == a11y.RoleDialog {
					result.FirstOpenNS, result.Surface = elapsed, "dialog"
					break
				}
				if n.Role == a11y.RoleMenu {
					result.FirstOpenNS, result.Surface = elapsed, "menu"
				}
			}
			if result.Surface == "" && control.dropdown && len(path) == 0 {
				result.FirstOpenNS, result.Surface = elapsed, "dropdown"
			}
		}
		d.Frame()
		afterFile, err := a.snapshot(s)
		if err != nil {
			result.Outcome, result.Evidence = ribbonAuditError, err.Error()
			return
		}
		menu := d.AccessibilityTree().Node(target.ID)
		if len(path) > 0 && target.States.Has(a11y.HasPopup) {
			if menu == nil || menu.Controls == 0 {
				d.Move(center(target.Bounds))
				d.Settle()
				menu = d.AccessibilityTree().Node(target.ID)
			}
			if menu != nil && menu.Controls != 0 {
				options = ribbonAuditSteps(ribbonAuditOptions(d, beforeNodes, menu.Controls))
			}
		} else if control.dropdown && len(path) == 0 {
			options = ribbonAuditSteps(ribbonAuditOptions(d, beforeNodes, 0))
		} else {
			options = ribbonAuditSteps(ribbonAuditMenuOptions(d, beforeNodes, 0))
		}
		result.Outcome, result.Evidence = ribbonAuditOutcome(s, d, beforeFile, afterFile, beforeView, beforeNodes, options, target)
		switch {
		case a.kind == kind.DOC && control.label == i18n.T("ribbon.toolbar.onePage") && len(path) == 0:
			if v := s.activeDocument(); v.wordViewFlags.twoPages || v.mode != wordPage {
				result.Outcome, result.Evidence = ribbonAuditError, "单页按钮未退出双页模式"
			}
		case a.kind == kind.DOC && result.Tab == i18n.T("ribbon.tab.view") && control.label == i18n.T("ribbon.toolbar.zoom") && len(path) == 0:
			if len(options) == 0 {
				result.Outcome, result.Evidence = ribbonAuditError, "显示比例未提供可选比例"
			}
		case a.kind == kind.PPT && control.label == i18n.T("ribbon.toolbar.zoom") && len(path) == 1 && path[0].label == "25%":
			if actual := s.ws.Active().Zoom; actual != 25 {
				result.Outcome, result.Evidence = ribbonAuditError, fmt.Sprintf("选择 25%% 后实际为 %d%%", actual)
			}
		}
		if control.dropdown && len(path) == 0 && len(options) == 1 {
			for _, n := range ribbonAuditOptions(d, beforeNodes, 0) {
				if stage := ribbonAuditStageHint(nil, n.Description); stage != "" && n.Name == control.label {
					result.Outcome, result.Evidence = ribbonAuditStage, stage
				}
			}
		}
	}()
	a.results = append(a.results, result)
	if result.Outcome == ribbonAuditError || result.Outcome == ribbonAuditNoEffect {
		a.t.Logf("%s / %s / %s: %s (%s)", result.Tab, result.Control, strings.Join(result.Path, " / "), result.Outcome, result.Evidence)
	}
	for _, step := range options {
		if len(path) >= 8 {
			a.t.Errorf("%s / %s: menu nesting exceeded eight levels", result.Tab, result.Control)
			break
		}
		a.exercise(tab, control, append(slices.Clone(path), step))
	}
}

func ribbonAuditButton(d *ui.Driver, control ribbonAuditControl, ribbonTop float32) *a11y.Node {
	more := i18n.T("ribbonview.moreCommands")
	find := func(overflow bool) *a11y.Node {
		left := control.occurrence
		for _, n := range d.A11yFindAll(a11y.RoleButton, control.label) {
			if !overflow && (n.Bounds.Y < ribbonTop-1 || n.Bounds.Y >= ribbonTop+84) {
				continue
			}
			if left == 0 {
				return n
			}
			left--
		}
		return nil
	}
	if n := find(false); n != nil {
		return n
	}
	if n, ok := d.A11yFind(a11y.RoleButton, more); ok {
		d.Click(center(n.Bounds))
		return find(true)
	}
	return nil
}

func ribbonAuditNodes(d *ui.Driver) map[a11y.NodeID]a11y.Node {
	nodes := make(map[a11y.NodeID]a11y.Node)
	for _, node := range d.AccessibilityTree().Nodes() {
		nodes[node.ID] = *node
	}
	return nodes
}

func ribbonAuditOptions(d *ui.Driver, previous map[a11y.NodeID]a11y.Node, menu a11y.NodeID) []*a11y.Node {
	result := ribbonAuditMenuOptions(d, previous, menu)
	if len(result) > 0 || menu != 0 {
		return result
	}
	// Table and shape pickers use buttons instead of native menu item roles.
	for _, n := range d.A11yFindAll(a11y.RoleButton, "") {
		if _, existed := previous[n.ID]; !existed && n.Name != "" && n.Name != i18n.T("shell.commands.close") {
			result = append(result, n)
		}
	}
	return result
}

func ribbonAuditMenuOptions(d *ui.Driver, previous map[a11y.NodeID]a11y.Node, menu a11y.NodeID) []*a11y.Node {
	tree := d.AccessibilityTree()
	if menu == 0 {
		for _, n := range d.A11yFindAll(a11y.RoleMenu, "") {
			if old, existed := previous[n.ID]; !existed || old.Name != n.Name || !slices.Equal(old.Children, n.Children) {
				menu = n.ID
				break
			}
		}
	}
	var result []*a11y.Node
	if menu != 0 {
		var visit func(a11y.NodeID)
		visit = func(id a11y.NodeID) {
			n := tree.Node(id)
			if n == nil {
				return
			}
			for _, id := range n.Children {
				child := tree.Node(id)
				if child == nil {
					continue
				}
				switch child.Role {
				case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
					result = append(result, child)
				case a11y.RoleMenu, a11y.RoleSeparator:
				default:
					visit(id)
				}
			}
		}
		visit(menu)
		return result
	}
	return result
}

func ribbonAuditSteps(nodes []*a11y.Node) []ribbonAuditStep {
	steps := make([]ribbonAuditStep, 0, len(nodes))
	for i, node := range nodes {
		steps = append(steps, ribbonAuditStep{node.Name, i})
	}
	return steps
}

func ribbonAuditStageHint(d *ui.Driver, description string) string {
	for _, code := range []string{"M1", "M2", "M3", "M4", "M5", "M6"} {
		hint := widget.StageHint(code)
		if strings.Contains(description, hint) {
			return hint
		}
		if d != nil {
			if _, found := d.FindText(hint); found {
				return hint
			}
		}
	}
	return ""
}

func ribbonAuditOutcome(s *Shell, d *ui.Driver, before, after map[string]uint32, view string, nodes map[a11y.NodeID]a11y.Node, options []ribbonAuditStep, target *a11y.Node) (string, string) {
	for _, n := range d.A11yFindAll(a11y.RoleStatus, "") {
		msg := n.Name
		if old, ok := nodes[n.ID]; ok && old.Name == msg {
			continue
		}
		if stage := ribbonAuditStageHint(nil, msg); stage != "" {
			return ribbonAuditStage, msg
		}
		if strings.Contains(msg, "失败") || strings.Contains(msg, "无法") || strings.Contains(msg, "不支持") || strings.Contains(msg, "错误") {
			return ribbonAuditError, msg
		}
	}
	if !maps.Equal(before, after) {
		var changes []string
		for name := range after {
			if before[name] != after[name] {
				changes = append(changes, name)
			}
		}
		for name := range before {
			if _, exists := after[name]; !exists {
				changes = append(changes, name)
			}
		}
		slices.Sort(changes)
		return ribbonAuditDocument, strings.Join(changes, "、")
	}
	if len(options) > 0 {
		return ribbonAuditUI, fmt.Sprintf("展开 %d 项", len(options))
	}
	if current := ribbonAuditView(s, d); current != view {
		return ribbonAuditUI, "选区、视图、剪贴板或系统请求状态变化"
	}
	for _, n := range d.AccessibilityTree().Nodes() {
		if _, exists := nodes[n.ID]; exists || n.Name == "" {
			continue
		}
		switch n.Role {
		case a11y.RoleDialog, a11y.RoleMenu, a11y.RoleButton, a11y.RoleCheckbox, a11y.RoleTextbox, a11y.RoleCombobox:
			return ribbonAuditUI, n.Name
		}
	}
	if target.States.Has(a11y.Checked) {
		return ribbonAuditUI, "该选项已选中，重复应用"
	}
	return ribbonAuditNoEffect, "点击后未观察到命令效果"
}
