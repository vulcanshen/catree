package app

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

func TestGraphSettings(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	if a.Settings.DotNodes() || a.Settings.PlainLines() {
		t.Fatal("the graph is not of paw prints by default")
	}
	// Each of the four looks draws the window another way.
	seen := map[string]string{}
	look := func(name string) {
		t.Helper()
		tt.Frame()
		pix := string(tt.Image().Pix)
		if other, ok := seen[pix]; ok {
			t.Errorf("%s looks the same as %s", name, other)
		}
		seen[pix] = name
	}
	look("paws and trails")

	click(t, tt, locales.SettingsButton())
	// The page of how things look stays the one shown.
	wantTexts(t, tt, locales.SettingsGeneral(), locales.SettingsAppearance(), locales.SettingsLanguage())
	click(t, tt, locales.SettingsAppearance())
	wantTexts(t, tt, locales.SettingsNodes(), locales.SettingsLines())
	// Paw prints with lines between them.
	click(t, tt, locales.SettingsLinesLines())
	if a.Settings.DotNodes() || !a.Settings.PlainLines() || len(saved) != 1 || saved[0].GraphLine != settings.LineLine {
		t.Fatalf("settings %+v, saved %+v", a.Settings, saved)
	}
	click(t, tt, locales.SettingsDone())
	if a.settingsUI {
		t.Error("the dialog is still open")
	}
	look("paws and lines")

	// Cmd+, opens the dialog too.
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	click(t, tt, locales.SettingsNodesDots())
	click(t, tt, locales.SettingsDone())
	look("dots and lines")

	click(t, tt, locales.SettingsButton())
	click(t, tt, locales.SettingsLinesTrail())
	click(t, tt, locales.SettingsDone())
	look("dots and trails")
	if !a.Settings.DotNodes() || a.Settings.PlainLines() || len(saved) != 3 {
		t.Errorf("settings %+v, saved %d times", a.Settings, len(saved))
	}
}

func TestSettingsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "catree", "settings.json")
	if s := settings.Load(file); !reflect.DeepEqual(s, settings.Settings{}) {
		t.Errorf("without a file: %+v", s)
	}
	want := settings.Settings{GraphNode: settings.NodeDot, GraphLine: settings.LineLine, Recent: []string{"/a", "/b"}}
	if err := settings.Save(file, want); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load(file); !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v", got)
	}
}

func TestThemeFollowsTheSystemOrTheSetting(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	if a.look.name != "Latte" {
		t.Fatalf("in a light desktop the theme is %q", a.look.name)
	}
	light := a.look.ui.Background
	tt.SetDark(true)
	tt.Frame()
	if a.look.name != "Mocha" || a.look.ui.Background == light || !a.look.ui.Dark {
		t.Fatalf("in a dark desktop the theme is %q", a.look.name)
	}

	// Chosen in the settings, it stays whatever the desktop is, and is kept.
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	click(t, tt, locales.SettingsButton())
	click(t, tt, locales.SettingsAppearance())
	wantTexts(t, tt, locales.SettingsTheme(), locales.SettingsThemeSystem())
	click(t, tt, locales.SettingsThemeSystem()) // opens the choices
	click(t, tt, "Frappé")
	if a.Settings.Theme != "Frappé" || a.look.name != "Frappé" || len(saved) != 1 {
		t.Fatalf("setting %q, theme %q, saved %d times", a.Settings.Theme, a.look.name, len(saved))
	}
	click(t, tt, locales.SettingsDone())
	tt.SetDark(false)
	tt.Frame()
	if a.look.name != "Frappé" {
		t.Errorf("the theme followed the desktop to %q", a.look.name)
	}

	// Back to following it.
	click(t, tt, locales.SettingsButton())
	click(t, tt, "Frappé")
	click(t, tt, locales.SettingsThemeSystem())
	if a.Settings.Theme != "" || a.look.name != "Latte" {
		t.Errorf("setting %q, theme %q", a.Settings.Theme, a.look.name)
	}
}

func TestADiffTakesTheTheme(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	click(t, tt, "Describe the project")
	click(t, tt, "notes.txt")
	if a.diff == nil || a.diff.Theme != a.look.editor {
		t.Fatal("the diff has not the theme")
	}
	a.Settings.Theme = "Macchiato"
	tt.Frame()
	if a.diff.Theme != a.look.editor || a.look.name != "Macchiato" {
		t.Error("the diff kept the theme it opened with")
	}
}

func TestLanguageAndText(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	var saved settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = s }
	click(t, tt, locales.SettingsButton())
	// The languages go by their own names, whatever the app shows.
	wantTexts(t, tt, locales.SettingsLanguage(), locales.SettingsLanguageSystem())
	click(t, tt, locales.SettingsAppearance())
	wantTexts(t, tt, locales.SettingsFont(), locales.SettingsCodeFont(), locales.SettingsFontSize())

	// A larger text is larger everywhere: in the widgets, and in what the
	// app sizes itself.
	a.Settings.FontSize = 18
	a.changed()
	tt.Frame()
	if saved.FontSize != 18 || a.look.ui.FontSize != 18 || textScale <= 1 {
		t.Errorf("saved %+v, theme %v, scale %v", saved, a.look.ui.FontSize, textScale)
	}
	a.Settings.FontSize, a.Settings.CodeFont = 0, "Menlo"
	a.changed()
	tt.Frame()
	if textScale != 1 || mono() != "Menlo" {
		t.Errorf("scale %v, code font %q", textScale, mono())
	}
	a.Settings.CodeFont = ""
	tt.Frame()
	if mono() != "monospace" {
		t.Errorf("code font %q", mono())
	}
}
