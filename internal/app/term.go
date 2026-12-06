package app

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/bundled"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// termPane is the terminal under the panels: the user's shell, in the
// repository's directory.
type termPane struct {
	term *terminal.Terminal
	open bool
	max  bool    // it takes the room of the panels too
	pct  float32 // of the height, what the panels over it take
	// focus is asked for when the pane opens; focused is whether the
	// terminal had the keys in the last frame, which are then its own.
	focus, focused bool
	look           string // the theme and the font the terminal was given
	err            error  // why there is no terminal
}

// toggleTerminal opens the terminal, starting its shell the first time,
// or hides it: the shell runs on.
func (a *App) toggleTerminal() {
	p := &a.terminal
	if p.open {
		p.open, p.focused = false, false
		return
	}
	p.open, p.focus = true, true
	if p.term != nil {
		return
	}
	var t *terminal.Terminal
	t, p.err = terminal.New(terminal.Options{
		Command: words(a.Settings.TerminalShell),
		Dir:     a.repo.Dir,
		// The git that ships, where the computer has none: with one, the
		// shell finds its own.
		Env: bundled.Shell(),
		// Its end closes the pane, which says nothing of it.
		NoExitMessage: true,
		OnExit: func(int) {
			a.Post(func() {
				if a.terminal.term == t {
					a.closeTerminal()
				}
			})
		},
	})
	if p.err == nil {
		p.term, p.look = t, ""
	}
}

// maximizeTerminal gives the terminal the room of the panels, opening it
// if it is not, or its own pane again.
func (a *App) maximizeTerminal() {
	p := &a.terminal
	if !p.open {
		a.toggleTerminal()
		p.max = true
		return
	}
	p.max, p.focus = !p.max, true
}

// paneButton is a small button of a pane's bar, an icon.
func paneButton(c *ui.Context, icon *ui.SVG, label string, color ui.Color) bool {
	t := c.Theme()
	size := fs(18)
	btn := ui.Row(c).Role(ui.RoleButton).Label(label).Tooltip(label).Size(size, size).Shrink(0).Radius(4).
		Center().Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(theme.Mix(t.Background, t.Text, 0.16))
	}
	btn.Children(func() { ui.Icon(c, icon).FontSize(fs(12)).TextColor(color) })
	return btn.Clicked()
}

// closeTerminal ends the shell, if one runs, and hides the pane.
func (a *App) closeTerminal() {
	p := &a.terminal
	if p.term != nil {
		p.term.Close()
	}
	p.term, p.open, p.focused, p.err = nil, false, false, nil
}

// Close ends what the repository's tab runs.
func (a *App) Close() {
	a.closeTerminal()
	// The git that waits with the commits not read yet is ended.
	if a.reading != nil {
		a.reading.end()
		a.reading = nil
	}
	if a.unwatch != nil {
		a.unwatch()
		a.unwatch = nil
	}
}

// terminalTheme is the theme's colors for the terminal, as Catppuccin's
// style guide gives them to terminals.
func terminalTheme(t *theme.Theme) *terminal.Theme {
	th := &terminal.Theme{
		Foreground: t.Color("text"),
		Background: t.Color("mantle"),
		Cursor:     t.Color("rosewater"),
		Selection:  t.Color("surface2"),
	}
	black, gray, white, bright := "surface1", "surface2", "subtext1", "subtext0"
	if !t.Dark {
		black, gray, white, bright = "subtext1", "subtext0", "surface2", "surface1"
	}
	for i, name := range []string{black, "red", "green", "yellow", "blue", "pink", "teal", white} {
		th.Palette[i], th.Palette[i+8] = t.Color(name), t.Color(name)
	}
	th.Palette[8], th.Palette[15] = t.Color(gray), t.Color(bright)
	return th
}

// terminalFont is the font of the settings for the terminal: its own, or
// that of code, at its own size or that of the text. After a font chosen
// comes a Nerd Font, if the system has one, for the icons prompts and
// programs draw with one, which other fonts lack.
func (a *App) terminalFont() terminal.Font {
	set := a.Settings
	family, size := mono(), fs(13)
	if set.TerminalFont != "" {
		family = set.TerminalFont
	}
	if set.TerminalFontSize > 0 {
		size = set.TerminalFontSize
	}
	_, code := a.families()
	// After a font by its name: the system's own has the system's
	// stand-ins for the characters it lacks, before any font after it.
	if icons := nerdFont(code); icons != "" && icons != family && family != "monospace" {
		family += ", " + icons
	}
	return terminal.Font{Family: family, Size: size}
}

// nerdFont is the family among those to draw a terminal's icons with:
// the one of icons alone, else the first patched with them, of one width
// before any other.
func nerdFont(families []string) string {
	for _, want := range []string{"Symbols Nerd Font Mono", "Nerd Font Mono", "Nerd Font"} {
		for _, f := range families {
			if strings.Contains(f, want) {
				return f
			}
		}
	}
	return ""
}

// defaultShell is the shell a terminal runs when the settings name none.
func defaultShell() string {
	if runtime.GOOS == "windows" {
		return "PowerShell"
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// terminalView is the pane: a line of its own, and the terminal.
func (a *App) terminalView(c *ui.Context) {
	p := &a.terminal
	t := c.Theme()
	ui.Column(c).Fill().Background(a.look.sidebar).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(3, 8, 3, 12).Children(func() {
			ui.Icon(c, iconTerminal).FontSize(fs(13)).TextColor(t.TextMuted)
			title := tilde(a.repo.Dir)
			if p.term != nil {
				if dir := p.term.Dir(); dir != "" {
					title = tilde(dir)
				}
			}
			ui.Text(c, title).FontSize(fs(11)).TextColor(t.TextMuted).Basis(0).Grow(1).Shrink(1).SingleLine()
			grow, label := iconMaximize, locales.TerminalMaximize()
			if p.max {
				grow, label = iconRestore, locales.TerminalRestore()
			}
			if paneButton(c, grow, label, t.TextMuted) {
				a.later(a.maximizeTerminal)
			}
			if closeButton(c, locales.TerminalHide(), t.TextMuted) {
				a.later(a.toggleTerminal)
			}
		})
		if p.term == nil {
			// No shell: why.
			ui.Column(c).Grow(1).FillWidth().Center().Padding(16).Children(func() {
				ui.Text(c, locales.TerminalFailed(fmt.Sprint(p.err))).TextColor(t.Danger).Selectable()
			})
			return
		}
		// In the theme's colors and the font of code, as they change.
		set := a.Settings
		if look := fmt.Sprint(a.look.name, "|", a.look.stamp, "|", a.look.text, "|", set.TerminalFont, "|", set.TerminalFontSize); look != p.look && a.theme != nil {
			p.look = look
			th := terminalTheme(a.theme)
			p.term.SetTheme(th, th)
			p.term.SetFont(a.terminalFont())
		}
		view := terminal.View(c, p.term).Grow(1).FillWidth().Label(locales.TerminalButton())
		if p.focus {
			p.focus = false
			view.Focus()
		}
		p.focused = view.Focused()
	})
}

// words splits a command into its program and arguments at spaces, but
// for those in single or double quotes, which hold an argument together.
func words(line string) []string {
	var out []string
	var word strings.Builder
	var quote rune
	had := false // a word is begun, if only by quotes around nothing
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == 39 || r == 34:
			quote, had = r, true
		case r == 32 || r == 9:
			if had {
				out = append(out, word.String())
				word.Reset()
				had = false
			}
		default:
			word.WriteRune(r)
			had = true
		}
	}
	if had {
		out = append(out, word.String())
	}
	return out
}
