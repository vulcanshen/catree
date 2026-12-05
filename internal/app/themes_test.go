package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// Every theme that comes with the app can be chosen, and is the one
// shown once it is.
func TestEveryThemeThatComesWithTheAppShows(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	for _, th := range theme.Builtin() {
		a.Settings.Theme = th.Name
		tt.Frame()
		if a.look.name != th.Name || a.look.ui.Dark != th.Dark || a.look.ui.Background != th.Color("base") {
			t.Errorf("%s is chosen: %s shows, dark %v", th.Name, a.look.name, a.look.ui.Dark)
		}
	}
}

// Pictures of each theme, for the eye: written where CATREE_SHOTS names
// a directory, with changes to commit and a diff showing.
func TestShotsThemes(t *testing.T) {
	dir := os.Getenv("CATREE_SHOTS")
	if dir == "" {
		t.Skip("CATREE_SHOTS names no directory")
	}
	a, tt := open(t, dirty(t))
	tt.Frame()
	click(t, tt, locales.WipTitle())
	tt.Frame()
	for _, th := range theme.Builtin() {
		a.Settings.Theme = th.Name
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "theme-"+strings.ReplaceAll(strings.ToLower(th.Name), " ", "-")+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	// Where one is chosen, with all of them to choose among.
	a.Settings.Theme = ""
	a.OpenSettings()
	a.settingsTab = settingsAppearance
	tt.Frame()
	click(t, tt, locales.SettingsThemeSystem())
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "themes-choosing.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}
