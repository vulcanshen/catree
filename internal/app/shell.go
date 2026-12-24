package app

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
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
	// ThemesDir is where the user's themes are kept; PickTheme asks for
	// the file of one to read and SaveTheme for one to write, of a name
	// offered, "" when none is chosen. They are called on the UI thread.
	ThemesDir string
	PickTheme func() string
	SaveTheme func(name string) string

	// PickFolder asks the user for a directory, "" when none is chosen.
	// It is called on the UI thread.
	PickFolder func() string
	// Watch, when set, watches the files of a directory: it calls changed
	// after some did, with true, and once with false if the watch ends by
	// itself. It returns what stops the watch, nil if it could not start.
	Watch func(dir string, changed func(still bool)) (stop func())
	// Pictures finds the pictures of authors, for all the repositories,
	// and Accounts are the user's on their hosts.
	Pictures Pictures
	Accounts Accounts
	// AI is how a model is asked, for all the tabs.
	AI AI
	// OpenURL opens a page in the user's browser.
	OpenURL func(address string)
	// Log keeps what failed, for all the tabs; SaveLog asks for the file
	// to write it to, of a name offered, "" when none is chosen, and
	// About says what the app runs on, a line a fact, over what is
	// written there. They are called on the UI thread.
	Log     *applog.Log
	SaveLog func(name string) string
	About   func() []string
	// Version is the version of the app, and FromSource whether it runs
	// from its sources, not packaged.
	Version    string
	FromSource bool
	// Updates is what is known of the versions published.
	Updates Updates
	// OnTitle is called with the name of the repository shown, "" for none.
	OnTitle func(name string)

	tabs    []*App
	active  int
	home    *App   // themes the window while it has no repository
	problem string // why the last repository could not be opened
	cloning cloning
	pending []func()
	ticks   int
	// The tab the pointer drags along the bar, how far since it last
	// changed places, and how wide the tabs were, to tell when it passed
	// the middle of the next.
	dragged *App
	dragX   float32
	widths  map[*App]float32
	// The tabs on their way to their places: one let go, and those that
	// made room for the one dragged.
	slides map[*App]slide
	now    time.Time // of the frame being built
	// Now is the time, which tests set.
	Now    func() time.Time
	title  string
	titled bool
	// The settings were open without a repository at the last frame.
	homeSettings bool
	// The hosts git may be let in at, as the UI thread last had them: git
	// asks off it.
	credMu    sync.Mutex
	credHosts []credHost
}

// NewShell returns a window without a repository.
func NewShell() *Shell {
	s := &Shell{Themes: theme.Builtin(), Go: func(f func()) { f() }, Post: func(f func()) { f() }, Now: time.Now}
	s.home = &App{logRow: -1}
	s.Updates.Check = func() { s.checkUpdates(true) }
	return s
}

// Tabs returns the repositories open, and which is shown.
func (s *Shell) Tabs() (tabs []*App, active int) { return s.tabs, s.active }

// Dir is the directory of a tab's repository.
func (a *App) Dir() string { return a.repo.Dir }

// Open shows the repository a directory is in, in a tab of its own, or
// the tab it already has.
// OpenFrom opens the repositories the app was started again with while
// it ran, named from the directory it was started in: the last is the
// one shown. What is no repository is passed over.
func (s *Shell) OpenFrom(args []string, dir string) {
	for _, arg := range args {
		if !filepath.IsAbs(arg) {
			arg = filepath.Join(dir, arg)
		}
		if err := s.Open(arg); err != nil {
			log.Print(err)
		}
	}
}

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
	repo.Auth = s.creds
	a := New(repo)
	a.Go, a.Post, a.Themes, a.SetLocale = s.Go, s.Post, s.Themes, s.SetLocale
	a.Settings = s.Settings
	a.OnSettings = s.set
	a.Latest = func() settings.Settings { return s.Settings }
	// Git is let in at the host of the repository from when it is known,
	// not from the next time the window is built: what is fetched as it
	// opens asks before.
	a.Hosted = s.keepCredHosts
	a.Pictures, a.Accounts, a.AI = &s.Pictures, &s.Accounts, &s.AI
	a.Version, a.FromSource, a.Updates = s.Version, s.FromSource, &s.Updates
	a.Log, a.SaveLog, a.About = s.Log, s.SaveLog, s.About
	a.OpenURL = func(address string) {
		if s.OpenURL != nil {
			s.OpenURL(address)
		}
	}
	a.OpenDir = func(dir string) { s.later(func() { s.open(dir) }) }
	if s.PickFolder != nil {
		a.PickFolder = func() string { return s.PickFolder() }
	}
	a.Commands = s.commands
	// Never fetched: the first fetch comes with the first tick, so that
	// what shows of the remotes is not old from the start, and a remote
	// that cannot be reached is told at once.
	if s.Watch != nil {
		// Its files, and what git keeps of it elsewhere: a linked worktree
		// has its branches with the repository it was added to.
		var stops []func()
		stop := func() {
			for _, stop := range stops {
				if stop != nil {
					stop()
				}
			}
		}
		for i, dir := range append([]string{repo.Dir}, repo.Outside()...) {
			one := s.Watch(dir, func(still bool) {
				if !still {
					// It ended by itself: the others are stopped, and the
					// ticks look instead.
					if a.unwatch != nil {
						stops[i] = nil
						a.unwatch()
						a.unwatch = nil
					}
					return
				}
				a.Refresh()
			})
			if one == nil {
				stop()
				stops = nil
				break
			}
			stops = append(stops, one)
		}
		if len(stops) > 0 {
			a.unwatch = stop
		}
	}
	a.Load()
	s.tabs = append(s.tabs, a)
	s.show(len(s.tabs) - 1)
	s.remember()
	s.keepCredHosts()
	return nil
}

// open opens a directory from the window, which says what goes wrong.
func (s *Shell) open(dir string) {
	s.problem = ""
	if dir == "" {
		return
	}
	if err := s.Open(dir); err != nil {
		s.problem = locales.OpenNotARepository(tilde(dir))
	}
}

// make asks for a directory and makes a repository of it, then opens it;
// one that is a repository already is opened as it is.
func (s *Shell) make() {
	if s.PickFolder == nil {
		return
	}
	dir := s.PickFolder()
	if dir == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if err := git.Init(dir); err != nil {
			s.problem = err.Error()
			return
		}
	}
	s.open(dir)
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
	s.tabs[i].Close()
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

// set takes the settings as a dialog changed them.
func (s *Shell) set(set settings.Settings) {
	s.Settings = set
	s.keep()
}

// Zoom makes the text the next larger of the sizes offered, or the next
// smaller, from the size it has: the system's when none is set. At the
// largest or the smallest it stays. The items of the menu bar do it, with
// Cmd and = or -: the menu takes those keys before the window has them.
func (s *Shell) Zoom(larger bool) {
	shown := s.home
	if len(s.tabs) > 0 {
		shown = s.tabs[s.active]
	}
	now := s.Settings.FontSize
	if now == 0 && shown != nil && shown.look.ui != nil {
		now = shown.look.ui.FontSize
	}
	var to float32
	for _, size := range fontSizes {
		if larger && size > now {
			to = size
			break
		}
		if !larger && size < now {
			to = size
		}
	}
	if now == 0 || to == 0 {
		return
	}
	s.Settings.FontSize = to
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

// Tick looks for what changed outside the app, and the window calls it
// every couple of seconds. A repository whose files are watched is read
// when they change, so a tick reads it only if a change came while it
// was busy, and once in a long while lest the watch missed one. The
// others it reads often if shown, now and then if not: their tabs tell
// of changes not committed.
func (s *Shell) Tick() {
	s.ticks++
	s.updatesDue()
	now, every := s.Now(), s.Settings.FetchEvery()
	for i, tab := range s.tabs {
		if every > 0 && now.Sub(tab.fetched) >= every {
			// The remotes, of every repository open, each in its time.
			tab.fetched = now
			tab.fetchQuietly()
			continue
		}
		every := 10
		switch {
		case tab.stale || (tab.unwatch == nil && i == s.active):
			every = 1
		case tab.unwatch != nil:
			every = 30
		}
		if s.ticks%every == 0 {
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
	if unlessItem(m.Item(locales.TabCloseOthers()), why(len(s.tabs) < 2, locales.OffOnlyTab())).Chosen() {
		s.later(func() {
			// Closed as one closed alone is: its terminal, the watch of
			// its files and the git that waits with its commits end.
			for j, tab := range s.tabs {
				if j != i {
					tab.Close()
				}
			}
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

// commands are those of the window, for the palette of its repositories:
// to open a repository, one opened before too, and to go to another tab.
func (s *Shell) commands() []Command {
	return inEnglish(s.commandsIn(locales.In(i18n.Locale())), s.commandsIn(locales.In("")))
}

func (s *Shell) commandsIn(m locales.Messages) []Command {
	cmds := []Command{
		{Name: m.OpenRepository(), Detail: "⌘O", Do: func() { s.later(s.pick) }},
		{Name: m.CloneRepository(), Detail: "⇧⌘O", Do: func() { s.later(s.AskClone) }},
		{Name: m.NewRepository(), Do: func() { s.later(s.make) }},
		{Name: m.MenuCloseTab(), Detail: "⌘W", Do: func() { s.later(func() { s.Close(s.active) }) }},
	}
	open := map[string]bool{}
	for i, tab := range s.tabs {
		dir := tab.repo.Dir
		open[dir] = true
		if i != s.active {
			cmds = append(cmds, Command{Name: m.CmdSwitchTab(filepath.Base(dir)), Detail: tilde(dir), Do: func() { s.later(func() { s.show(i) }) }})
		}
	}
	for _, dir := range s.Settings.Recent {
		if !open[dir] {
			cmds = append(cmds, Command{Name: m.CmdOpenRecent(filepath.Base(dir)), Detail: tilde(dir), Do: func() { s.later(func() { s.open(dir) }) }})
		}
	}
	return cmds
}

// Pick asks for a directory and opens it: the menu's Open.
func (s *Shell) Pick() { s.pick() }

// CloseActive closes the tab shown, and reports whether there was one:
// with none, the menu's Close closes the window.
func (s *Shell) CloseActive() bool {
	if len(s.tabs) == 0 {
		return false
	}
	s.Close(s.active)
	return true
}

// Next shows the tab after the one shown, or before it for -1, round
// the ends.
func (s *Shell) Next(by int) {
	if n := len(s.tabs); n > 1 {
		s.show(((s.active+by)%n + n) % n)
	}
}

// tilde writes a path with ~ for the user's home, as shells show it.
func tilde(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || rest[0] == filepath.Separator) {
			return "~" + rest
		}
	}
	return path
}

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
	themed.ThemesDir, themed.PickFile, themed.SaveFile = s.ThemesDir, s.PickTheme, s.SaveTheme
	themed.OnThemes = func(themes []theme.Theme) { s.Themes = themes }
	themed.Version, themed.FromSource, themed.Updates = s.Version, s.FromSource, &s.Updates
	themed.useTheme(c)
	// The key of + is that of =, with Shift: the menu has the one without.
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual) {
		s.Zoom(true)
	}

	ui.Column(c).Fill().Children(func() {
		s.tabBar(c, themed)
		if s.problem != "" {
			s.problemBar(c)
		}
		if tab == nil {
			s.welcome(c)
			// The settings are there without a repository too.
			s.home.OnSettings, s.home.SetLocale, s.home.Accounts, s.home.AI = s.set, s.SetLocale, &s.Accounts, &s.AI
			s.home.Latest = func() settings.Settings { return s.Settings }
			s.home.Version, s.home.FromSource, s.home.OpenURL = s.Version, s.FromSource, s.OpenURL
			s.home.Updates = &s.Updates
			s.home.Log, s.home.SaveLog, s.home.About = s.Log, s.SaveLog, s.About
			// Who the user's own configuration has commits by is read as
			// the settings open: no repository is there to have read it.
			if open := s.home.settingsUI; open != s.homeSettings {
				s.homeSettings = open
				if open {
					s.home.Go, s.home.Post = s.Go, s.Post
					s.home.identityChanged(func() error { return nil })
				}
			}
			s.home.settingsView(c)
			s.home.identityAskView(c) // over the preferences, which ask it
			s.home.logClearView(c)    // over the preferences as well
			// What the preferences put off is done here as well: asking
			// for updates, and copying a theme.
			s.home.runPending()
			return
		}
		ui.Column(c.Key(tab.repo.Dir)).Grow(1).FillWidth().Children(func() { tab.body(c) })
	})

	s.cloneView(c, themed)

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
	s.keepCredHosts()
}

// problemBar says why the last repository could not be opened, until it
// is dismissed or another is opened.
func (s *Shell) problemBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(6, 12).Background(theme.Mix(t.Background, t.Danger, 0.16)).Children(func() {
		ui.Text(c, s.problem).TextColor(t.Danger).Shrink(1).MaxLines(2)
		if ui.Button(c, locales.ProblemDismiss()).Clicked() {
			s.later(func() { s.problem = "" })
		}
	})
}

// openMenu is the menu that opens a repository: one to choose, or one
// opened before, by its name, with where it is.
func (s *Shell) openMenu(m *ui.Menu) {
	if m.Item(locales.OpenRepository()).Chosen() {
		s.later(s.pick)
	}
	if m.Item(locales.CloneRepository()).Chosen() {
		s.later(s.AskClone)
	}
	if m.Item(locales.NewRepository()).Chosen() {
		s.later(s.make)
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
		if m.Item(filepath.Base(dir)).Trailing(tilde(filepath.Dir(dir))).Chosen() {
			s.later(func() { s.open(dir) })
		}
	}
}

// closeButton is the × of a tab, drawn so that it sits in the middle of
// its square whatever the font.
func closeButton(c *ui.Context, label string, color ui.Color) bool {
	t := c.Theme()
	size := fs(18)
	btn := ui.Box(c).Role(ui.RoleButton).Label(label).Size(size, size).Shrink(0).Radius(4).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(theme.Mix(t.Background, t.Text, 0.16))
	}
	btn.Draw(func(p *ui.Painter, b ui.Rect) {
		// Painter.Line draws no slanted line: a path does.
		cx, cy, r := b.X+b.W/2, b.Y+b.H/2, b.W*0.2
		var cross ui.Path
		cross.MoveTo(cx-r, cy-r).LineTo(cx+r, cy+r).MoveTo(cx-r, cy+r).LineTo(cx+r, cy-r)
		p.StrokePath(&cross, fs(1.4), color)
	})
	return btn.Clicked()
}

// A slide is something on its way to its place, from so far off it.
type slide struct {
	from  float32
	since time.Time
}

const slideTime = 180 * time.Millisecond

// at is how far off its place it is now, and whether it is still moving.
func (sl slide) at(now time.Time) (float32, bool) {
	k := float32(now.Sub(sl.since)) / float32(slideTime)
	if k >= 1 || k < 0 {
		return 0, false
	}
	k = 1 - k
	return sl.from * k * k * k, true // fast, then gently
}

// slideTab starts a tab from so far off its place.
func (s *Shell) slideTab(tab *App, from float32, now time.Time) {
	if s.slides == nil {
		s.slides = map[*App]slide{}
	}
	s.slides[tab] = slide{from, now}
}

// dragTab moves a tab along the bar with the pointer that presses it:
// past the middle of the tab beside it, the two change places. It reports
// whether the tab is being dragged, by dragX from its place. The pill is
// what the pointer holds, in a frame that keeps its place.
func (s *Shell) dragTab(frame, pill ui.Element, i int) bool {
	tab := s.tabs[i]
	if s.widths == nil {
		s.widths = map[*App]float32{}
	}
	s.widths[tab] = frame.Bounds().W
	dx, _, ok := pill.Dragged()
	if !ok {
		if s.dragged == tab && !pill.Pressed() {
			// Let go: it slides to its place from where it was held.
			s.dragged = nil
			s.slideTab(tab, s.dragX, s.now)
		}
		return s.dragged == tab
	}
	if s.dragged != tab {
		s.dragged, s.dragX = tab, 0
	}
	s.dragX += dx
	to := i + 1
	if s.dragX < 0 {
		to = i - 1
	}
	if to < 0 || to >= len(s.tabs) {
		return true
	}
	if w := s.widths[s.tabs[to]]; w > 0 && max(s.dragX, -s.dragX) > w/2 {
		// The other makes room, sliding by the width of this one: with
		// the change of places, after this frame, which is built with the
		// tabs where they were.
		own, other, now := s.widths[tab]+2, s.tabs[to], s.now
		s.later(func() {
			if s.dragX > 0 {
				s.dragX -= w + 2
				s.slideTab(other, own, now)
			} else {
				s.dragX += w + 2
				s.slideTab(other, -own, now)
			}
			s.Move(i, to)
		})
	}
	return true
}

// Move puts the tab at i where the one at to is, which takes its place.
func (s *Shell) Move(i, to int) {
	if i < 0 || to < 0 || i >= len(s.tabs) || to >= len(s.tabs) || i == to {
		return
	}
	shown := s.tabs[s.active]
	s.tabs[i], s.tabs[to] = s.tabs[to], s.tabs[i]
	s.active = slices.Index(s.tabs, shown)
	s.remember()
}

// tabBar is the row of the repositories open, which is the window's
// title bar too: the window is dragged by it, and it keeps clear of the
// window's own buttons.
func (s *Shell) tabBar(c *ui.Context, themed *App) {
	t := c.Theme()
	// Behind the tabs, the darkest of the theme: the tab shown stands out
	// on it, of the color of what is under it.
	bar := themed.look.sidebar
	if themed.theme != nil {
		bar = themed.theme.Color("crust")
	}
	room := c.TitleBar()
	// A line under the tabs, which the frame of the one shown opens: it is
	// of a piece with what is under it.
	edge := theme.Mix(bar, t.Text, 0.22)
	ui.Row(c).FillWidth().MinHeight(max(room.Height, fs(36))).AlignItems(ui.End).
		Padding(6, room.Right+8, 0, room.Left+8).Gap(2).Background(bar).DragWindow().
		Draw(func(p *ui.Painter, b ui.Rect) {
			p.Line(b.X, b.Y+b.H-0.5, b.X+b.W, b.Y+b.H-0.5, 1, edge)
		}).Children(func() {
		for i, tab := range s.tabs {
			active := i == s.active
			name := filepath.Base(tab.repo.Dir)
			// The frame keeps its place in the bar; the pill in it, with
			// the name, is what the pointer drags.
			frame := ui.Row(c.Key(tab.repo.Dir)).Padding(4, 4, 5, 4).Radius(8, 8, 0, 0).Shrink(1).
				BorderWidth(1, 1, 0, 1).BorderColor(ui.RGBA(0, 0, 0, 0))
			if active {
				frame.Background(t.Background).BorderColor(edge)
			}
			var pill ui.Element
			frame.Children(func() {
				pill = ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(3, 4, 3, 8).
					Radius(6).Shrink(1).Tooltip(tilde(tab.repo.Dir)).Cursor(ui.CursorPointer)
				text := t.TextMuted
				if active {
					text = t.Text
				}
				if pill.Hovered() {
					if active {
						pill.Background(theme.Mix(t.Background, t.Text, 0.08))
					} else {
						pill.Background(theme.Mix(bar, t.Text, 0.1))
					}
				}
				s.now = c.Now()
				if sl, ok := s.slides[tab]; ok {
					if x, moving := sl.at(s.now); moving {
						pill.Translate(x, 0)
						c.AnimationFrame()
					} else {
						delete(s.slides, tab)
					}
				}
				if s.dragTab(frame, pill, i) {
					frame.ZIndex(1)
					// Held by the pointer: it goes where the pointer does,
					// over the others.
					pill.Translate(s.dragX, 0).ZIndex(1).Background(theme.Mix(t.Background, t.Text, 0.1)).
						Shadow(0, fs(2), fs(10), 0, ui.RGBA(0, 0, 0, 110))
				}
				pill.Children(func() {
					// A paw print where changes are not committed, and no room
					// kept for one where there are none: a tab is as wide as
					// what it says.
					if tab.wip {
						ui.Box(c).Size(fs(10), fs(10)).Draw(func(p *ui.Painter, b ui.Rect) {
							drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, t.Warning)
						})
					}
					label := ui.Text(c, name).MaxLines(1).Shrink(1).TextColor(text)
					if active {
						label.Bold()
					}
					// What the last fetch found on the remote, or that it failed.
					switch n := tab.behind(); {
					case tab.fetchFailed:
						// Why, under the pointer; a click says it in the tab.
						mark := ui.Text(c, "!").FontSize(fs(11)).Bold().TextColor(t.Danger).Padding(0, 3).Radius(3).
							Role(ui.RoleButton).Label(locales.TabFetchFailed(tab.fetchErr)).Tooltip(locales.TabFetchFailed(tab.fetchErr))
						if mark.Hovered() {
							mark.Background(theme.Mix(bar, t.Danger, 0.3))
						}
						if mark.Clicked() {
							s.later(func() {
								s.show(slices.Index(s.tabs, tab))
								tab.notice = locales.TabFetchFailed(tab.fetchErr)
							})
						}
					case n > 0:
						ui.Text(c, "↓"+strconv.Itoa(n)).FontSize(fs(11)).SingleLine().TextColor(tab.pullColor(t))
					}
					if closeButton(c, locales.TabClose(name), text) {
						s.later(func() { s.Close(i) })
					}
				})
			})
			// Pressed, it is the one shown: before it is let go, or dragged.
			if (pill.Pressed() || frame.Clicked()) && !active {
				s.later(func() { s.show(i) })
			}
			frame.ContextMenu(func(m *ui.Menu) { s.tabMenu(m, c, i) })
		}
		// Without a repository the window itself says how to open one.
		// The + is as high as a tab, its mark in the middle.
		if len(s.tabs) > 0 {
			ui.Row(c).AlignItems(ui.Center).Padding(6, 4).Children(func() {
				size := fs(18)
				plus := ui.Box(c).Role(ui.RoleButton).Label(locales.OpenRepository()).Size(size, size).Shrink(0).
					Radius(4).Cursor(ui.CursorPointer)
				if plus.Hovered() {
					plus.Background(theme.Mix(bar, t.Text, 0.16))
				}
				plus.Draw(func(p *ui.Painter, b ui.Rect) {
					cx, cy, r := b.X+b.W/2, b.Y+b.H/2, b.W*0.26
					p.Line(cx-r, cy, cx+r, cy, fs(1.4), t.TextMuted)
					p.Line(cx, cy-r, cx, cy+r, fs(1.4), t.TextMuted)
				})
				plus.PopoverMenuButton(s.openMenu)
			})
		}
		// The settings are the window's: at the end of its bar, after the
		// mark of a newer version when one is published. Beside the buttons
		// of the window, where those are at this end, they stand as high as
		// the buttons do, in the middle of the room the buttons take: at
		// the foot of the bar, as the tabs are, they were lower than them.
		ui.Spacer(c)
		beside := room.Right > 0 && room.Height > 0
		end := ui.Row(c.Key("end")).AlignItems(ui.End).Shrink(0)
		if beside {
			// The bar keeps 6 clear at its top, which this row starts under.
			end.AlignSelf(ui.Start).AlignItems(ui.Center).Height(max(room.Height-12, 0))
		}
		end.Children(func() {
			s.updatePill(c, themed, bar, beside)
			pad := [4]float32{4, 0, 5, 4}
			if beside {
				pad = [4]float32{0, 0, 0, 4}
			}
			ui.Row(c).AlignItems(ui.Center).Padding(pad[0], pad[1], pad[2], pad[3]).Children(func() {
				size := fs(24)
				btn := ui.Row(c).Role(ui.RoleButton).Label(locales.SettingsButton()).Tooltip(locales.SettingsTooltip()).
					Size(size, size).Shrink(0).Radius(6).Center().Cursor(ui.CursorPointer)
				color := t.TextMuted
				if btn.Hovered() {
					btn.Background(theme.Mix(bar, t.Text, 0.16))
					color = t.Text
				}
				btn.Children(func() { ui.Icon(c, iconPreferences).FontSize(fs(15)).TextColor(color) })
				if btn.Clicked() {
					themed.OpenSettings()
				}
			})
		})
	})
}

// welcome is the window without a repository: where to open one.
func (s *Shell) welcome(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillWidth().Center().Gap(14).Padding(24).Children(func() {
		ui.Box(c).Size(fs(56), fs(56)).Draw(func(p *ui.Painter, b ui.Rect) {
			drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, t.Accent)
		})
		ui.Text(c, "Catree").FontSize(fs(22)).Bold()
		ui.Row(c).Gap(10).Children(func() {
			if ui.PrimaryButton(c, locales.WelcomeOpen()).Clicked() {
				s.later(s.pick)
			}
			if ui.Button(c, locales.CloneRepository()).Clicked() {
				s.later(s.AskClone)
			}
		})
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
						ui.Text(c, tilde(filepath.Dir(dir))).TextColor(t.TextMuted).MaxLines(1).Shrink(1)
					})
					if row.Clicked() {
						s.later(func() { s.open(dir) })
					}
				}
			})
		}
	})
}
