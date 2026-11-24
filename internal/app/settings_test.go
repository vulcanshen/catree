package app

import (
	"path/filepath"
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
	wantTexts(t, tt, locales.SettingsTitle(), locales.SettingsNodes(), locales.SettingsLines())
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
	if s := settings.Load(file); s != (settings.Settings{}) {
		t.Errorf("without a file: %+v", s)
	}
	want := settings.Settings{GraphNode: settings.NodeDot, GraphLine: settings.LineLine}
	if err := settings.Save(file, want); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load(file); got != want {
		t.Errorf("read back %+v", got)
	}
}
