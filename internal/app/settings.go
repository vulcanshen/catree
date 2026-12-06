package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// The pages of the settings, in the order of their tabs.
const (
	settingsGeneral = iota
	settingsAppearance
	settingsOfTerminal
	settingsAccounts
	settingsIdentity
	settingsAI
	settingsLog
	settingsAbout
)

// How high a page of the settings is, before the size of the text.
const settingsPageH = 448

// settingsView is the dialog of the user's choices, which Cmd+, opens
// too: tabs across its top, and under them the page of the one chosen, a
// setting a line, its name before it.
func (a *App) settingsView(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.settingsUI = true
	}
	ui.Modal(c, &a.settingsUI, func() {
		ui.Column(c).Width(fs(620)).Label(locales.SettingsTitle()).Children(func() {
			var tabs []pageTab
			for i, tab := range []pageTab{
				{icon: iconPreferences, name: locales.SettingsGeneral()},
				{icon: iconAppearance, name: locales.SettingsAppearance()},
				{icon: iconTerminal, name: locales.SettingsTerminal()},
				{icon: iconAccount, name: locales.SettingsAccounts()},
				{icon: iconIdentity, name: locales.SettingsIdentity()},
				{icon: iconAI, name: locales.SettingsAi(), ofAI: true},
				{icon: iconLog, name: locales.SettingsLog()},
				{icon: iconAbout, name: locales.SettingsAbout()},
			} {
				tab.at = i
				if i == settingsAccounts && a.Accounts == nil || i == settingsAI && a.AI == nil || i == settingsLog && a.Log == nil {
					continue
				}
				tabs = append(tabs, tab)
			}
			a.pageTabs(c, tabs, &a.settingsTab)
			ui.Divider(c).Margin(10, 0, 0, 0)
			// As high for every page, whatever it holds: the dialog keeps
			// its size and its place from one to the next, and a page
			// with more than fits scrolls.
			ui.Scroll(c.Key(a.settingsTab)).Height(fs(settingsPageH)).FillWidth().Children(func() {
				ui.Column(c).Gap(14).FillWidth().Padding(20, 12, 8, 12).Children(func() {
					switch a.settingsTab {
					case settingsAppearance:
						a.appearanceSettings(c)
					case settingsOfTerminal:
						a.terminalSettings(c)
					case settingsAccounts:
						a.accountSettings(c)
					case settingsIdentity:
						a.identitySettings(c)
					case settingsAI:
						a.aiSettings(c)
					case settingsLog:
						a.logSettings(c)
					case settingsAbout:
						a.aboutSettings(c)
					default:
						a.generalSettings(c)
					}
				})
			})
			ui.Divider(c).Margin(0, 0, 10, 0)
			ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
				if ui.PrimaryButton(c, locales.SettingsDone()).Clicked() {
					a.settingsUI = false
				}
			})
		})
	})
}

// A pageTab is a tab of a dialog of settings: its mark, its name, which
// page it is, and whether the page is of what a model does, whose mark
// keeps the color of that.
type pageTab struct {
	icon *ui.SVG
	name string
	at   int
	ofAI bool
}

// pageTabs are the tabs across the top of a dialog of settings: the one
// chosen is tinted, and a click chooses another.
func (a *App) pageTabs(c *ui.Context, tabs []pageTab, at *int) {
	t := c.Theme()
	ui.Row(c).FillWidth().Justify(ui.Center).Gap(4).Children(func() {
		for _, tab := range tabs {
			chosen := tab.at == *at
			b := ui.Column(c.Key(tab.at)).Role(ui.RoleButton).Label(tab.name).AlignItems(ui.Center).Gap(3).
				Padding(7, 6).MinWidth(fs(68)).Radius(8).Cursor(ui.CursorPointer)
			color, tint := t.TextMuted, t.Accent
			if tab.ofAI {
				tint = a.aiColor() // what a model does has its color
			}
			switch {
			case chosen:
				b.Background(theme.Mix(t.Background, tint, 0.18))
				color = tint
			case b.Hovered():
				b.Background(theme.Mix(t.Background, t.Text, 0.08))
			}
			b.Children(func() {
				mark := color
				if tab.ofAI {
					mark = tint
				}
				ui.Icon(c, tab.icon).FontSize(fs(20)).TextColor(mark)
				ui.Text(c, tab.name).FontSize(fs(11)).TextColor(color).SingleLine()
			})
			if b.Clicked() {
				*at = tab.at
			}
		}
	})
}

// setting is a line of a page: the name of a setting, and after it what
// sets it, which field builds.
func setting(c *ui.Context, name string, field func()) {
	t := c.Theme()
	ui.Row(c).Gap(14).FillWidth().AlignItems(ui.Start).Children(func() {
		// As low as a field of one line, so that the two read as a line.
		ui.Row(c).Width(fs(150)).Shrink(0).MinHeight(fs(28)).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			ui.Text(c, name).TextColor(t.TextMuted).TextAlign(ui.End)
		})
		ui.Column(c).Gap(6).Grow(1).Basis(0).Shrink(1).Children(field)
	})
}

// group is a line between the settings of one kind and those of the next.
func group(c *ui.Context) { ui.Divider(c).Margin(2, 0) }

// among is a setting chosen among names, the first of which is no choice:
// the system's, or what the setting follows. Value is the setting, "" for
// the first. A long list is one that typing filters.
func (a *App) among(c *ui.Context, name, first string, names []string, value *string, long bool) {
	setting(c, name, func() {
		options := append([]string{first}, names...)
		chosen := first
		if *value != "" {
			chosen = *value
		}
		field := ui.Select
		if long {
			field = ui.Combobox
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

// amongThemes is a setting of a theme: first, which is none, then those
// the user added, a line, and those that come with the app.
func (a *App) amongThemes(c *ui.Context, name, first string, themes []theme.Theme, value *string) {
	t := c.Theme()
	var own, builtin []string
	for _, th := range themes {
		if th.File != "" {
			own = append(own, th.Name)
		} else {
			builtin = append(builtin, th.Name)
		}
	}
	setting(c, name, func() {
		chosen := first
		if *value != "" {
			chosen = *value
		}
		sel := ui.SelectBase(c.Key("theme "+name), &chosen)
		b := sel.Trigger.Label(name).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).
			Padding(t.Space(1.5), t.Space(3.5)).Gap(t.Space(1.5)).Radius(t.Radius).Border(1, t.Border).Background(t.Surface)
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.Children(func() {
			ui.Text(c, chosen).SingleLine()
			ui.Icon(c, iconDown).FontSize(fs(11)).TextColor(t.TextMuted)
		})
		sel.Popup(func(panel ui.Element) {
			panel.Margin(t.Space(1), 0, 0, 0).Padding(t.Space(1)).Radius(t.Radius+2).Background(t.Background).Border(1, t.Border).
				Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.18))
			// More than the window has room for: they scroll.
			ui.Scroll(c).MaxHeight(fs(320)).FillWidth().Children(func() {
				one := func(opt string) {
					item := sel.Item(opt).Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius)
					switch {
					case item.Highlighted():
						item.Background(t.Accent).TextColor(t.AccentText)
					case opt == chosen:
						item.Background(t.Surface)
					}
					item.Children(func() { ui.Text(c, opt).SingleLine() })
				}
				one(first)
				for _, opt := range own {
					one(opt)
				}
				if len(own) > 0 && len(builtin) > 0 {
					ui.Divider(c).Margin(t.Space(1), 0)
				}
				for _, opt := range builtin {
					one(opt)
				}
			})
		})
		if b.Changed() {
			*value = chosen
			if chosen == first {
				*value = ""
			}
			a.changed()
		}
	})
}

// size is a setting of a size of text, among those offered: 0 for the
// first, which is no size of its own.
func (a *App) size(c *ui.Context, name, first string, value *float32) {
	setting(c, name, func() {
		options, chosen := []string{first}, first
		for _, size := range fontSizes {
			n := strconv.Itoa(int(size))
			options = append(options, n)
			if size == *value {
				chosen = n
			}
		}
		if ui.Select(c, &chosen, options).Label(name).Width(fs(160)).Changed() {
			n, _ := strconv.Atoi(chosen) // 0 for the first
			*value = float32(n)
			a.changed()
		}
	})
}

// either is a setting that is one of two, of which second says whether
// it is the second.
func (a *App) either(c *ui.Context, name string, second bool, first, other string, set func(second bool)) {
	setting(c, name, func() {
		chosen := 0
		if second {
			chosen = 1
		}
		if chooseWords(c.Key("either "+name), &chosen, name, first, other) {
			set(chosen == 1)
			a.changed()
		}
	})
}

// generalSettings are the language and what the app does by itself.
func (a *App) generalSettings(c *ui.Context) {
	setting(c, locales.SettingsLanguage(), func() {
		options, chosen := []string{locales.SettingsLanguageSystem()}, locales.SettingsLanguageSystem()
		for _, l := range languages {
			options = append(options, l.name)
			if l.tag == a.Settings.Language {
				chosen = l.name
			}
		}
		if ui.Select(c, &chosen, options).Label(locales.SettingsLanguage()).Width(fs(220)).Changed() {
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
	group(c)
	setting(c, locales.SettingsFetch(), func() {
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
		if ui.Select(c, &chosen, options).Label(locales.SettingsFetch()).Width(fs(220)).Changed() {
			a.Settings.FetchMinutes = -1
			for _, n := range minutes {
				if chosen == locales.SettingsFetchMinutes(n) {
					a.Settings.FetchMinutes = n
				}
			}
			a.changed()
		}
	})
	group(c)
	setting(c, locales.SettingsSuggestions(), func() {
		if ui.Checkbox(c, &a.Settings.SuggestionCredit, locales.SettingsSuggestionCredit()).Changed() {
			a.changed()
		}
		ui.Text(c, locales.SettingsSuggestionCreditHint()).FontSize(fs(11)).TextColor(c.Theme().TextMuted)
	})
}

// appearanceSettings are the theme, the text and how the graph is drawn.
func (a *App) appearanceSettings(c *ui.Context) {
	a.amongThemes(c, locales.SettingsTheme(), locales.SettingsThemeSystem(), a.Themes, &a.Settings.Theme)
	if theme.Named(a.Themes, a.Settings.Theme) == nil {
		// Following the system: which light theme while it is light, and
		// which dark one while it is dark, where there are several to
		// choose among. The one that comes with the app is no choice.
		kind := func(name, first string, dark bool, value *string) {
			var others []theme.Theme
			for _, th := range a.Themes {
				if th.Dark == dark && th.Name != first {
					others = append(others, th)
				}
			}
			if len(others) == 0 {
				return
			}
			if th := theme.Named(a.Themes, *value); th == nil || th.Dark != dark {
				*value = "" // a theme taken away since, or of the other kind
			}
			a.amongThemes(c, name, first, others, value)
		}
		kind(locales.SettingsThemeLight(), theme.Light, false, &a.Settings.ThemeLight)
		kind(locales.SettingsThemeDark(), theme.Dark, true, &a.Settings.ThemeDark)
	}
	a.themeSettings(c)
	group(c)
	all, code := a.families()
	a.among(c, locales.SettingsFont(), locales.SettingsFontSystem(), all, &a.Settings.Font, true)
	a.among(c, locales.SettingsCodeFont(), locales.SettingsFontSystem(), code, &a.Settings.CodeFont, true)
	a.size(c, locales.SettingsFontSize(), locales.SettingsFontSizeSystem(), &a.Settings.FontSize)
	group(c)
	a.either(c, locales.SettingsNodes(), a.Settings.DotNodes(), locales.SettingsNodesPaws(), locales.SettingsNodesDots(),
		func(dots bool) {
			a.Settings.GraphNode = settings.NodePaw
			if dots {
				a.Settings.GraphNode = settings.NodeDot
			}
		})
	a.either(c, locales.SettingsLines(), a.Settings.PlainLines(), locales.SettingsLinesTrail(), locales.SettingsLinesLines(),
		func(lines bool) {
			a.Settings.GraphLine = settings.LineTrail
			if lines {
				a.Settings.GraphLine = settings.LineLine
			}
		})
}

// terminalSettings are the terminal's text and the program it runs.
func (a *App) terminalSettings(c *ui.Context) {
	t := c.Theme()
	_, code := a.families()
	a.among(c, locales.SettingsTerminalFont(), locales.SettingsTerminalFontCode(), code, &a.Settings.TerminalFont, true)
	a.size(c, locales.SettingsTerminalSize(), locales.SettingsTerminalSizeText(), &a.Settings.TerminalFontSize)
	group(c)
	setting(c, locales.SettingsTerminalShell(), func() {
		if ui.TextInput(c, &a.Settings.TerminalShell).Label(locales.SettingsTerminalShell()).
			Placeholder(locales.SettingsTerminalShellDefault(defaultShell())).Font(mono()).FillWidth().Changed() {
			a.changed()
		}
		ui.Text(c, locales.SettingsTerminalShellHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
}
