// Package theme is the colors of the app: themes are data, files of the
// same form whether they come with the app or the user adds them.
//
// The four that come with it are Catppuccin's (MIT, catppuccin.com), whose
// names of colors the form takes: twelve neutrals, from text to crust, and
// fourteen colors, from rosewater to lavender.
package theme

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A Theme is a set of named colors.
type Theme struct {
	Name string `json:"name"`
	Dark bool   `json:"dark"`
	// Accent names the color of what is chosen and of the main buttons:
	// mauve when empty.
	Accent string `json:"accent,omitempty"`
	// Colors are "#rrggbb" by name. Neutrals has those a theme must have.
	Colors map[string]string `json:"colors"`
}

// Neutrals are the colors every theme has: the text, the lighter texts,
// what lies over the surfaces, the surfaces, and the backgrounds.
var Neutrals = []string{
	"text", "subtext1", "subtext0", "overlay2", "overlay1", "overlay0",
	"surface2", "surface1", "surface0", "base", "mantle", "crust",
}

// Hues are the colors of a theme beside its neutrals, in the order
// branches take them in the graph: one far from the one before.
var Hues = []string{
	"blue", "peach", "green", "mauve", "red", "teal", "yellow",
	"pink", "sapphire", "maroon", "sky", "flamingo", "lavender", "rosewater",
}

//go:embed themes/*.json
var builtin embed.FS

// Light and Dark name the themes that follow the system's appearance.
const (
	Light = "Latte"
	Dark  = "Mocha"
)

// Builtin returns the themes that come with the app, light first.
func Builtin() []Theme {
	var themes []Theme
	for _, name := range []string{"latte", "frappe", "macchiato", "mocha"} {
		data, err := builtin.ReadFile("themes/" + name + ".json")
		if err != nil {
			panic(err)
		}
		t, err := parse(data)
		if err != nil {
			panic(fmt.Sprintf("theme %s: %v", name, err))
		}
		themes = append(themes, t)
	}
	return themes
}

// Load reads the themes of a directory, one a .json file, by name: those
// the user added. Files that are no theme are left out, with why.
func Load(dir string) (themes []Theme, problems []error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	slices.Sort(files)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err == nil {
			var t Theme
			if t, err = parse(data); err == nil {
				themes = append(themes, t)
				continue
			}
		}
		problems = append(problems, fmt.Errorf("%s: %w", filepath.Base(file), err))
	}
	return themes, problems
}

func parse(data []byte) (Theme, error) {
	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return t, err
	}
	if strings.TrimSpace(t.Name) == "" {
		return t, fmt.Errorf("no name")
	}
	for _, name := range Neutrals {
		if _, ok := t.Colors[name]; !ok {
			return t, fmt.Errorf("no color %q", name)
		}
	}
	for name, hex := range t.Colors {
		if !validHex(hex) {
			return t, fmt.Errorf("color %q is %q, not #rrggbb", name, hex)
		}
	}
	if t.Accent != "" {
		if _, ok := t.Colors[t.Accent]; !ok {
			return t, fmt.Errorf("the accent, %q, is no color of the theme", t.Accent)
		}
	}
	return t, nil
}

func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	return strings.Trim(strings.ToLower(s[1:]), "0123456789abcdef") == ""
}

// Find returns the theme of a name among themes; for a name that is none
// of them, as the empty one, the one following the system's appearance.
func Find(themes []Theme, name string, systemDark bool) *Theme {
	fallback := Light
	if systemDark {
		fallback = Dark
	}
	var found *Theme
	for i := range themes {
		switch themes[i].Name {
		case name:
			return &themes[i]
		case fallback:
			found = &themes[i]
		}
	}
	if found == nil && len(themes) > 0 {
		found = &themes[0]
	}
	return found
}

// Color returns a color of the theme, and the text's for a name it has
// not: a theme may have fewer colors than Catppuccin's.
func (t *Theme) Color(name string) ui.Color {
	if hex, ok := t.Colors[name]; ok {
		return ui.Hex(hex)
	}
	return ui.Hex(t.Colors["text"])
}

func (t *Theme) accent() ui.Color {
	if t.Accent != "" {
		return t.Color(t.Accent)
	}
	if _, ok := t.Colors["mauve"]; ok {
		return t.Color("mauve")
	}
	return t.Color("text")
}

// Mix returns a color between two: a at 0, b at 1.
func Mix(a, b ui.Color, amount float32) ui.Color {
	mix := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*amount + 0.5) }
	return ui.RGB(mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B))
}

// UI returns the theme of the window's widgets.
func (t *Theme) UI() *ui.Theme {
	base := ui.LightTheme()
	if t.Dark {
		base = ui.DarkTheme()
	}
	u := *base.WithAccent(t.accent())
	u.Dark = t.Dark
	u.Background = t.Color("base")
	u.Surface = t.Color("surface0")
	u.SurfaceHover = t.Color("surface1")
	u.SurfacePressed = t.Color("surface2")
	u.Border = t.Color("surface1")
	u.Text = t.Color("text")
	u.TextMuted = t.Color("subtext0")
	u.AccentText = t.Color("base")
	u.InactiveAccent = t.Color("overlay0")
	u.Danger = t.Color("red")
	u.Warning = t.Color("yellow")
	u.Success = t.Color("green")
	u.Scrollbar = t.Color("overlay0")
	u.Inverse, u.InverseText = t.Color("crust"), t.Color("text")
	if !t.Dark {
		u.Inverse, u.InverseText = t.Color("text"), t.Color("base")
	}
	return &u
}

// List returns the theme of the lists: that of the widgets, with the row
// chosen filled with the accent toned down to the background, and the
// text's own color on it, so that what a row holds reads the same chosen
// or not.
func (t *Theme) List() *ui.Theme {
	u := *t.UI()
	u.Accent = Mix(t.Color("base"), t.accent(), 0.28)
	u.AccentHover, u.AccentPressed = u.Accent, u.Accent
	u.AccentText = t.Color("text")
	u.InactiveAccent = t.Color("surface0")
	return &u
}

// Sidebar returns the color behind the panels beside the graph.
func (t *Theme) Sidebar() ui.Color { return t.Color("mantle") }

// Lanes returns the colors of the graph's lanes, in the order they are
// given out: the theme's hues, those it has.
func (t *Theme) Lanes() []ui.Color {
	var lanes []ui.Color
	for _, name := range Hues {
		if _, ok := t.Colors[name]; ok {
			lanes = append(lanes, t.Color(name))
		}
	}
	if len(lanes) == 0 {
		lanes = []ui.Color{t.accent()}
	}
	return lanes
}

// Editor returns the theme of the diffs: the widgets', with the tokens of
// code in the theme's colors, as Catppuccin's own style guide gives them.
func (t *Theme) Editor() *editor.Theme {
	e := *editor.DefaultTheme(t.UI())
	e.Background = t.Color("base")
	e.Text = t.Color("text")
	e.LineNumber = t.Color("overlay1")
	e.ActiveLineNumber = t.Color("lavender")
	e.ActiveLine = Mix(t.Color("base"), t.Color("text"), 0.05)
	e.Cursor = t.Color("rosewater")
	e.Added, e.Deleted, e.Modified = t.Color("green"), t.Color("red"), t.Color("yellow")
	e.Error, e.Warning, e.Info, e.Hint = t.Color("red"), t.Color("yellow"), t.Color("blue"), t.Color("teal")
	for kind, name := range map[editor.TokenKind]string{
		editor.TokenKeyword: "mauve", editor.TokenType: "yellow", editor.TokenFunction: "blue",
		editor.TokenNumber: "peach", editor.TokenString: "green", editor.TokenComment: "overlay2",
	} {
		e.Tokens[kind].Color = t.Color(name)
	}
	return &e
}
