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

// An identity kept without a name or an email is none, and is not read:
// the app kept such a one up to 0.1.0-beta.10.
func TestAnIdentityWithoutANameIsNotRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"identities": [{"name": "Ada", "email": "ada@example.com"}, {"name": "", "email": ""}]}`), 0o644)
	if s := Load(file); len(s.Identities) != 1 || s.Identities[0].Name != "Ada" {
		t.Errorf("read %+v", s.Identities)
	}
}
