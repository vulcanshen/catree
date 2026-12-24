package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A Command is something the window does, found by its name in the
// palette.
type Command struct {
	Name   string
	Detail string // what it does, or its shortcut, said after its name
	Do     func()
	// English is its name in English, when Name is in another language:
	// it shows beside it, and is found by it too.
	English string
}

// inEnglish gives commands their names in English: those of same, which
// are the same commands, built in English.
func inEnglish(cmds, same []Command) []Command {
	for i := range cmds {
		if en := same[i].Name; en != cmds[i].Name {
			cmds[i].English = en
		}
	}
	return cmds
}

// A palette lists the commands that have what is typed, to run one
// without leaving the keyboard.
type palette struct {
	open  bool
	query string
	row   int  // the command Enter runs
	moved bool // by the keys, in this frame: it scrolls into view
}

// maxCommands is how many commands the palette shows of those found.
const maxCommands = 60

func (a *App) openPalette() { a.palette = palette{open: true} }

// commands are those of the repository as it is, then those of the
// window around it.
func (a *App) commands() []Command {
	cmds := inEnglish(a.commandsIn(locales.In(i18n.Locale())), a.commandsIn(locales.In("")))
	if a.Commands != nil {
		cmds = append(cmds, a.Commands()...)
	}
	return cmds
}

// commandsIn are the commands of the repository, said in a language.
func (a *App) commandsIn(m locales.Messages) []Command {
	var cmds []Command
	add := func(name, detail string, do func()) { cmds = append(cmds, Command{Name: name, Detail: detail, Do: do}) }
	free := !a.busy && a.doing.Kind == ""
	if !a.busy {
		add(m.FetchButton(), m.FetchTooltip(), a.fetch)
		add(m.PullButton(), m.PullTooltip(), a.pull)
		add(m.PushButton(), m.PushTooltip(), a.push)
	}
	add(m.TerminalButton(), "⌃`", a.toggleTerminal)
	add(m.CmdTerminalMaximize(), "⌃⇧`", a.maximizeTerminal)
	if a.wip {
		add(m.CmdShowChanges(), "", func() {
			a.closeDiff()
			a.choose(0)
			a.scrollTo(0, ui.Start)
			a.showDetail()
		})
		if free {
			add(m.StashButton(), m.StashTooltip(), a.askStash)
		}
	}
	if last := a.lastStash(); last != "" && !a.busy {
		add(m.PopButton(), m.PopTooltip(), func() { a.popStash(last) })
	}
	if a.ops != nil && free {
		if last := a.ops.Last(); last != nil {
			add(m.UndoTooltip(describeIn(m, last)), "⌘Z", a.Undo)
		}
		if next := a.ops.Next(); next != nil {
			add(m.RedoTooltip(describeIn(m, next)), "⇧⌘Z", a.Redo)
		}
	}
	add(m.SearchPlaceholder(), "⌘F", func() {
		a.closeDiff()
		a.search.focus = true
	})
	if head := a.head; head != "" && free {
		add(m.CmdNewBranch(), "", func() { a.askNewBranch(head) })
	}
	if a.all {
		add(m.CmdGraphCurrent(), "", func() { a.setAll(false) })
	} else {
		add(m.CmdGraphAll(), "", func() { a.setAll(true) })
	}
	add(m.SettingsButton(), "⌘,", func() { a.settingsUI = true })

	for _, ref := range a.refs {
		if !free || ref.Head {
			continue
		}
		switch name := ref.Name; ref.Kind {
		case git.Branch:
			add(m.MenuCheckout(name), "", func() { a.checkout(name) })
		case git.Remote:
			add(m.MenuCheckout(name), "", func() { a.checkoutRemote(name) })
		}
	}
	for _, ref := range a.refs {
		if ref.Kind != git.Stash {
			add(m.CmdGoTo(ref.Name), "", func() { a.reveal(ref.Hash) })
		}
	}
	system := m.SettingsThemeSystem()
	for _, name := range append([]string{""}, themeNames(a.Themes)...) {
		if name == a.Settings.Theme {
			continue
		}
		shown := name
		if name == "" {
			shown = system
		}
		add(m.CmdTheme(shown), "", func() {
			a.Settings.Theme = name
			if a.OnSettings != nil {
				a.OnSettings(a.Settings)
			}
		})
	}
	return cmds
}

func themeNames(themes []theme.Theme) []string {
	names := make([]string, len(themes))
	for i, th := range themes {
		names[i] = th.Name
	}
	return names
}

// commitCommands are the commits whose hash starts with what is typed,
// when it can be the start of one: a few, to go to.
func (a *App) commitCommands(query string) []Command {
	if len(query) < 2 || strings.Trim(query, "0123456789abcdef") != "" {
		return nil
	}
	var cmds []Command
	for i := range a.commits {
		if cm := &a.commits[i]; strings.HasPrefix(cm.Hash, query) {
			cmds = append(cmds, Command{Name: locales.CmdGoTo(cm.Hash[:max(7, len(query))]), Detail: cm.Subject, Do: func() { a.reveal(cm.Hash) }})
			if len(cmds) == 5 {
				break
			}
		}
	}
	return cmds
}

// rank returns the commands that have the words, the nearest first: the
// words whole in the name, at the start of a word, then inside one, the
// sooner the better, then their letters in order, then the words in the
// detail; as near, in the order they came. The name in English counts as
// the name does. The words are in lower case; without any, all the
// commands as they are.
func rank(cmds []Command, query string) []Command {
	if query == "" {
		return cmds
	}
	type scored struct {
		cmd   Command
		score int
	}
	var found []scored
	for _, cmd := range cmds {
		score := max(nearness(cmd.Name, query), nearness(cmd.English, query))
		if score < 0 && strings.Contains(strings.ToLower(cmd.Detail), query) {
			score = 1000
		}
		if score >= 0 {
			found = append(found, scored{cmd, score})
		}
	}
	slices.SortStableFunc(found, func(x, y scored) int { return y.score - x.score })
	out := make([]Command, len(found))
	for i, f := range found {
		out[i] = f.cmd
	}
	return out
}

// nearness is how near a name is to the words, or -1 without them.
func nearness(name, query string) int {
	name = strings.ToLower(name)
	if at := strings.Index(name, query); at >= 0 {
		if at == 0 || name[at-1] == ' ' || name[at-1] == '/' {
			return 3500
		}
		return 3000 - at
	}
	if span, ok := scattered(name, query); ok {
		return 2000 - span
	}
	return -1
}

// scattered reports whether text has the letters of query in order, and
// over how many of its own.
func scattered(text, query string) (span int, ok bool) {
	first, at := -1, 0
	for _, want := range query {
		i := strings.IndexRune(text[at:], want)
		if i < 0 {
			return 0, false
		}
		if first < 0 {
			first = at + i
		}
		at += i + len(string(want))
	}
	return at - first, true
}

// paletteView is the palette, which Cmd+P opens.
func (a *App) paletteView(c *ui.Context) {
	p := &a.palette
	if c.Shortcut(ui.Cmd, ui.KeyP) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) {
		a.openPalette()
	}
	ui.Modal(c, &p.open, func() {
		t := c.Theme()
		query := strings.ToLower(strings.TrimSpace(p.query))
		// The commits of a hash come first once it is long enough to
		// be meant as one, and last while it may as well be a word.
		cmds, commits := rank(a.commands(), query), a.commitCommands(query)
		if len(query) >= 4 {
			cmds = append(commits, cmds...)
		} else {
			cmds = append(cmds, commits...)
		}
		cmds = cmds[:min(len(cmds), maxCommands)]
		run := func(cmd Command) {
			p.open = false
			a.later(cmd.Do)
		}
		ui.Column(c).Gap(8).Width(fs(560)).Children(func() {
			field := ui.TextInput(c.Key("palette"), &p.query).Placeholder(locales.PalettePlaceholder()).
				Label(locales.PaletteButton()).AutoFocus().FillWidth()
			switch {
			case field.Changed():
				p.row = 0
			case field.Shortcut(0, ui.KeyDown):
				p.row, p.moved = max(min(p.row+1, len(cmds)-1), 0), true
			case field.Shortcut(0, ui.KeyUp):
				p.row, p.moved = max(p.row-1, 0), true
			case field.Submitted() && p.row >= 0 && p.row < len(cmds):
				run(cmds[p.row])
			}
			// As high with few commands as with many: it stays in its place.
			if len(cmds) == 0 {
				ui.Column(c).Height(fs(340)).FillWidth().Children(func() {
					ui.Text(c, locales.PaletteNone()).TextColor(t.TextMuted).Padding(8, 4)
				})
				return
			}
			ui.Scroll(c).Height(fs(340)).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					for i, cmd := range cmds {
						row := ui.Row(c.Key(i)).Role(ui.RoleButton).Label(cmd.Name).Padding(6, 10).Gap(12).Radius(6).
							AlignItems(ui.Center).FillWidth().Cursor(ui.CursorPointer)
						switch {
						case i == p.row:
							row.Background(theme.Mix(t.Background, t.Text, 0.14))
							if p.moved {
								row.ScrollIntoView()
							}
						case row.Hovered():
							row.Background(theme.Mix(t.Background, t.Text, 0.07))
						}
						row.Children(func() {
							ui.Text(c, cmd.Name).Shrink(0).MaxLines(1)
							if cmd.English != "" {
								ui.Text(c, cmd.English).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0).MaxLines(1)
							}
							ui.Text(c, cmd.Detail).FontSize(fs(12)).TextColor(t.TextMuted).Grow(1).Shrink(1).MaxLines(1).
								TextAlign(ui.End)
						})
						if row.Clicked() {
							run(cmd)
						}
					}
				})
			})
			p.moved = false
		})
	})
}
