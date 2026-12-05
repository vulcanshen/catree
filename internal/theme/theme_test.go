package theme

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBuiltin(t *testing.T) {
	themes := Builtin()
	var names []string
	for _, th := range themes {
		names = append(names, th.Name)
		if len(th.Colors) != len(Neutrals)+len(Hues) {
			t.Errorf("%s has %d colors, want %d", th.Name, len(th.Colors), len(Neutrals)+len(Hues))
		}
		u := th.UI()
		if u.Dark != th.Dark || u.Background != th.Color("base") || u.Text != th.Color("text") {
			t.Errorf("%s: the widgets' theme has dark %v, background %v", th.Name, u.Dark, u.Background)
		}
		// Catppuccin's have mauve for what is chosen; another has the
		// color its own project is known by.
		if want := th.Color(th.Accent); u.Accent != want || th.Accent == "" {
			t.Errorf("%s: accent %v, want its %q", th.Name, u.Accent, th.Accent)
		}
		for _, name := range append(append([]string{}, Neutrals...), Hues...) {
			if _, ok := th.Colors[name]; !ok {
				t.Errorf("%s has no %s", th.Name, name)
			}
		}
		// The row chosen in a list is between the background and the accent.
		if l := th.List(); l.Accent == u.Accent || l.Accent == u.Background || l.AccentText != u.Text {
			t.Errorf("%s: the lists' accent is %v", th.Name, l.Accent)
		}
		if th.Editor().Background != u.Background {
			t.Errorf("%s: the diffs have another background", th.Name)
		}
	}
	// Catppuccin's first, light first, then the others by name.
	if got := strings.Join(names[:6], " "); got != "Catppuccin Latte Catppuccin Frappé Catppuccin Macchiato Catppuccin Mocha Alucard Ayu Dark" || len(names) != 35 {
		t.Errorf("%d themes: %q", len(names), names)
	}
	for _, th := range themes[:4] {
		if th.Accent != "mauve" {
			t.Errorf("%s: accent %q", th.Name, th.Accent)
		}
	}
	if themes[0].Dark || !themes[3].Dark || themes[3].Colors["base"] != "#1e1e2e" || themes[0].Colors["mauve"] != "#8839ef" {
		t.Error("Latte or Mocha is not Catppuccin's")
	}
}

func TestFind(t *testing.T) {
	themes := Builtin()
	for _, c := range []struct {
		name string
		dark bool
		want string
	}{
		{"", false, "Catppuccin Latte"}, {"", true, "Catppuccin Mocha"},
		{"Catppuccin Frappé", false, "Catppuccin Frappé"}, {"Catppuccin Frappé", true, "Catppuccin Frappé"},
		{"Gone", true, "Catppuccin Mocha"}, {"Gone", false, "Catppuccin Latte"},
	} {
		if got := Find(themes, c.name, c.dark).Name; got != c.want {
			t.Errorf("Find(%q, dark %v) is %s, want %s", c.name, c.dark, got, c.want)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	neutrals := `"text":"#111111","subtext1":"#222222","subtext0":"#333333","overlay2":"#444444","overlay1":"#555555","overlay0":"#666666","surface2":"#777777","surface1":"#888888","surface0":"#999999","base":"#fafafa","mantle":"#f0f0f0","crust":"#e0e0e0"`
	write("mine.json", `{"name":"Mine","accent":"ink","colors":{`+neutrals+`,"ink":"#123456","blue":"#0000ff"}}`)
	write("broken.json", `{"name":`)
	write("unnamed.json", `{"colors":{`+neutrals+`}}`)
	write("short.json", `{"name":"Short","colors":{"text":"#000000"}}`)
	write("badhex.json", `{"name":"Bad","colors":{`+neutrals+`,"blue":"blue"}}`)
	write("noaccent.json", `{"name":"No","accent":"gold","colors":{`+neutrals+`}}`)
	write("notes.txt", "not a theme")

	themes, problems := Load(dir)
	if len(themes) != 1 || themes[0].Name != "Mine" {
		t.Fatalf("themes %+v", themes)
	}
	if len(problems) != 5 {
		t.Errorf("%d problems: %v", len(problems), problems)
	}
	mine := &themes[0]
	// Its accent is its own, it gives the lanes the hues it has, and a
	// color it has not is its text's.
	if mine.UI().Accent != ui.Hex("#123456") {
		t.Errorf("accent %v", mine.UI().Accent)
	}
	if lanes := mine.Lanes(6); len(lanes) != 6 || lanes[0] != ui.Hex("#0000ff") {
		t.Errorf("lanes %v", lanes)
	}
	if mine.Color("mauve") != ui.Hex("#111111") {
		t.Errorf("a color it has not: %v", mine.Color("mauve"))
	}
	mine.Editor() // with few colors still
}

func TestMix(t *testing.T) {
	a, b := ui.RGB(0, 0, 0), ui.RGB(200, 100, 50)
	if Mix(a, b, 0) != a || Mix(a, b, 1) != b || Mix(a, b, 0.5) != ui.RGB(100, 50, 25) {
		t.Errorf("mix: %v %v %v", Mix(a, b, 0), Mix(a, b, 1), Mix(a, b, 0.5))
	}
}

// Following the system, the theme named for its appearance shows when it
// is of that appearance; one of the other, or that is none, gives way to
// the one that comes with the app.
func TestFollowing(t *testing.T) {
	themes := Builtin()
	for _, c := range []struct {
		light, dark string
		system      bool
		want        string
	}{
		{"", "", false, Light},
		{"", "", true, Dark},
		{"", "Catppuccin Frappé", true, "Catppuccin Frappé"},
		{"", "Catppuccin Frappé", false, Light},
		{"Catppuccin Mocha", "Catppuccin Latte", false, Light}, // each of the other kind
		{"Catppuccin Mocha", "Catppuccin Latte", true, Dark},
		{"Gone", "Gone", true, Dark},
	} {
		if got := Following(themes, c.light, c.dark, c.system).Name; got != c.want {
			t.Errorf("Following(%q, %q, dark %v) is %s, want %s", c.light, c.dark, c.system, got, c.want)
		}
	}
	if Named(themes, "Catppuccin Frappé") == nil || Named(themes, "") != nil {
		t.Error("Named finds what is not, or not what is")
	}
}

// What is written over a fill is what is read over it: white over the
// deep red and green of the light theme, the dark over the pale ones of
// the dark theme.
func TestOverAFill(t *testing.T) {
	white := ui.RGB(255, 255, 255)
	for _, th := range Builtin() {
		u := th.UI()
		for _, fill := range []ui.Color{u.Danger, u.Success} {
			got := Over(fill, u)
			if th.Name == Light && got != white {
				t.Errorf("%s: over %v, %v", th.Name, fill, got)
			}
			if th.Name == Dark && got != u.Background {
				t.Errorf("%s: over %v, %v, not the background", th.Name, fill, got)
			}
		}
	}
}

// A theme copied is the user's: written, it is read back as it was, from
// a file of its own, under a name no other has.
func TestCopyWriteAndRead(t *testing.T) {
	dir := t.TempDir()
	all := Builtin()
	mocha := Named(all, "Catppuccin Mocha")
	name := Free(all, "Catppuccin Mocha")
	if name != "Catppuccin Mocha 2" {
		t.Fatalf("the free name is %q", name)
	}
	mine := mocha.Copy(name)
	mine.Colors["red"] = "#d20f39"
	if mocha.Colors["red"] == "#d20f39" {
		t.Fatal("the copy has the colors of the theme it is of")
	}
	file := FileFor(dir, "Mocha 2 — mine!")
	if filepath.Base(file) != "mocha-2-mine.json" {
		t.Errorf("the file is %s", filepath.Base(file))
	}
	if err := mine.Write(file); err != nil {
		t.Fatal(err)
	}
	if again := FileFor(dir, "Mocha 2 — mine!"); filepath.Base(again) != "mocha-2-mine-2.json" {
		t.Errorf("the next file is %s", filepath.Base(again))
	}
	themes, problems := Load(dir)
	if len(problems) != 0 || len(themes) != 1 {
		t.Fatalf("%d themes, problems %v", len(themes), problems)
	}
	got := themes[0]
	if got.Name != name || !got.Dark || got.Accent != mocha.Accent || got.File != file || !maps.Equal(got.Colors, mine.Colors) {
		t.Errorf("read back: %+v", got)
	}
}
