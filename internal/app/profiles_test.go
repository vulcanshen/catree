package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A theme is the user's to make: one that comes with the app is copied,
// the copy is the one in use, and its colors and its name are changed and
// kept in its file. It is written where the user says and read from
// there, and taken away with its file.
func TestAThemeOfOnesOwn(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	dir := t.TempDir()
	out := filepath.Join(t.TempDir(), "given.json")
	offered := ""
	a.ThemesDir = dir
	a.SaveFile = func(name string) string { offered = name; return out }
	a.PickFile = func() string { return out }
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAppearance())

	// Those of the app are not changed.
	wantTexts(t, tt, locales.ThemeBuiltinHint(), locales.ThemeDuplicate())
	if tt.HasText(locales.ThemeDelete()) || tt.HasText(locales.ThemeColors()) {
		t.Fatal("a theme of the app is to delete or to change")
	}

	click(t, tt, locales.ThemeDuplicate())
	tt.Frame()
	name := locales.ThemeCopyName("Catppuccin Latte")
	th := theme.Named(a.Themes, name)
	if th == nil || th.File == "" || a.Settings.Theme != name || a.look.name != name {
		t.Fatalf("the copy %+v, setting %q, in use %q", th, a.Settings.Theme, a.look.name)
	}
	wantTexts(t, tt, locales.ThemeName(), locales.ThemeColors(), locales.ThemeDelete(), "red", "surface0")
	if tt.HasText(locales.ThemeBuiltinHint()) {
		t.Error("the copy is told as one of the app")
	}

	// A color changed is drawn with at once, and kept.
	a.setThemeColor(th, "red", "#112233")
	tt.Frame()
	if a.look.ui.Danger != ui.Hex("#112233") {
		t.Errorf("drawn with %v", a.look.ui.Danger)
	}
	if kept, problems := theme.Load(dir); len(problems) != 0 || len(kept) != 1 || kept[0].Colors["red"] != "#112233" {
		t.Fatalf("kept %+v, problems %v", kept, problems)
	}
	if latte := theme.Named(a.Themes, "Catppuccin Latte"); latte.Colors["red"] == "#112233" {
		t.Error("the theme copied changed too")
	}

	// Its name is one no other has, and the setting follows it.
	a.renameTheme(th, "Catppuccin Latte")
	if th.Name != name || a.profiles.problem != locales.ThemeNameTaken() {
		t.Errorf("named %q, problem %q", th.Name, a.profiles.problem)
	}
	a.renameTheme(th, "Mine")
	tt.Frame()
	if th.Name != "Mine" || a.Settings.Theme != "Mine" || a.look.name != "Mine" || a.profiles.problem != "" {
		t.Fatalf("named %q, setting %q, in use %q, problem %q", th.Name, a.Settings.Theme, a.look.name, a.profiles.problem)
	}

	// Written where the user says, and read from there under a name of
	// its own, as the one in use: what is taken shows.
	click(t, tt, locales.ThemeExport())
	tt.Frame()
	if given, err := theme.Read(out); err != nil || offered != "mine.json" || given.Name != "Mine" || given.Colors["red"] != "#112233" {
		t.Fatalf("offered %q, written %+v, %v", offered, given, err)
	}
	click(t, tt, locales.ThemeImport())
	tt.Frame()
	if theme.Named(a.Themes, "Mine 2") == nil || a.Settings.Theme != "Mine 2" || a.look.name != "Mine 2" {
		t.Fatalf("setting %q, in use %q", a.Settings.Theme, a.look.name)
	}
	// What is no theme is told, and added nowhere.
	os.WriteFile(out, []byte(`{"name": "Half"}`), 0o644)
	click(t, tt, locales.ThemeImport())
	tt.Frame()
	if len(a.Themes) != len(theme.Builtin())+2 || a.profiles.problem == "" {
		t.Errorf("%d themes, problem %q", len(a.Themes), a.profiles.problem)
	}

	// Taken away, its file is too; the one in use gone, the app's is again.
	click(t, tt, locales.ThemeDelete())
	tt.Frame()
	if !a.profiles.asking {
		t.Fatal("deleting was not asked")
	}
	wantTexts(t, tt, locales.ThemeDeleteAsk("Mine 2"))
	a.profiles.asking = false
	a.deleteTheme("Mine 2")
	tt.Frame()
	if a.Settings.Theme != "" || a.look.name != "Catppuccin Latte" {
		t.Errorf("the one in use deleted: setting %q, in use %q", a.Settings.Theme, a.look.name)
	}
	a.deleteTheme("Mine")
	a.deleteTheme("Catppuccin Latte") // not the user's
	tt.Frame()
	if kept, _ := theme.Load(dir); len(kept) != 0 || len(a.Themes) != len(theme.Builtin()) || a.Settings.Theme != "" || a.look.name != "Catppuccin Latte" {
		t.Errorf("kept %d, %d themes, setting %q, in use %q", len(kept), len(a.Themes), a.Settings.Theme, a.look.name)
	}
}
