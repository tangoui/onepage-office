package shell

import (
	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) wordThemeMenu(c *ui.Context) []widget.MenuItem {
	presets := []struct {
		key    string
		preset docx.ThemePreset
	}{
		{"doc.parity.themeModern", docx.ThemePreset{Name: "Modern", Major: "Arial", Minor: "Arial", Accents: [6]string{"2563EB", "0891B2", "0D9488", "F97316", "9333EA", "65A30D"}}},
		{"doc.parity.themeClassic", docx.ThemePreset{Name: "Classic", Major: "Georgia", Minor: "Times New Roman", Accents: [6]string{"9A3412", "1E3A8A", "166534", "7E22CE", "B45309", "57534E"}}},
		{"doc.parity.themeForest", docx.ThemePreset{Name: "Forest", Major: "Georgia", Minor: "Georgia", Accents: [6]string{"166534", "0F766E", "4D7C0F", "B45309", "854D0E", "475569"}}},
	}
	v := s.activeDocument()
	var active string
	if theme := v.editor.Document.SmartArtTheme(); theme != nil {
		active = theme.Name
	}
	items := make([]widget.MenuItem, 0, len(presets)+3)
	for _, entry := range presets {
		swatch := wordColor(entry.preset.Accents[0], s.accent())
		items = append(items, widget.MenuItem{Label: i18n.T(entry.key), Checked: active == entry.preset.Name, Swatch: &swatch, Run: func() {
			v.editor.ApplyTheme(entry.preset)
			s.wordChanged(v)
			widget.Changed(c)
		}})
	}
	schemes := func(fonts bool) []widget.MenuItem {
		result := make([]widget.MenuItem, 0, len(presets))
		for _, entry := range presets {
			item := widget.MenuItem{Label: i18n.T(entry.key), Run: func() {
				if err := v.editor.ApplyThemeScheme(entry.preset, fonts); err != nil {
					s.pdfDialogError(err)
					return
				}
				s.wordChanged(v)
				widget.Changed(c)
			}}
			if fonts {
				item.Label = entry.preset.Major
				if entry.preset.Minor != entry.preset.Major {
					item.Label += " / " + entry.preset.Minor
				}
			} else {
				swatch := wordColor(entry.preset.Accents[0], s.accent())
				item.Swatch = &swatch
			}
			result = append(result, item)
		}
		return result
	}
	return append(items, widget.MenuItem{Separator: true},
		widget.MenuItem{Label: i18n.T("doc.dropdown.themeColors"), Sub: func() []widget.MenuItem { return schemes(false) }},
		widget.MenuItem{Label: i18n.T("doc.dropdown.themeFonts"), Sub: func() []widget.MenuItem { return schemes(true) }})
}
