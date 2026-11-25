package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// maxRecent is how many repositories opened before are remembered.
const maxRecent = 12

// A Shell is the window: its repositories, each in a tab, and what they
// share, the settings and the themes. Without a repository it shows
// where to open one.
type Shell struct {
	// Go and Post are those of the tabs: see App.
	Go   func(func())
	Post func(func())

	// Settings are the user's choices, with the repositories open and
	// those opened before; OnSettings is called to keep them.
	Settings   settings.Settings
	OnSettings func(settings.Settings)
	SetLocale  func(tag string)
	Themes     []theme.Theme

	// PickFolder asks the user for a directory, "" when none is chosen.
	// It is called on the UI thread.
	PickFolder func() string
	// OnTitle is called with the name of the repository shown, "" for none.
	OnTitle func(name string)

	tabs    []*App
	active  int
	home    *App   // themes the window while it has no repository
	problem string // why the last repository could not be opened
	pending []func()
	ticks   int
	// Now is the time, which tests set.
	Now    func() time.Time
	title  string
	titled bool
}

// NewShell returns a window without a repository.
func NewShell() *Shell {
	s := &Shell{Themes: theme.Builtin(), Go: func(f func()) { f() }, Post: func(f func()) { f() }, Now: time.Now}
	s.home = &App{}
	return s
}

// Tabs returns the repositories open, and which is shown.
func (s *Shell) Tabs() (tabs []*App, active int) { return s.tabs, s.active }

// Dir is the directory of a tab's repository.
func (a *App) Dir() string { return a.repo.Dir }

// Open shows the repository a directory is in, in a tab of its own, or
// the tab it already has.
func (s *Shell) Open(dir string) error {
	repo, err := git.Open(dir)
	if err != nil {
		return err
	}
	for i, tab := range s.tabs {
		if tab.repo.Dir == repo.Dir {
			s.show(i)
			return nil
		}
	}
	a := New(repo)
	a.Go, a.Post, a.Themes, a.SetLocale = s.Go, s.Post, s.Themes, s.SetLocale
	a.Settings = s.Settings
	a.OnSettings = func(set settings.Settings) {
		s.Settings = set
		s.keep()
	}
	a.fetched = s.Now() // the first fetch comes after the time between two
	a.Load()
	s.tabs = append(s.tabs, a)
	s.show(len(s.tabs) - 1)
	s.remember()
	return nil
}

// open opens a directory from the window, which says what goes wrong.
func (s *Shell) open(dir string) {
	s.problem = ""
	if dir == "" {
		return
	}
	if err := s.Open(dir); err != nil {
		s.problem = locales.OpenNotARepository(dir)
	}
}

// pick asks for a directory and opens it.
func (s *Shell) pick() {
	if s.PickFolder != nil {
		s.open(s.PickFolder())
	}
}

func (s *Shell) show(i int) {
	if i < 0 || i >= len(s.tabs) {
		return
	}
	s.active = i
	s.tabs[i].Refresh()
	s.remember()
}

// Close closes a tab.
func (s *Shell) Close(i int) {
	if i < 0 || i >= len(s.tabs) {
		return
	}
	s.tabs = slices.Delete(s.tabs, i, i+1)
	if s.active > i || s.active >= len(s.tabs) {
		s.active = max(0, s.active-1)
	}
	s.remember()
}

// remember keeps the repositories open, to open them again the next
// time, and those opened before, the last first.
func (s *Shell) remember() {
	set := &s.Settings
	set.Tabs, set.ActiveTab = nil, s.active
	for _, tab := range s.tabs {
		set.Tabs = append(set.Tabs, tab.repo.Dir)
	}
	if len(s.tabs) > 0 {
		dir := s.tabs[s.active].repo.Dir
		set.Recent = slices.DeleteFunc(slices.Clone(set.Recent), func(d string) bool { return d == dir })
		set.Recent = slices.Insert(set.Recent, 0, dir)
		set.Recent = set.Recent[:min(len(set.Recent), maxRecent)]
	}
	s.keep()
}

func (s *Shell) keep() {
	if s.OnSettings != nil {
		s.OnSettings(s.Settings)
	}
}

// Restore opens the repositories that were open the last time, leaving
// out those that are gone.
func (s *Shell) Restore() {
	dirs, active := slices.Clone(s.Settings.Tabs), s.Settings.ActiveTab
	for _, dir := range dirs {
		s.Open(dir)
	}
	if active < len(s.tabs) {
		s.show(active)
	}
}

// Tick looks for what changed outside the app: often in the repository
// shown, now and then in the others, whose tabs tell of changes not
// committed. The window calls it every couple of seconds while it has
// the focus, and when it gets it.
func (s *Shell) Tick() {
	s.ticks++
	now, every := s.Now(), s.Settings.FetchEvery()
	for i, tab := range s.tabs {
		if every > 0 && now.Sub(tab.fetched) >= every {
			// The remotes, of every repository open, each in its time.
			tab.fetched = now
			tab.fetchQuietly()
			continue
		}
		if i == s.active || s.ticks%10 == 0 {
			tab.Refresh()
		}
	}
}

// tabMenu is the menu of a tab.
func (s *Shell) tabMenu(m *ui.Menu, c *ui.Context, i int) {
	dir := s.tabs[i].repo.Dir
	if m.Item(locales.TabCloseThis()).Chosen() {
		s.later(func() { s.Close(i) })
	}
	if m.Item(locales.TabCloseOthers()).Disabled(len(s.tabs) < 2).Chosen() {
		s.later(func() {
			s.tabs, s.active = []*App{s.tabs[i]}, 0
			s.remember()
		})
	}
	m.Separator()
	if m.Item(locales.TabCopyPath()).Chosen() {
		c.WriteClipboard(dir)
	}
}

func (s *Shell) later(fn func()) { s.pending = append(s.pending, fn) }

// View builds the window.
func (s *Shell) View(c *ui.Context) {
	var tab *App
	if len(s.tabs) > 0 {
		tab = s.tabs[s.active]
	}
	themed := s.home
	if tab != nil {
		themed = tab
	}
	themed.Themes, themed.Settings = s.Themes, s.Settings
	themed.useTheme(c)

	if c.Shortcut(ui.Cmd, ui.KeyO) {
		s.later(s.pick)
	}
	if tab != nil && c.Shortcut(ui.Cmd, ui.KeyW) {
		active := s.active
		s.later(func() { s.Close(active) })
	}
	if len(s.tabs) > 1 && c.Shortcut(ui.Ctrl, ui.KeyTab) {
		next := (s.active + 1) % len(s.tabs)
		s.later(func() { s.show(next) })
	}

	ui.Column(c).Fill().Children(func() {
		if tab == nil {
			s.welcome(c)
			return
		}
		s.tabBar(c)
		ui.Column(c.Key(tab.repo.Dir)).Grow(1).FillWidth().Children(func() { tab.body(c) })
	})

	name := ""
	if tab != nil {
		name = filepath.Base(tab.repo.Dir)
	}
	if s.OnTitle != nil && (!s.titled || name != s.title) {
		s.title, s.titled = name, true
		s.OnTitle(name)
	}
	for len(s.pending) > 0 {
		fn := s.pending[0]
		s.pending = s.pending[1:]
		fn()
	}
}

// openMenu is the menu that opens a repository: one to choose, or one
// opened before.
func (s *Shell) openMenu(m *ui.Menu) {
	if m.Item(locales.OpenRepository()).Chosen() {
		s.later(s.pick)
	}
	open := map[string]bool{}
	for _, tab := range s.tabs {
		open[tab.repo.Dir] = true
	}
	first := true
	for _, dir := range s.Settings.Recent {
		if open[dir] {
			continue
		}
		if first {
			m.Separator()
			first = false
		}
		if m.Item(dir).Chosen() {
			s.later(func() { s.open(dir) })
		}
	}
}

// tabBar is the row of the repositories open, over the one shown.
func (s *Shell) tabBar(c *ui.Context) {
	t := c.Theme()
	bar := s.tabs[s.active].look.sidebar
	ui.Row(c).FillWidth().AlignItems(ui.End).Padding(6, 8, 0, 8).Gap(2).Background(bar).Children(func() {
		for i, tab := range s.tabs {
			active := i == s.active
			name := filepath.Base(tab.repo.Dir)
			pill := ui.Row(c.Key(tab.repo.Dir)).AlignItems(ui.Center).Gap(6).Padding(5, 6, 5, 12).
				Radius(6).Shrink(1).Tooltip(tab.repo.Dir).Cursor(ui.CursorPointer)
			switch {
			case active:
				pill.Background(t.Background)
			case pill.Hovered():
				pill.Background(theme.Mix(bar, t.Text, 0.08))
			}
			pill.Children(func() {
				// A paw print where changes are not committed.
				ui.Box(c).Size(fs(9), fs(9)).Draw(func(p *ui.Painter, b ui.Rect) {
					if tab.wip {
						drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, t.Warning)
					}
				})
				label := ui.Text(c, name).MaxLines(1).Shrink(1)
				if active {
					label.Bold()
				} else {
					label.TextColor(t.TextMuted)
				}
				// What the last fetch found on the remote, or that it failed.
				switch n := tab.behind(); {
				case tab.fetchFailed:
					ui.Text(c, "!").FontSize(fs(11)).Bold().TextColor(t.Danger).Tooltip(locales.TabFetchFailed())
				case n > 0:
					ui.Text(c, "↓"+strconv.Itoa(n)).FontSize(fs(11)).SingleLine().TextColor(tab.pullColor(t))
				}
				if ui.Button(c, "×").Label(locales.TabClose(name)).Padding(0, 5).Clicked() {
					s.later(func() { s.Close(i) })
				}
			})
			if pill.Clicked() && !active {
				s.later(func() { s.show(i) })
			}
			pill.ContextMenu(func(m *ui.Menu) { s.tabMenu(m, c, i) })
		}
		ui.Button(c, "+").Label(locales.OpenRepository()).Padding(2, 9).PopoverMenuButton(s.openMenu)
	})
}

// welcome is the window without a repository: where to open one.
func (s *Shell) welcome(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(14).Padding(24).Children(func() {
		ui.Box(c).Size(fs(56), fs(56)).Draw(func(p *ui.Painter, b ui.Rect) {
			drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, t.Accent)
		})
		ui.Text(c, "Catree").FontSize(fs(22)).Bold()
		if ui.PrimaryButton(c, locales.OpenRepository()).Clicked() {
			s.later(s.pick)
		}
		if s.problem != "" {
			ui.Text(c, s.problem).TextColor(t.Danger).MaxWidth(fs(520))
		}
		if len(s.Settings.Recent) > 0 {
			ui.Column(c).Gap(2).Width(fs(520)).Padding(10, 0, 0, 0).Children(func() {
				ui.Text(c, locales.OpenRecent()).FontSize(fs(11)).Bold().TextColor(t.TextMuted).Padding(0, 8, 4, 8)
				for _, dir := range s.Settings.Recent {
					row := ui.Row(c.Key(dir)).Gap(10).AlignItems(ui.Center).Padding(6, 8).Radius(6).FillWidth().Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(theme.Mix(t.Background, t.Text, 0.08))
					}
					row.Children(func() {
						ui.Text(c, filepath.Base(dir)).Bold().MaxLines(1)
						ui.Text(c, filepath.Dir(dir)).TextColor(t.TextMuted).MaxLines(1).Shrink(1)
					})
					if row.Clicked() {
						s.later(func() { s.open(dir) })
					}
				}
			})
		}
	})
}
