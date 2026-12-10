package shell

import (
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/icons"
	"onepage-office/internal/ui/ribbon"
)

func TestWordRibbonIcons(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driverFor(s)
	tabs := s.wordTabs(s.ws.Active())
	for _, name := range []string{"ribbon.tab.pictureTools", "ribbon.tab.tableTools"} {
		tabs = append(tabs, ribbon.Tab{Name: name, Items: ribbon.Contextual(kind.DOC, name)})
	}
	for _, tab := range tabs {
		t.Run(tab.Name, func(t *testing.T) {
			seen := make(map[string]string)
			var check func([]ribbon.Item)
			check = func(items []ribbon.Item) {
				for _, item := range items {
					if item.Icon != "" {
						if !icons.Has(item.Icon) {
							t.Errorf("%q uses unregistered icon %q", item.Label, item.Icon)
						}
						if previous, found := seen[item.Icon]; found {
							t.Errorf("%q and %q share icon %q", previous, item.Label, item.Icon)
						}
						seen[item.Icon] = item.Label
					}
					check(item.Children)
				}
			}
			check(tab.Items)
		})
	}
}
