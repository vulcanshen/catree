package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/locales"
)

// The text of the settings: how much larger than the theme's own every
// size the app gives is, and the family of code. The app has one window,
// which sets them as it builds each frame.
var (
	textScale  float32 = 1
	codeFamily         = "monospace"
)

// fs is a size of text, or what goes with one, as the settings scale it.
func fs(size float32) float32 { return size * textScale }

// mono is the family of code, hashes and diffs.
func mono() string { return codeFamily }

// The languages the app comes in, by their own names.
var languages = []struct{ tag, name string }{{"en", "English"}, {"zh-Hant", "繁體中文"}}

// The sizes of text offered.
var fontSizes = []float32{11, 12, 13, 14, 15, 16, 18, 20}

// families lists the fonts of the system, once: all of them, and those
// with characters of one width, for code.
func (a *App) families() (all, code []string) {
	if a.fonts == nil {
		a.fonts = []string{}
		for _, f := range ui.FontFamilies() {
			a.fonts = append(a.fonts, f.Name)
			if f.Monospaced {
				a.codeFonts = append(a.codeFonts, f.Name)
			}
		}
	}
	return a.fonts, a.codeFonts
}

// changed keeps the settings once one is changed.
func (a *App) changed() {
	if a.OnSettings != nil {
		a.OnSettings(a.Settings)
	}
}

// textSettings are the settings of the language and of the text.
func (a *App) textSettings(c *ui.Context) {
	t := c.Theme()
	row := func(name string, field func()) {
		ui.Column(c).Gap(6).Grow(1).Basis(0).Shrink(1).Children(func() {
			ui.Text(c, name).FontSize(fs(12)).TextColor(t.TextMuted)
			field()
		})
	}
	// Two to a line.
	pair := func(fields func()) { ui.Row(c).Gap(12).FillWidth().Children(fields) }
	// pick is a choice among names, the first of which is no choice: the
	// system's. Value is the setting, "" for the first.
	pick := func(name, first string, names []string, value *string, combo bool) {
		row(name, func() {
			options := append([]string{first}, names...)
			chosen := first
			if *value != "" {
				chosen = *value
			}
			field := ui.Select
			if combo {
				field = ui.Combobox // long lists, which typing filters
			}
			if field(c, &chosen, options).Label(name).FillWidth().Changed() {
				*value = chosen
				if chosen == first {
					*value = ""
				}
				a.changed()
			}
		})
	}

	pair(func() {
		row(locales.SettingsLanguage(), func() {
			options, chosen := []string{locales.SettingsLanguageSystem()}, locales.SettingsLanguageSystem()
			for _, l := range languages {
				options = append(options, l.name)
				if l.tag == a.Settings.Language {
					chosen = l.name
				}
			}
			if ui.Select(c, &chosen, options).Label(locales.SettingsLanguage()).FillWidth().Changed() {
				a.Settings.Language = ""
				for _, l := range languages {
					if l.name == chosen {
						a.Settings.Language = l.tag
					}
				}
				if a.SetLocale != nil {
					a.SetLocale(a.Settings.Language)
				}
				a.changed()
			}
		})
		row(locales.SettingsFontSize(), func() {
			options, chosen := []string{locales.SettingsFontSizeSystem()}, locales.SettingsFontSizeSystem()
			for _, size := range fontSizes {
				name := strconv.Itoa(int(size))
				options = append(options, name)
				if size == a.Settings.FontSize {
					chosen = name
				}
			}
			if ui.Select(c, &chosen, options).Label(locales.SettingsFontSize()).FillWidth().Changed() {
				size, _ := strconv.Atoi(chosen) // 0 for the system's
				a.Settings.FontSize = float32(size)
				a.changed()
			}
		})
	})
	// Alone on its line, in a row as the pairs are, which gives it its height.
	pair(func() {
		row(locales.SettingsFetch(), func() {
			off := locales.SettingsFetchOff()
			minutes := []int{1, 5, 15, 30, 60}
			options, chosen := []string{off}, off
			every := int(a.Settings.FetchEvery().Minutes())
			for _, n := range minutes {
				name := locales.SettingsFetchMinutes(n)
				options = append(options, name)
				if n == every {
					chosen = name
				}
			}
			if ui.Select(c, &chosen, options).Label(locales.SettingsFetch()).FillWidth().Changed() {
				a.Settings.FetchMinutes = -1
				for _, n := range minutes {
					if chosen == locales.SettingsFetchMinutes(n) {
						a.Settings.FetchMinutes = n
					}
				}
				a.changed()
			}
		})
	})
	all, code := a.families()
	pair(func() {
		pick(locales.SettingsFont(), locales.SettingsFontSystem(), all, &a.Settings.Font, true)
		pick(locales.SettingsCodeFont(), locales.SettingsFontSystem(), code, &a.Settings.CodeFont, true)
	})

	// The terminal's.
	ui.Text(c, locales.SettingsTerminal()).Bold().Padding(6, 0, 0, 0)
	pair(func() {
		pick(locales.SettingsTerminalFont(), locales.SettingsTerminalFontCode(), code, &a.Settings.TerminalFont, true)
		row(locales.SettingsTerminalSize(), func() {
			options, chosen := []string{locales.SettingsTerminalSizeText()}, locales.SettingsTerminalSizeText()
			for _, size := range fontSizes {
				name := strconv.Itoa(int(size))
				options = append(options, name)
				if size == a.Settings.TerminalFontSize {
					chosen = name
				}
			}
			if ui.Select(c, &chosen, options).Label(locales.SettingsTerminalSize()).FillWidth().Changed() {
				size, _ := strconv.Atoi(chosen) // 0 for the text's
				a.Settings.TerminalFontSize = float32(size)
				a.changed()
			}
		})
	})
	pair(func() {
		row(locales.SettingsTerminalShell(), func() {
			if ui.TextInput(c, &a.Settings.TerminalShell).Label(locales.SettingsTerminalShell()).
				Placeholder(locales.SettingsTerminalShellDefault(defaultShell())).Font(mono()).FillWidth().Changed() {
				a.changed()
			}
			ui.Text(c, locales.SettingsTerminalShellHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		})
	})
}
