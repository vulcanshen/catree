// Package theme is the colors of the app: themes are data, files of the
// same form whether they come with the app or the user adds them.
//
// The first four that come with it are Catppuccin's (MIT, catppuccin.com),
// whose names of colors the form takes: twelve neutrals, from text to
// crust, and fourteen colors, from rosewater to lavender. The others are
// the palettes of other projects in that form, each named in
// THIRD-PARTY.md with its license.
package theme

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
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
	// File is where a theme of the user's is kept, "" for one that comes
	// with the app, which is not changed. Stamp counts the changes made
	// to it since it was read: what is drawn with it is drawn again.
	File  string `json:"-"`
	Stamp int    `json:"-"`

	made *madeLanes // the colors Lanes made of it so far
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
	Light = "Catppuccin Latte"
	Dark  = "Catppuccin Mocha"
)

// Renamed returns the name a theme goes by now: those of Catppuccin were
// named without it while they were the only ones, and settings kept then
// name them so.
func Renamed(name string) string {
	switch name {
	case "Latte", "Frappé", "Macchiato", "Mocha":
		return "Catppuccin " + name
	}
	return name
}

// catppuccin are the files of Catppuccin's themes, light first.
var catppuccin = []string{"latte", "frappe", "macchiato", "mocha"}

// Builtin returns the themes that come with the app: Catppuccin's, light
// first, then the others by name.
func Builtin() []Theme {
	names := slices.Clone(catppuccin)
	files, err := builtin.ReadDir("themes")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		if name := strings.TrimSuffix(f.Name(), ".json"); !slices.Contains(catppuccin, name) {
			names = append(names, name)
		}
	}
	var themes []Theme
	for _, name := range names {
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
		t, err := Read(file)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", filepath.Base(file), err))
			continue
		}
		t.File = file
		themes = append(themes, t)
	}
	return themes, problems
}

// Read reads the theme of a file, which is kept nowhere yet.
func Read(file string) (Theme, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Theme{}, err
	}
	return parse(data)
}

// Write keeps the theme in a file, as Read reads it.
func (t *Theme) Write(file string) error {
	data, err := json.MarshalIndent(t, "", "\t")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}

// Copy returns the theme under another name, with colors of its own and
// no file: the user's to change.
func (t *Theme) Copy(name string) Theme {
	return Theme{Name: name, Dark: t.Dark, Accent: t.Accent, Colors: maps.Clone(t.Colors)}
}

// Free returns a name no theme has: the one given, or it with the first
// number that makes it so.
func Free(themes []Theme, name string) string {
	free := name
	for n := 2; Named(themes, free) != nil; n++ {
		free = fmt.Sprintf("%s %d", name, n)
	}
	return free
}

// FileName returns the name of a file for a theme of a name: the name in
// small letters and digits.
func FileName(name string) string {
	file := FileFor("\x00", name) // a directory that is none: nothing is there
	return filepath.Base(file)
}

// FileFor returns a file of a directory that is not there yet, for a
// theme of a name, named as FileName names it.
func FileFor(dir, name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "theme"
	}
	file := filepath.Join(dir, base+".json")
	for n := 2; ; n++ {
		if _, err := os.Stat(file); err != nil {
			return file
		}
		file = filepath.Join(dir, fmt.Sprintf("%s-%d.json", base, n))
	}
}

// ValidHex tells whether a color is written "#rrggbb".
func ValidHex(s string) bool { return validHex(s) }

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

// Named returns the theme of a name among themes, nil when it is none of
// them.
func Named(themes []Theme, name string) *Theme {
	for i := range themes {
		if themes[i].Name == name {
			return &themes[i]
		}
	}
	return nil
}

// Following returns the theme that follows the system's appearance: the
// one named for that appearance when it is of it, a light one for a light
// system and a dark one for a dark, else the one that comes with the app.
func Following(themes []Theme, light, dark string, systemDark bool) *Theme {
	name := light
	if systemDark {
		name = dark
	}
	if th := Named(themes, name); th != nil && th.Dark == systemDark {
		return th
	}
	return Find(themes, "", systemDark)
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

// Over returns the color of what is written over a fill: white, or the
// darker of the window's background and its text, whichever is read
// better over it. A deep red takes white, a pale one the dark.
func Over(fill ui.Color, t *ui.Theme) ui.Color {
	dark := t.Background
	if luminance(t.Text) < luminance(dark) {
		dark = t.Text
	}
	white := ui.RGB(255, 255, 255)
	if contrast(white, fill) >= contrast(dark, fill) {
		return white
	}
	return dark
}

// luminance and contrast are those of WCAG 2.
func luminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func contrast(a, b ui.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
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
	// What shows under the pointer is in the lavender of the theme, on
	// its darkest: told from the text of the window it shows over.
	u.Inverse, u.InverseText = t.Color("crust"), t.Color("lavender")
	if !t.Dark {
		u.Inverse = t.Color("text")
	}
	return &u
}

// List returns the theme of the lists: that of the widgets, with the row
// chosen filled with a neutral, as Catppuccin has selections, which is
// the color of no branch: the marks of the graph all stand out on it. The
// text's own color on it, so that what a row holds reads the same chosen
// or not.
func (t *Theme) List() *ui.Theme {
	u := *t.UI()
	u.Accent = Mix(t.Color("base"), t.Color("overlay2"), 0.3)
	u.AccentHover, u.AccentPressed = u.Accent, u.Accent
	// Under the pointer a row fills less: it is not the one chosen.
	u.SurfaceHover = Mix(t.Color("base"), t.Color("overlay2"), 0.12)
	u.AccentText = t.Color("text")
	u.InactiveAccent = t.Color("surface0")
	return &u
}

// Sidebar returns the color behind the panels beside the graph.
func (t *Theme) Sidebar() ui.Color { return t.Color("mantle") }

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
