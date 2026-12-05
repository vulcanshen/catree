package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// Settings kept while Catppuccin's themes were the only ones name them
// without it: they are read as the themes are named now.
func TestThemesNamedAsBeforeAreReadAsNamedNow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"theme": "Mocha", "themeLight": "Latte", "themeDark": "Frappé"}`), 0o644)
	s := Load(file)
	if s.Theme != "Catppuccin Mocha" || s.ThemeLight != "Catppuccin Latte" || s.ThemeDark != "Catppuccin Frappé" {
		t.Errorf("read %q, %q, %q", s.Theme, s.ThemeLight, s.ThemeDark)
	}
	os.WriteFile(file, []byte(`{"theme": "Nord", "themeDark": "Mine"}`), 0o644)
	if s := Load(file); s.Theme != "Nord" || s.ThemeLight != "" || s.ThemeDark != "Mine" {
		t.Errorf("read %q, %q, %q", s.Theme, s.ThemeLight, s.ThemeDark)
	}
}
