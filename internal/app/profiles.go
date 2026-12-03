package app

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// profiles is what the settings show of the theme that is changed there:
// a theme is a set of colors of the user's as much as of the app's, to
// copy, to change color by color, to give away and to take from others.
type profiles struct {
	name    string            // the theme shown: the one in use at first
	of      string            // the theme, and the state of it, that what is typed is of
	title   string            // its name, as typed
	hex     map[string]string // its colors, as typed
	asking  bool              // whether to delete it is asked
	problem string            // what went wrong last, in plain words
}

func hexOf(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// themeSettings are the themes themselves: one is chosen, copied, taken
// from a file or written to one, and, when it is the user's, changed.
func (a *App) themeSettings(c *ui.Context) {
	t := c.Theme()
	p := &a.profiles
	th := theme.Named(a.Themes, p.name)
	if th == nil {
		th = a.theme
	}
	if th == nil {
		return
	}
	p.name = th.Name
	if of := fmt.Sprint(th.Name, "|", th.Stamp); of != p.of {
		p.of, p.title, p.hex = of, th.Name, map[string]string{}
		for _, name := range slices.Concat(theme.Neutrals, theme.Hues) {
			p.hex[name] = hexOf(th.Color(name))
		}
	}
	// Those that come with the app have no file, and stay as they are.
	own := th.File != ""
	name := th.Name

	setting(c, locales.ThemeEdit(), func() {
		var names []string
		for _, other := range a.Themes {
			names = append(names, other.Name)
		}
		if ui.Select(c, &p.name, names).Label(locales.ThemeEdit()).FillWidth().Changed() {
			p.problem = ""
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if unless(c, ui.Button(c, locales.ThemeDuplicate()), why(a.ThemesDir == "", locales.OffUnavailable())).Clicked() {
				a.later(func() { a.duplicateTheme(name) })
			}
			if unless(c, ui.Button(c, locales.ThemeImport()), why(a.ThemesDir == "" || a.PickFile == nil, locales.OffUnavailable())).Clicked() {
				a.later(a.importTheme)
			}
			if unless(c, ui.Button(c, locales.ThemeExport()), why(a.SaveFile == nil, locales.OffUnavailable())).Clicked() {
				a.later(func() { a.exportTheme(name) })
			}
			if own && ui.Button(c, locales.ThemeDelete()).Clicked() {
				p.asking = true
			}
		})
		if p.problem != "" {
			ui.Text(c, p.problem).FontSize(fs(11)).TextColor(t.Danger)
		}
		if !own {
			ui.Text(c, locales.ThemeBuiltinHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		}
	})
	if ui.AlertDialog(c, &p.asking, locales.ThemeDeleteAsk(name), locales.ThemeDeleteBody(), locales.DialogCancel(), locales.ThemeDelete()) == 1 {
		a.later(func() { a.deleteTheme(name) })
	}
	if !own {
		return
	}

	setting(c, locales.ThemeName(), func() {
		if ui.TextInput(c, &p.title).Label(locales.ThemeName()).FillWidth().Changed() {
			a.renameTheme(th, strings.TrimSpace(p.title))
		}
	})
	a.either(c, locales.ThemeKind(), th.Dark, locales.ThemeKindLight(), locales.ThemeKindDark(), func(dark bool) {
		th.Dark = dark
		a.keepTheme(th)
	})
	setting(c, locales.ThemeAccent(), func() {
		accent := th.Accent
		if accent == "" {
			accent = "mauve"
		}
		if ui.Select(c, &accent, theme.Hues).Label(locales.ThemeAccent()).Width(fs(220)).Changed() {
			th.Accent = accent
			a.keepTheme(th)
		}
	})
	setting(c, locales.ThemeColors(), func() {
		cell := func(name string) {
			ui.Row(c.Key(name)).Gap(6).AlignItems(ui.Center).Grow(1).Basis(0).Shrink(1).Children(func() {
				color := th.Color(name)
				if ui.ColorWell(c, &color).Label(name).Changed() {
					a.setThemeColor(th, name, hexOf(color))
				}
				ui.Text(c, name).Grow(1).Shrink(1).MaxLines(1)
				typed := p.hex[name]
				if ui.TextInput(c, &typed).Label(locales.ThemeColorCode(name)).Font(mono()).FontSize(fs(12)).Width(fs(82)).Changed() {
					// Kept as typed until it is a color.
					p.hex[name] = typed
					if theme.ValidHex(typed) {
						a.setThemeColor(th, name, strings.ToLower(typed))
					}
				}
			})
		}
		// Two by two: the neutrals, then the colors.
		for _, names := range [][]string{theme.Neutrals, theme.Hues} {
			for i := 0; i < len(names); i += 2 {
				ui.Row(c.Key(names[i])).Gap(12).FillWidth().Children(func() {
					cell(names[i])
					if i+1 < len(names) {
						cell(names[i+1])
					}
				})
			}
		}
	})
}

// keepTheme writes a theme of the user's that was changed, and has what
// is drawn with it drawn again.
func (a *App) keepTheme(th *theme.Theme) {
	th.Stamp++
	a.profiles.problem = ""
	if th.File == "" {
		return
	}
	if err := th.Write(th.File); err != nil {
		a.profiles.problem = locales.ThemeSaveFailed(err.Error())
	}
}

func (a *App) setThemeColor(th *theme.Theme, name, hex string) {
	if th.Colors[name] == hex {
		return
	}
	th.Colors[name] = hex
	a.keepTheme(th)
}

// renameTheme gives a theme a name no other has; the settings that named
// it name it still.
func (a *App) renameTheme(th *theme.Theme, name string) {
	p := &a.profiles
	if name == th.Name {
		p.problem = ""
		return
	}
	if name == "" || theme.Named(a.Themes, name) != nil {
		p.problem = locales.ThemeNameTaken()
		return
	}
	for _, set := range []*string{&a.Settings.Theme, &a.Settings.ThemeLight, &a.Settings.ThemeDark} {
		if *set == th.Name {
			*set = name
		}
	}
	th.Name, p.name = name, name
	// What is typed stays as it is typed, spaces at its ends too.
	p.of = fmt.Sprint(name, "|", th.Stamp+1)
	a.keepTheme(th)
	a.changed()
}

// addTheme puts a theme among the user's, in a file of its own, and shows
// it in the settings.
func (a *App) addTheme(th theme.Theme) bool {
	th.Name = theme.Free(a.Themes, th.Name)
	th.File = theme.FileFor(a.ThemesDir, th.Name)
	if err := th.Write(th.File); err != nil {
		a.profiles.problem = locales.ThemeSaveFailed(err.Error())
		return false
	}
	a.Themes = append(a.Themes, th)
	if a.OnThemes != nil {
		a.OnThemes(a.Themes)
	}
	a.profiles.name, a.profiles.problem = th.Name, ""
	return true
}

// duplicateTheme copies a theme into one of the user's, which becomes the
// one in use: what is changed of it shows as it is changed.
func (a *App) duplicateTheme(name string) {
	th := theme.Named(a.Themes, name)
	if th == nil || a.ThemesDir == "" {
		return
	}
	if a.addTheme(th.Copy(locales.ThemeCopyName(name))) {
		a.Settings.Theme = a.profiles.name
		a.changed()
	}
}

// importTheme takes a theme from a file the user chooses, which is copied
// among theirs.
func (a *App) importTheme() {
	if a.PickFile == nil || a.ThemesDir == "" {
		return
	}
	file := a.PickFile()
	if file == "" {
		return
	}
	th, err := theme.Read(file)
	if err != nil {
		a.profiles.problem = locales.ThemeImportFailed(err.Error())
		return
	}
	a.addTheme(th)
}

// exportTheme writes a theme, the app's or the user's, where the user
// says.
func (a *App) exportTheme(name string) {
	th := theme.Named(a.Themes, name)
	if th == nil || a.SaveFile == nil {
		return
	}
	file := a.SaveFile(theme.FileName(name))
	if file == "" {
		return
	}
	a.profiles.problem = ""
	if err := th.Write(file); err != nil {
		a.profiles.problem = locales.ThemeSaveFailed(err.Error())
	}
}

// deleteTheme takes a theme of the user's away, with its file; where it
// was the one in use, the app's is again.
func (a *App) deleteTheme(name string) {
	i := slices.IndexFunc(a.Themes, func(th theme.Theme) bool { return th.Name == name })
	if i < 0 || a.Themes[i].File == "" {
		return
	}
	if err := os.Remove(a.Themes[i].File); err != nil && !os.IsNotExist(err) {
		a.profiles.problem = locales.ThemeSaveFailed(err.Error())
		return
	}
	// A list of its own: the tabs that still draw with the old one are
	// not drawn with another theme in the place of theirs.
	a.Themes = slices.Delete(slices.Clone(a.Themes), i, i+1)
	if a.OnThemes != nil {
		a.OnThemes(a.Themes)
	}
	for _, set := range []*string{&a.Settings.Theme, &a.Settings.ThemeLight, &a.Settings.ThemeDark} {
		if *set == name {
			*set = ""
		}
	}
	a.profiles = profiles{}
	a.changed()
}
