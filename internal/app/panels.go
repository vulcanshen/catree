package app

import (
	"hash/fnv"
	"math"
	"math/bits"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/graph"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A sideRow is a row of the sidebar: a section's title, a remote over
// its branches, or a ref.
type sideRow struct {
	kind   git.RefKind // of a section's refs
	ref    *git.Ref
	remote string // the remote: of the row that names it, and of its branches
	host   string // what the remote's host is called, on the row that names it
	// place names the section of the directories the repository is in,
	// or of those it keeps others in: on its title, with neither tree
	// nor sub, and on each of its rows.
	place string
	tree  *git.Worktree
	sub   *git.Submodule
	// A title, a remote and a folder shut with what is under them: fold
	// is the key that is kept by, shut whether it is, and count how many
	// refs are under it. dir is the name of a folder, depth how far in
	// a row is, and leaf the name a ref has in its folder.
	fold  string
	shut  bool
	hit   bool // the search found it, or one under it
	count int
	dir   string
	depth int
	leaf  string
}

// The sections of the sidebar that are not of refs.
const (
	placeTrees = "trees"
	placeSubs  = "subs"
)

// header reports whether the row is a title, of a section or a remote.
func (r sideRow) header() bool { return r.ref == nil && r.tree == nil && r.sub == nil }

// title is that of a section, in the language shown, or the remote's.
func (r sideRow) title() string {
	if r.dir != "" {
		return r.dir
	}
	if r.remote != "" {
		return r.remote
	}
	switch r.place {
	case placeTrees:
		return locales.SidebarWorktrees()
	case placeSubs:
		return locales.SidebarSubmodules()
	}
	switch r.kind {
	case git.Branch:
		return locales.SidebarBranches()
	case git.Remote:
		return locales.SidebarRemotes()
	case git.Tag:
		return locales.SidebarTags()
	}
	return locales.SidebarStashes()
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	a.sideUI.Selected = &a.sideRow
	a.sideUI.Header = func(i int) bool { return a.side[i].header() }
	a.sideUI.Label = func(i int) string {
		switch r := a.side[i]; {
		case r.ref != nil:
			return r.ref.Name
		case r.tree != nil:
			return treeName(r.tree)
		case r.sub != nil:
			return r.sub.Path
		}
		return a.side[i].title()
	}
	// Cmd+F looks for a name here when this is where the user is: where
	// the pointer was last pressed. Elsewhere it looks for a commit.
	all := ui.Column(c.Key("side")).Fill()
	switch {
	case all.PressedInside():
		a.sideFocus = true
	case all.PressedOutside():
		a.sideFocus = false
	}
	if a.sideFocus && !a.settingsUI && c.Shortcut(ui.Cmd, ui.KeyF) {
		a.sideFindOpen()
	}
	all.Children(func() { a.sideRows(c, t) })
}

// sideRows are the field that looks for a name, when it shows, and the
// rows of the sidebar.
func (a *App) sideRows(c *ui.Context, t *ui.Theme) {
	a.sideFindField(c)
	ui.List(c.Key("sidebar"), &a.sideUI, len(a.side)).Grow(1).FillWidth().Padding(0, listInset).Label(locales.SidebarLabel()).Background(a.look.sidebar).
		Rows(func(row ui.ListRow) {
			rc, r := row.Context, a.side[row.Index]
			if r.tree != nil || r.sub != nil {
				a.placeRow(row, r)
				return
			}
			if r.dir != "" {
				a.dirRow(rc, r)
				return
			}
			if r.ref == nil && r.remote != "" {
				// A remote, over its branches, and where it is: the name
				// of its host, each in a color of its own. A click shuts it.
				head := ui.Row(rc).Padding(5, 12, 3, 6).Gap(6).AlignItems(ui.Center).FillWidth().Background(a.look.sidebar).
					Role(ui.RoleButton).Label(locales.SidebarFold(r.remote)).Cursor(ui.CursorPointer)
				a.sideAway(head, r)
				if head.Clicked() {
					key, shut := r.fold, !r.shut
					a.later(func() { a.sideSet(key, shut) })
				}
				head.Children(func() {
					ui.Box(rc).Size(fs(13), fs(13)).Shrink(0)
					foldMark(rc, r.shut, t.TextMuted)
					ui.Text(rc, r.remote).FontSize(fs(12)).Bold().TextColor(t.TextMuted).Shrink(1).SingleLine()
					if r.host != "" {
						ui.Text(rc, r.host).FontSize(fs(10)).Bold().TextColor(a.hostColor(t, r.host)).Shrink(0).SingleLine()
					}
					if a.unfetched(r.remote) {
						// What shows of it may be old: the last fetch did
						// not reach it. Why, under the pointer.
						why := locales.TabFetchFailed(a.fetchErr)
						ui.Row(rc).Width(fs(15)).Height(fs(15)).Radius(fs(7.5)).Center().Shrink(0).Background(t.Danger).
							Role(ui.RoleImage).Label(why).Tooltip(why).Children(func() {
							ui.Text(rc, "!").FontSize(fs(11)).Bold().TextColor(theme.Over(t.Danger, t)).SingleLine()
						})
					}
					ui.Text(rc, strconv.Itoa(r.count)).FontSize(fs(10)).TextColor(t.TextMuted).Shrink(0).SingleLine()
				})
				return
			}
			if r.ref == nil {
				// The title of a section, after its mark: a trail of paw
				// prints for the branches, the tag of the graph for tags,
				// a cloud for what the remotes have, the tray of the Stash
				// button for stashes. All in the blue of the theme: they
				// are the kinds, not things of the repository.
				color := a.kindColor(t)
				finds := false // the button that looks for a name was pressed, not the title
				head := ui.Row(rc).Padding(10, 12, 4, 10).Gap(5).AlignItems(ui.Center).FillWidth().Background(a.look.sidebar)
				if r.fold != "" {
					head.Role(ui.RoleButton).Label(locales.SidebarFold(r.title())).Cursor(ui.CursorPointer)
				}
				head.Children(func() {
					switch {
					case r.place == placeTrees:
						ui.Icon(rc, iconTree).FontSize(fs(14)).TextColor(color)
					case r.place == placeSubs:
						ui.Icon(rc, iconPackage).FontSize(fs(14)).TextColor(color)
					case r.kind == git.Branch:
						ui.Box(rc).Size(fs(14), fs(14)).Draw(func(p *ui.Painter, b ui.Rect) {
							drawTrail(p, b.X+b.W/2, b.Y+b.H/2, b.W, color)
						})
					case r.kind == git.Tag:
						ui.Box(rc).Size(fs(14), fs(14)).Draw(func(p *ui.Painter, b ui.Rect) {
							drawTag(p, b.X+b.W/2, b.Y+b.H/2, fs(13), color)
						})
					case r.kind == git.Remote:
						ui.Icon(rc, iconCloud).FontSize(fs(14)).TextColor(color)
					default:
						ui.Icon(rc, iconStash).FontSize(fs(14)).TextColor(color)
					}
					ui.Text(rc, r.title()).FontSize(fs(11)).Bold().TextColor(color)
					if r.fold == "" {
						return
					}
					// How many, whether they show, and over the branches the
					// button that looks for a name.
					ui.Text(rc, strconv.Itoa(r.count)).FontSize(fs(10)).TextColor(t.TextMuted).Shrink(0).SingleLine()
					foldMark(rc, r.shut, t.TextMuted)
					if r.kind == git.Branch && r.place == "" {
						ui.Spacer(rc)
						if paneButton(rc, iconFind, locales.SidebarFind(), t.TextMuted) {
							finds = true
							a.later(a.sideFindOpen)
						}
					}
				})
				if r.fold != "" && !finds && head.Clicked() {
					key, shut := r.fold, !r.shut
					a.later(func() { a.sideSet(key, shut) })
				}
				return
			}
			line := ui.Row(rc).Padding(4, 12, 4, 6).Gap(4).AlignItems(ui.Center).FillWidth().Children(func() {
				// A paw print before the branch checked out: the cat stands there.
				head, color := r.ref.Head, t.Accent
				if a.look.ui != nil {
					color = a.look.ui.Accent // the lists tone theirs down
				}
				ui.Box(rc).Size(fs(13), fs(13)).Draw(func(p *ui.Painter, b ui.Rect) {
					if head {
						drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, color)
					}
				})
				// A branch of a remote is under its remote, and need not
				// say it again.
				// A ref in a folder is under it, and need not say it again:
				// its whole name is told when the pointer rests on it.
				shown := r.leaf
				if r.depth > 0 {
					ui.Box(rc).Size(fs(10)*float32(r.depth), fs(13)).Shrink(0)
				}
				name := found(rc, shown, a.sideFinder.words(), false, a.sideFinder.swell(rc, row.Selected())).MaxLines(1).Shrink(1)
				if shown != r.ref.Name {
					name.Tooltip(r.ref.Name)
				}
				if r.ref.Head {
					name.Bold()
				}
				// What the graph does not show is faint, and what it shows
				// alone says so: pressed, either shows as the others again.
				if r.ref.Kind != git.Stash {
					ref, key := *r.ref, r.ref.Full()
					switch {
					case a.solo[key]:
						if a.graphMark(rc, locales.SideSolo(), locales.SideSoloTooltip(), color) {
							a.later(func() { a.alone(ref, false) })
						}
					case len(a.solo) == 0 && a.hidden[key]:
						name.TextColor(t.TextMuted)
						if a.graphMark(rc, locales.SideHidden(), locales.SideHiddenTooltip(), t.TextMuted) {
							a.later(func() { a.hide(ref, false) })
						}
					case len(a.solo) > 0 && !r.ref.Head:
						name.TextColor(t.TextMuted)
					}
				}
				// How far the branch is from its upstream: commits to pull,
				// commits to push: in the orange and the green of the theme.
				if r.ref.Ahead > 0 || r.ref.Behind > 0 {
					ui.Spacer(rc)
					pull, push := a.pullColor(t), a.pushColor(t)
					// The arrow alone moves while the branch is pulled or
					// pushed: the number stays to be read.
					count := func(working, arrow string, n int, color ui.Color, far float32) {
						ui.Row(rc).Label(arrow + strconv.Itoa(n)).Shrink(0).Children(func() {
							a.movingOf(*r.ref, working, ui.Text(rc, arrow).FontSize(fs(11)).SingleLine().TextColor(color), far)
							ui.Text(rc, strconv.Itoa(n)).FontSize(fs(11)).SingleLine().TextColor(color)
						})
					}
					if n := r.ref.Behind; n > 0 {
						count(locales.Pulling(), "↓", n, pull, fs(3))
					}
					if n := r.ref.Ahead; n > 0 {
						count(locales.Pushing(), "↑", n, push, -fs(3))
					}
				}
				if r.ref.Note != "" {
					// The name it was given first: there is little room, and
					// git's own words before it are the same on every one.
					ui.Text(rc, stashNote(r.ref.Note)).MaxLines(1).Grow(1).Shrink(1).TextColor(t.TextMuted).Tooltip(r.ref.Note)
				}
			})
			a.sideAway(line, r)
			if line.RowClicked() {
				ref := *r.ref
				a.sideFocus = true
				a.later(func() {
					a.showLine(ref)
					a.reveal(ref.Hash)
				})
			}
			a.refMenu(line, *r.ref)
		})
}

// graphMark is the word beside a ref of the sidebar that says the graph
// leaves its line out, or shows it alone: a button, that undoes it.
func (a *App) graphMark(c *ui.Context, text, tip string, color ui.Color) bool {
	t := c.Theme()
	ui.Spacer(c)
	mark := ui.Row(c).Padding(0, 6).Radius(4).Shrink(0).Role(ui.RoleButton).Label(tip).Tooltip(tip).Cursor(ui.CursorPointer).
		Border(1, theme.Mix(t.Background, color, 0.5))
	if mark.Hovered() {
		mark.Background(theme.Mix(t.Background, color, 0.25))
	}
	mark.Children(func() { ui.Text(c, text).FontSize(fs(10)).TextColor(color).SingleLine() })
	return mark.Clicked()
}

// clashFiles names the files a pull would leave in conflict: the first
// few, and how many more.
func clashFiles(files []string) string {
	const most = 5
	if len(files) <= most {
		return strings.Join(files, ", ")
	}
	return locales.ClashMore(strings.Join(files[:most], ", "), strconv.Itoa(len(files)-most))
}

// treeName is what a directory the repository is checked out in is
// called in the sidebar: the name of the directory.
func treeName(w *git.Worktree) string { return filepath.Base(w.Path) }

// placeRow is a row of the sidebar for a directory the repository is
// checked out in, or for a repository it keeps in one of its own: its
// name, and what it is on. Opened, it is a tab of its own.
func (a *App) placeRow(row ui.ListRow, r sideRow) {
	rc, t := row.Context, row.Context.Theme()
	name, note, here, dir := "", "", false, ""
	if w := r.tree; w != nil {
		name, dir, here = treeName(w), w.Path, w.Path == a.repo.Dir
		if note = w.Branch; note == "" && len(w.Head) >= 7 {
			note = w.Head[:7] // on no branch
		}
	} else {
		name, dir = r.sub.Path, filepath.Join(a.repo.Dir, filepath.FromSlash(r.sub.Path))
		switch r.sub.State {
		case '-':
			note = locales.SubmoduleNotFetched()
		case '+':
			note = locales.SubmoduleElsewhere()
		case 'U':
			note = locales.SubmoduleConflict()
		}
	}
	// A repository not fetched yet has nothing to open.
	closed := r.sub != nil && r.sub.State == '-'
	line := ui.Row(rc).Padding(4, 12, 4, 6).Gap(4).AlignItems(ui.Center).FillWidth().Children(func() {
		color := t.Accent
		if a.look.ui != nil {
			color = a.look.ui.Accent
		}
		// The paw print is where the cat stands: this window's directory.
		ui.Box(rc).Size(fs(13), fs(13)).Draw(func(p *ui.Painter, b ui.Rect) {
			if here {
				drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, color)
			}
		})
		words, swell := a.sideFinder.words(), a.sideFinder.swell(rc, row.Selected())
		shown := found(rc, name, words, false, swell).MaxLines(1).Shrink(1)
		if here {
			shown.Bold()
		}
		if note != "" {
			found(rc, note, words, false, swell).FontSize(fs(11)).MaxLines(1).Grow(1).Shrink(1).TextColor(t.TextMuted)
		}
	})
	a.sideAway(line, r)
	open := func() {
		if a.OpenDir != nil {
			a.OpenDir(dir)
		}
	}
	if line.RowDoubleClicked() && !here && !closed {
		a.later(open)
	}
	line.ContextMenu(func(m *ui.Menu) {
		if unlessItem(m.Item(locales.MenuOpenInTab()), either(why(here, locales.OffHere()), why(closed, locales.OffNotFetched()))).Chosen() {
			a.later(open)
		}
		if w := r.tree; w != nil {
			path := w.Path
			off := either(why(w.Main, locales.OffMainTree()), why(here, locales.OffHere()), why(a.busy, locales.OffBusy()))
			if unlessItem(m.Item(locales.MenuRemoveWorktree()), off).Chosen() {
				a.later(func() { a.askRemoveWorktree(path) })
			}
			return
		}
		path := r.sub.Path
		if unlessItem(m.Item(locales.MenuUpdateSubmodule()), why(a.busy, locales.OffBusy())).Chosen() {
			a.later(func() { a.updateSubmodule(path) })
		}
	})
}

// An unhousing asks whether to take away a directory added to the
// repository: git keeps one with changes not committed, but not the
// files it ignores there, which nothing brings back.
type unhousing struct {
	open bool
	path string
}

func (a *App) askRemoveWorktree(path string) { a.unhousing = unhousing{open: true, path: path} }

func (a *App) unhousingView(c *ui.Context) {
	d := &a.unhousing
	answer := ui.AlertDialog(c, &d.open, locales.WorktreeRemoveAskTitle(), locales.WorktreeRemoveAskMessage(filepath.Base(d.path)),
		locales.DialogCancel(), locales.WorktreeRemoveAskConfirm())
	if answer == 1 {
		path := d.path
		a.later(func() { a.removeWorktree(path) })
	}
}

// removeWorktree takes away a directory added to the repository; git
// keeps one that has changes not committed, which is said as it is.
func (a *App) removeWorktree(path string) {
	a.elsewhere(func() error { return a.repo.RemoveWorktree(path) }, func(err error) string {
		if strings.Contains(err.Error(), "modified or untracked") {
			return locales.WorktreeDirty(filepath.Base(path))
		}
		return err.Error()
	})
}

// updateSubmodule brings a repository kept in this one to the commit
// recorded, fetching it first when it was not.
func (a *App) updateSubmodule(path string) {
	a.elsewhere(func() error { return a.repo.UpdateSubmodule(path) }, func(err error) string { return err.Error() })
}

// elsewhere does something to the directories of the repository, away from
// the window, then reads them again; said tells the user what failed.
func (a *App) elsewhere(do func() error, said func(error) string) {
	if a.busy {
		return
	}
	a.busy = true
	a.Go(func() {
		err := do()
		a.Post(func() {
			a.busy = false
			a.reload(a.head)
			if err != nil {
				a.notice = said(err)
				a.failed(applog.Git, err, a.notice)
			}
		})
	})
}

// kindColor is the color of the titles of the sidebar's sections: the
// blue of the theme.
func (a *App) kindColor(t *ui.Theme) ui.Color {
	if a.theme != nil {
		return a.theme.Color("blue")
	}
	return t.Accent
}

// hostColor is the color a host's name is written in beside its remote.
func (a *App) hostColor(t *ui.Theme, host string) ui.Color {
	name, plain := "mauve", t.Accent
	switch host {
	case "GitLab":
		name, plain = "peach", t.Warning
	case "Bitbucket":
		name, plain = "sapphire", t.Accent
	case "Gitee":
		name, plain = "red", t.Danger
	}
	if a.theme != nil {
		return a.theme.Color(name)
	}
	return plain
}

// pushColor is the color of what there is to push: the green of the
// theme.
func (a *App) pushColor(t *ui.Theme) ui.Color { return t.Success }

// markColor is a color of the theme's palette for the mark of a count on
// a button of the toolbar, the accent without a theme.
func (a *App) markColor(name string) ui.Color {
	if a.theme != nil {
		return a.theme.Color(name)
	}
	return ui.Color{}
}

// pullColor is the color of what there is to pull: the orange of the
// theme.
func (a *App) pullColor(t *ui.Theme) ui.Color {
	if a.theme != nil {
		return a.theme.Color("peach")
	}
	return t.Warning
}

// sectionTitle is the small heading over a list.
func sectionTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(fs(11)).Bold().TextColor(c.Theme().TextMuted).Padding(10, 12, 4, 12)
}

// listInset is the room left on each side of the rows of a list, so
// that the rounded fill of the row chosen, or under the pointer, stands
// clear of the edges of its panel.
const listInset = 6

// maxLanes is how many lanes are drawn; wider rows are clipped.
const maxLanes = 14

// The height of a row of the graph and the width of a lane, which grow
// with the text, as all that is drawn in them does.
func rowH() float32  { return fs(30) }
func laneW() float32 { return fs(30) }

// The dot of a commit, when commits are dots: a disc in a ring. That of
// a merge is larger, by as much as its print is larger than a commit's.
func dotCore() float32 { return fs(3.6) }
func dotRing() float32 { return fs(5.4) }

// dotScale is how much larger the dot of a merge is than a commit's.
func dotScale(merge bool) float32 {
	if merge {
		return mergePaw() / nodePaw()
	}
	return 1
}

// graphBar is the bar over the graph: which line it keeps on the left.
func (a *App) graphBar(c *ui.Context) {
	ui.Row(c).Padding(6, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		a.sideButton(c)
		scope := 0
		if a.all {
			scope = 1
		}
		if chooseWords(c.Key("scope"), &scope, locales.GraphScope(), locales.GraphCurrent(), locales.GraphAll()) {
			a.setAll(scope == 1)
		}
		// Which way it runs: down, or across, with the files of each commit.
		lay := 0
		if a.sideways {
			lay = 1
		}
		if chooseOf(c.Key("lay"), &lay, locales.GraphLay(), false, func(i int, on bool, ink ui.Color) {
			// Its picture: rows one under the other, or columns side by side.
			mark, name := iconRows, locales.GraphDown()
			if i == 1 {
				mark, name = iconColumns, locales.GraphAcross()
			}
			ui.Icon(c, mark).FontSize(fs(15)).TextColor(ink).Label(name).Tooltip(name)
		}) {
			a.setAcross(lay == 1)
		}
		ui.Spacer(c)
		a.searchField(c)
	})
	// What the graph leaves out is said over it, in a line of its own,
	// with the way to have it all again.
	if n, alone := len(a.hidden), len(a.solo); n > 0 || alone > 0 {
		said := locales.GraphHidden(n)
		if alone > 0 {
			said = locales.GraphSolo(alone)
		}
		ui.Row(c).Padding(0, 12, 6, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, said).FontSize(fs(12)).TextColor(c.Theme().TextMuted).SingleLine().Shrink(1)
			if ui.Button(c, locales.GraphShowAll()).Tooltip(locales.GraphShowAllTooltip()).Padding(2, 8).FontSize(fs(12)).Shrink(0).Clicked() {
				a.later(a.showEvery)
			}
		})
	}
	ui.Divider(c)
}

func (a *App) graphView(c *ui.Context) {
	t := c.Theme()
	rows := min(a.offset()+len(a.commits), a.graph.Len())
	if rows == 0 {
		if !a.loaded {
			waiting(c, locales.GraphLoading())
			return
		}
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, locales.GraphEmpty()).TextColor(t.TextMuted)
		})
		return
	}
	graphW := float32(min(a.graph.Lanes(), maxLanes))*laneW() + laneW()
	// While the search leaves out what it did not find, the rows of the
	// list are the commits found, each still the row of the graph it is:
	// their lines, which join commits that do not show, are not drawn.
	// Asked to look in what the commits change, and not yet told to, or
	// looking: it says what it waits for, over the commits it showed
	// before, faint, when there are any: the new ones take their place
	// without the rows coming and going between them.
	// Not leaving out, it keeps back what it did not find the last time
	// until git has answered: the rows would all come forward, and go back.
	srch := &a.search
	switch {
	case strings.TrimSpace(srch.query) == "":
		srch.kept, srch.keptOf = nil, ""
	case a.searching() && srch.keptOf != srch.key:
		srch.kept, srch.keptOf = slices.Clone(srch.match), srch.key
	}
	waits := !srch.filter && srch.inside && strings.TrimSpace(srch.query) != "" && !a.searching() && len(srch.kept) > 0
	pending := a.awaited()
	hits, filtering := a.shown()
	said := func(fill bool) {
		s := &a.search
		row := ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Padding(8, 12).FillWidth()
		if fill {
			row.Grow(1)
		}
		row.Children(func() {
			if s.insideBusy {
				turning(c, t.TextMuted)
				ui.Text(c, locales.SearchInsideBusy()).TextColor(t.TextMuted)
			} else {
				ui.Text(c, locales.SearchInsideEnter()).TextColor(t.TextMuted)
			}
		})
	}
	switch {
	case pending && !filtering:
		said(true)
		return
	case pending:
		said(false)
	case filtering && len(hits) == 0:
		a.search.last = nil
		message(c, locales.FindNone(), t.TextMuted)
		return
	case filtering:
		a.search.last = slices.Clone(hits)
	}
	if filtering {
		rows, graphW = len(hits), fs(4)
	}
	real := func(i int) int {
		if filtering {
			return hits[i] + a.offset()
		}
		return i
	}
	a.list.Key = func(i int) any {
		if cm := a.commitAt(real(i)); cm != nil {
			return cm.Hash
		}
		return wipKey
	}
	a.list.Label = func(i int) string {
		if cm := a.commitAt(real(i)); cm != nil {
			return cm.Subject
		}
		return locales.WipTitle()
	}
	a.list.Selected = &a.chosen
	// Another history in the place of the one that showed: the rows of
	// both glide to where they are in it, for a while.
	switch {
	case a.glide == gliding:
		a.list.MoveAnimation = &ui.Smooth
	case a.glide == glideCame:
		a.glide, a.glideEnd = glideEnding, c.Now().Add(time.Second)
	case a.glide == glideEnding && c.Now().After(a.glideEnd):
		a.glide, a.list.MoveAnimation = 0, nil
	}
	// The list chooses among its own rows: what it chose since it was
	// last drawn, or chooses as it is drawn, is the row of the graph that
	// row is.
	moved := false // the list chose another of its rows
	took := func() {
		if a.shownAt != a.shownSet && a.shownAt >= 0 && a.shownAt < len(hits) {
			a.chosen, moved = real(a.shownAt), true
		}
		a.shownSet = a.shownAt
	}
	if filtering {
		if a.shownOn {
			took()
		}
		a.shownAt = a.listRow(a.chosen)
		a.shownSet = a.shownAt
		a.list.Selected = &a.shownAt
	}
	a.shownOn = filtering
	// Several can be chosen: a right-click on one of them is of them all,
	// and on another row of that row alone, the choice left as it is.
	a.list.Selection, a.list.MenuKeepsSelection = &a.picks, true
	list := ui.List(c.Key("graph"), &a.list, rows).Fill().Padding(2, listInset).Label(locales.GraphLabel())
	if pending {
		list.Opacity(0.45) // what was found before, until what is asked for is
	}
	if filtering {
		took()
	}
	// A row is as wide as the list, whatever it holds: what ends the rows
	// is one under the other, and what has no room is cut short.
	listW := a.widthOf(c, list, "graph")
	a.graphBuiltW = listW
	rowW := listW - 2*listInset
	author, date, tight := columns(listW - graphW)
	// A row pressed that is chosen already changes nothing of the list,
	// and is the user in the graph still, at that commit.
	pressed := false
	// What is searched for is looked for in all the commits: those not
	// read yet are, to be searched with the others.
	if a.more && (a.searching() || a.awaited()) {
		a.wantAll()
	}
	list.Rows(func(row ui.ListRow) {
		rc, i := row.Context, real(row.Index)
		// Near the last commit read, more are, before the end shows.
		if a.more && i >= len(a.commits)-a.commitsNear() {
			a.wantMore()
		}
		cm := a.commitAt(i)
		muted := t.TextMuted
		if row.Selected() {
			muted = t.AccentText // on the selection's color
		}
		line := ui.Row(rc).Height(rowH()).AlignItems(ui.Center).Gap(8).Padding(0, 12, 0, 0)
		pressed = pressed || line.RowClicked()
		if cm != nil {
			line.ContextMenu(func(m *ui.Menu) {
				if many := a.chosenCommits(); slices.Contains(many, cm.Hash) {
					a.commitsMenu(m, many)
					return
				}
				a.commitMenu(rc, m, cm)
			})
		}
		if rowW > 0 {
			line.Width(rowW)
		}
		if k := i - a.offset(); waits && (k < 0 || k >= len(srch.kept) || !srch.kept[k]) {
			line.Opacity(0.35) // as it was, until the changes are looked in
		} else if !filtering && a.searching() && !a.isFound(i) {
			line.Opacity(0.35) // what the search did not find stands back
		}
		line.Children(func() {
			ui.Box(rc).Size(graphW, rowH()).Draw(func(p *ui.Painter, r ui.Rect) {
				if filtering {
					return
				}
				lk := rowLook{dots: a.Settings.DotNodes(), lines: a.Settings.PlainLines(), hollow: cm == nil}
				if cm != nil {
					lk.merge, lk.seed = len(cm.Parents) > 1, cm.Hash
				}
				p.Clip(r, 0, func() { drawRow(p, r, &a.graph, i, lk, a.color) })
			})
			if cm == nil {
				ui.Text(rc, locales.WipTitle()).Italic().SingleLine().Shrink(1)
				ui.Text(rc, locales.WipFiles(len(a.status))).Basis(0).Grow(1).Shrink(1).SingleLine().TextColor(muted)
				return
			}
			// What the search found shows in what it found it in.
			query := ""
			if a.isFound(i) {
				query = a.search.of
			}
			swell := a.swell(rc, i)
			// Without room for their names, the refs are their marks, and
			// two of them at most: the sidebar has them all.
			for n, ref := range a.refsAt[cm.Hash] {
				if tight && n == 2 {
					break
				}
				a.refMenu(refBadge(rc, ref, a.refColor(ref), query, swell, tight), ref, func(m *ui.Menu) { a.commitMenu(rc, m, cm) })
			}
			// The subject takes the room the rest leaves.
			found(rc, cm.Subject, query, false, swell).Basis(0).Grow(1).Shrink(1).SingleLine()
			// Narrow, the row gives up the author first, then the date: the
			// subject and the hash keep their room.
			if author {
				// Who, with their picture before their name.
				ui.Row(rc).Width(fs(130)).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
					a.avatar(rc, cm.Author, cm.Email, cm.Hash, fs(16))
					found(rc, cm.Author, query, false, swell).Grow(1).Shrink(1).Basis(0).SingleLine().TextColor(muted)
				})
			}
			if date {
				ui.Text(rc, cm.When.Format("2006-01-02")).Width(fs(86)).Shrink(0).MaxLines(1).TextColor(muted)
			}
			found(rc, cm.Hash[:7], query, true, swell).Font(mono()).FontSize(fs(12)).Width(fs(64)).Shrink(0).MaxLines(1).TextColor(muted)
		})
	})
	if list.Changed() || moved || pressed {
		a.sideFocus = false // the user is in the graph now
		a.view(nil)         // a commit the user chose is what shows now
		a.peek = ""
		if a.picks.Len() <= 1 {
			// Alone, it is the first of those chosen with it after.
			a.first = ""
			if cm := a.commitAt(a.chosen); cm != nil {
				a.first = cm.Hash
			}
		}
		a.showDetail()
	}
}

// widthOf is how wide an element was the last time it was laid out,
// which is what there is to go by while it is built. When that is not
// what it was built with the last time, as while the window is resized,
// the view is built once more, with the width it has come to.
//
// What is between the panels at the sides is as much wider or narrower
// than the last time as they moved since, which is known as they are
// built: its lists go by the width they are to have, not by the one they
// had, and their rows are not cut by a panel on its way.
//
// An element built for the first time was not laid out yet, as what is
// between the panels is each time one of them begins to slide or comes to
// rest, set out by other means then: it is taken to be as wide as it was
// under that name, not to have no width, which showed for a frame.
func (a *App) widthOf(c *ui.Context, e ui.Element, name string) float32 {
	if a.widths == nil {
		a.widths = map[string]float32{}
	}
	// A list that has all the room between the panels is as wide as that
	// room, which is known as they are built: not as wide as it was the
	// frame before, while one of them slides.
	if a.middle > 0 && midst[name] {
		a.widths[name] = a.middle
		return a.middle
	}
	w := e.Bounds().W
	if w <= 0 {
		c.AnimationFrame() // measured once it is laid out
		return a.widths[name]
	}
	if a.widths[name] != w {
		a.widths[name] = w
		c.AnimationFrame()
	}
	return w
}

// midst are the elements measured that are between the panels at the
// sides and have all the room these leave: the lists that are alone there.
var midst = map[string]bool{"graph": true, "pulls": true, "reflog": true}

// columns says which of the author and the date a row of commits has
// room for, in that width, after its subject and its hash, and whether
// it is tight: without room even for the names of the refs. A width not
// known yet has room for all.
func columns(width float32) (author, date, tight bool) {
	if width <= 0 {
		return true, true, false
	}
	rest := width - fs(64) - fs(220) // the hash, and a subject that can be read
	return rest >= fs(130+86), rest >= fs(86), rest < 0
}

// refBadge shows a ref beside its commit: a branch, a remote's too, with
// a paw print, and a tag with a tag. A branch is all of the color of its
// commit's lane, name and outline, a remote's with a fainter outline, and
// the branch checked out is filled with it. It looks the same in the row
// selected, whose color is light enough behind it. Bare, it is its mark
// alone, and its name is said under the pointer. It keeps its width, no
// wider than a name of a fair length: the subject after it gives way.
func refBadge(c *ui.Context, ref git.Ref, lane ui.Color, query string, swell float32, bare bool) ui.Element {
	t := c.Theme()
	b := ui.Row(c).AlignItems(ui.Center).Gap(3).Padding(1, 6, 1, 4).Radius(4).Shrink(0).MaxWidth(fs(140))
	switch {
	case bare:
		b.Padding(2, 4).Tooltip(ref.Name)
	case ref.Kind != git.Tag && !ref.Head:
		b.Padding(1, 6) // its name alone
	}
	// Outlined, and filled under the pointer: it has a menu of its own,
	// the ref's over the commit's, where the row around it has the
	// commit's alone. The branch checked out is told by its paw print;
	// without room for names, where every branch is a print, by being the
	// one filled.
	hover := b.Cursor(ui.CursorPointer).Hovered()
	color, edge := lane, lane
	switch {
	case ref.Kind == git.Tag:
		color, edge = t.Warning, t.Warning
	case ref.Kind == git.Remote && !ref.Head:
		edge = theme.Mix(t.Background, lane, 0.45)
	}
	text, mark, bold := color, color, ref.Head
	if hover != (bare && ref.Head) {
		b.Background(color).Border(1, color)
		text, mark = t.Background, t.Background
	} else {
		b.Border(1, edge)
	}
	return b.Children(func() {
		switch {
		case ref.Kind == git.Tag:
			ui.Box(c).Size(fs(12), fs(12)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawTag(p, r.X+r.W/2, r.Y+r.H/2, r.H, mark)
			})
		case ref.Head || bare:
			// The paw print is of the branch checked out alone, which it
			// tells from the others; without room for names, it is all
			// there is of any branch.
			ui.Box(c).Size(fs(10), fs(10)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawPaw(p, r.X+r.W/2, r.Y+r.H/2, r.W, 0, mark)
			})
		}
		if bare {
			return
		}
		name := found(c, ref.Name, query, false, swell).FontSize(fs(11)).SingleLine().Shrink(1).TextColor(text)
		if bold {
			name.Bold()
		}
	})
}

// A rowLook is how a row of the graph is drawn.
type rowLook struct {
	dots   bool   // commits are dots, rather than paw prints
	lines  bool   // the paths are lines, rather than trails of prints
	hollow bool   // the row of changes not yet committed
	merge  bool   // a commit with several parents
	seed   string // what mixes the colors of a merge's print: its hash
	// steps is how many prints a trail has in the row, when it is longer
	// than a row of the graph laid down: an even number, and the commit's
	// own lane has its prints too, the commits being far apart.
	steps int
}

// drawRow draws a row of the graph: the lanes passing by, the paths to
// and from its commit, and the commit itself. Nothing is painted behind
// them, so a row looks the same selected, under the pointer or neither.
//
// The paths are trails of small paw prints going up, toward the newer
// commits, a step left then a step right; or lines. A path between the
// commit and another lane crosses the row sideways. A commit is a paw
// print, lighter for changes not yet
// committed, and a merge a larger one, of the colors of the two branches
// it joins; or a dot, a ring for changes not yet committed. Either paths
// go with either commits.
//
// Color gives the color of a tag of the graph: that of a branch.
func drawRow(p *ui.Painter, r ui.Rect, g *graph.Graph, i int, lk rowLook, color func(tag int32) ui.Color) {
	x := func(lane int32) float32 { return r.X + laneW() + float32(lane)*laneW() }
	top, mid, bottom := r.Y, r.Y+r.H/2, r.Y+r.H
	own := g.Lane(i)
	// How far from its middle the commit reaches: lines stop there, as
	// nothing behind the commit hides them.
	reach := nodePaw()/2 + 1
	switch {
	case lk.dots:
		reach = dotRing()*dotScale(lk.merge) + fs(1)
	case lk.merge:
		reach = mergePaw()/2 + 1
	}
	steps := stepsPerRow
	if lk.steps > 0 {
		steps = lk.steps
	}
	stepY := func(k int) float32 { return top + r.H*(float32(k)+0.5)/float32(steps) }

	// The paths between the commit and other lanes. One that comes down
	// to it, as a branch that left it, crosses in the upper half of the
	// row; one that leaves it, to a parent it merges, in the lower half.
	// Each crosses where the lanes have a step, which the lanes crossed
	// leave to it: one print there, not two.
	type crossing struct {
		lane  int32   // the other lane
		at    int     // the step it crosses at
		edge  float32 // where the commit begins, on that side
		down  bool    // it leaves the commit
		color ui.Color
	}
	upper, lower := steps/2-1, steps/2
	var crossings []crossing
	joined := int32(-1) // the tag of the first path of another lane
	for _, e := range g.Edges(i) {
		other := e.From
		if e.Part == graph.Bottom {
			other = e.To
		}
		if other == own {
			continue
		}
		if joined < 0 {
			joined = e.Tag
		}
		if other >= maxLanes && own >= maxLanes {
			continue
		}
		side := float32(1) // the side of the commit the other lane is on
		if other < own {
			side = -1
		}
		k := crossing{lane: other, at: upper, edge: x(own) + side*reach, color: color(e.Tag)}
		if e.Part == graph.Bottom {
			k.at, k.down = lower, true
		}
		crossings = append(crossings, k)
	}
	// crossed reports whether a path crosses the lane at lx at a step.
	crossed := func(lx float32, at int) bool {
		for _, k := range crossings {
			if k.at == at && lx >= min(x(k.lane), k.edge)-1 && lx <= max(x(k.lane), k.edge)+1 {
				return true
			}
		}
		return false
	}
	// trail draws the steps of a lane from y0 down to y1, but those a
	// crossing takes.
	trail := func(lane int32, y0, y1 float32, c ui.Color) {
		for k := range steps {
			if y := stepY(k); y > y0 && y < y1 && !crossed(x(lane), k) {
				// Left, right, left, right: an even number to a row, so
				// the next row starts on the same foot.
				step(p, x(lane), y, 0, k%2 == 0, c)
			}
		}
	}

	// The lanes passing by.
	for m := g.Through(i) & (1<<maxLanes - 1); m != 0; m &= m - 1 {
		lane := int32(bits.TrailingZeros64(m))
		c := color(g.ThroughTag(i, lane))
		if lk.lines {
			p.Line(x(lane), top, x(lane), bottom, fs(2), c)
		} else {
			trail(lane, top, bottom, c)
		}
	}
	// The commit's own lane, above and below it: lines stop short of the
	// commit, and in a trail the commit itself is the step.
	for _, e := range g.Edges(i) {
		if e.From == e.To && !lk.lines && lk.steps > 0 {
			// Far from the next commit, the trail goes on to it.
			if e.Part == graph.Top {
				trail(own, top, mid-reach, color(e.Tag))
			} else {
				trail(own, mid+reach, bottom, color(e.Tag))
			}
		}
		if e.From != e.To || !lk.lines {
			continue
		}
		if e.Part == graph.Top {
			p.Line(x(own), top, x(own), mid-reach, fs(2), color(e.Tag))
		} else {
			p.Line(x(own), mid+reach, x(own), bottom, fs(2), color(e.Tag))
		}
	}
	// And the crossings.
	gap := r.H / float32(steps)
	for _, k := range crossings {
		xl := x(k.lane)
		if lk.lines {
			// Round the corner: from the other lane, at the top or the
			// bottom of the row, to the side of the commit.
			end := top
			if k.down {
				end = bottom
			}
			var path ui.Path
			path.MoveTo(k.edge, mid).QuadTo(xl, mid, xl, end)
			p.StrokePath(&path, fs(2), k.color)
			continue
		}
		// The rest of the other lane, above the crossing or below it.
		if k.down {
			trail(k.lane, stepY(k.at), bottom, k.color)
		} else {
			trail(k.lane, top, stepY(k.at), k.color)
		}
		// Then sideways, a step at a time as close as those of a lane,
		// from the other lane to the commit. The prints go the way the
		// history does, toward what is newer: in to the commit from a
		// parent it merges, and out from it to a branch that left it.
		dir := float32(1)
		if k.edge < xl {
			dir = -1
		}
		heading := float64(dir) * math.Pi / 2
		if !k.down {
			heading = -heading
		}
		n := 0
		for sx := xl; (k.edge-sx)*dir > stepPaw()/2; sx += dir * gap {
			step(p, sx, stepY(k.at), heading, n%2 == 0, k.color)
			n++
		}
	}

	c := color(g.Tag(i))
	other := c // of the path of another lane
	if joined >= 0 {
		other = color(joined)
	}
	switch {
	case lk.dots:
		// A disc of the commit's branch in a ring: of the same color, or
		// of the branch that a path joins it to, as one merged in. The
		// changes not yet committed are the ring alone.
		var ring, core ui.Path
		by := dotScale(lk.merge)
		p.StrokePath(ring.Circle(x(own), mid, dotRing()*by), fs(1.6)*by, other)
		if !lk.hollow {
			p.FillPath(core.Circle(x(own), mid, dotCore()*by), c)
		}
	case lk.merge:
		drawMixedPaw(p, x(own), mid, mergePaw(), c, other, lk.seed)
	case joined >= 0 && !lk.hollow:
		// A path of another lane comes to it or leaves it: of the colors
		// of both lanes, as a merge is, though no larger than any commit.
		drawMixedPaw(p, x(own), mid, nodePaw(), c, other, lk.seed)
	default:
		if lk.hollow {
			c.A = 110
		}
		drawPaw(p, x(own), mid, nodePaw(), 0, c)
	}
}

// avatar is the picture of an author, of a commit of theirs, or their
// mark where there is none: the first letters of their name on a disc of
// a color that is theirs, the same wherever they show.
func (a *App) avatar(c *ui.Context, name, email, commit string, size float32) {
	a.face(c, name, email, a.picture(email, commit), size)
}

// face draws a picture round, or the mark of a name where there is none:
// in a color that key gives it.
func (a *App) face(c *ui.Context, name, email string, bmp *ui.Bitmap, size float32) {
	t := c.Theme()
	color := t.Accent
	if a.theme != nil {
		h := fnv.New32a()
		h.Write([]byte(strings.ToLower(email)))
		lanes := a.theme.Lanes(8)
		color = lanes[int(h.Sum32()%uint32(len(lanes)))]
	}
	mark := ui.Row(c).Size(size, size).Shrink(0).Radius(size / 2).Center().Background(theme.Mix(t.Background, color, 0.85))
	// A picture found a moment after the mark showed comes in over it,
	// rather than in its place at once, which flashes. One there from
	// the first is there at once.
	shown := float32(0)
	if bmp != nil {
		shown = 1
	}
	fade := mark.AnimateTo("picture", shown, ui.Animation{Duration: 220 * time.Millisecond, NonMotion: true})
	mark.Children(func() {
		if bmp != nil {
			// As large as the mark, whatever the size of the text.
			ui.Box(c).Absolute().Top(0).Left(0).Size(size, size).Radius(size / 2).Clip().Role(ui.RoleImage).Label(name).Opacity(fade).Children(func() {
				ui.Image(c, bmp).Fit(ui.Cover).Size(size, size)
			})
			if fade >= 1 {
				return // the mark under it is not read out
			}
		}
		// Small, it has room for one letter.
		letters, scale := initials(name), float32(0.4)
		if size < fs(24) {
			letters, scale = string([]rune(letters)[:1]), 0.58
		}
		ui.Text(c, letters).FontSize(size * scale).Bold().TextColor(t.Background).SingleLine()
	})
}

// initials are the first letters of the first two words of a name.
func initials(name string) string {
	var out []rune
	for _, word := range strings.Fields(name) {
		if len(out) < 2 {
			out = append(out, unicode.ToUpper([]rune(word)[0]))
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

func (a *App) detailView(c *ui.Context) {
	t := c.Theme()
	d := a.detail
	if d == nil {
		ui.Column(c).Fill().Center().Padding(24).Children(func() {
			switch {
			case a.detailErr != nil:
				ui.Text(c, a.detailErr.Error()).TextColor(t.Danger).Selectable()
			case a.detailFor == "":
				ui.Text(c, locales.DetailNone()).TextColor(t.TextMuted).TextAlign(ui.Center)
			}
		})
		return
	}
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Padding(12).Gap(6).FillWidth().Children(func() {
			ui.Text(c, d.Subject).FontSize(fs(15)).Bold().Selectable()
			if d.Body != "" {
				// However long, it leaves room for the files under it.
				ui.Scroll(c).MaxHeight(fs(170)).FillWidth().Children(func() {
					a.prose(c, d.Body)
				})
			}
			// Who and when, on a card: the author's mark, name and address,
			// each cut short where the panel is narrow rather than broken
			// over several lines.
			card := theme.Mix(t.Background, t.Text, 0.06)
			box := ui.Column(c).FillWidth().Gap(8).Padding(10).Margin(4, 0, 0, 0).Radius(8).Background(card)
			// Beside its name where there is room for both, under it where
			// the panel is narrow.
			wide := a.widthOf(c, box, "detail") >= fs(280)
			box.Children(func() {
				ui.Row(c).Gap(10).FillWidth().AlignItems(ui.Center).Children(func() {
					a.avatar(c, d.Author, d.Email, d.Hash, fs(34))
					ui.Column(c).Gap(1).Grow(1).Shrink(1).Basis(0).Children(func() {
						ui.Text(c, d.Author).Bold().SingleLine().FillWidth().Selectable()
						ui.Text(c, d.Email).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine().FillWidth().Selectable()
					})
				})
				ui.Divider(c)
				field := func(name string, value func()) {
					label := func() ui.Element {
						return ui.Text(c, name).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine()
					}
					if !wide {
						ui.Column(c).Gap(2).FillWidth().Children(func() {
							label()
							ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(value)
						})
						return
					}
					ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
						label().Width(fs(54)).Shrink(0)
						value()
					})
				}
				field(locales.DetailDate(), func() {
					ui.Text(c, d.When.Format("2006-01-02 15:04")).Grow(1).Shrink(1).Basis(0).SingleLine()
				})
				// The hash is copied whole by its button, however much shows.
				field(locales.DetailCommit(), func() {
					ui.Text(c, d.Hash).Font(mono()).FontSize(fs(12)).TextColor(t.Warning).Shrink(1).SingleLine().Selectable()
					mark, color := iconCopy, t.TextMuted
					if a.copied == d.Hash {
						mark, color = iconCheck, t.Success
					}
					if paneButton(c, mark, locales.MenuCopySHA(), color) {
						c.WriteClipboard(d.Hash)
						a.copied = d.Hash
					}
				})
				if len(d.Parents) > 0 {
					// Each goes to its commit in the graph.
					field(locales.DetailParents(len(d.Parents)), func() {
						for _, p := range d.Parents {
							link := ui.Text(c.Key(p), p[:7]).Font(mono()).FontSize(fs(12)).TextColor(t.Accent).Shrink(0).
								Role(ui.RoleButton).Label(locales.DetailParentShow(p[:7])).Tooltip(locales.DetailParentShow(p[:7])).
								Padding(1, 4).Radius(4).Cursor(ui.CursorPointer)
							if link.Hovered() {
								link.Background(theme.Mix(card, t.Accent, 0.22))
							}
							if link.Clicked() {
								a.later(func() { a.reveal(p) })
							}
						}
					})
				}
			})
		})
		ui.Divider(c)
		sectionTitle(c, locales.DetailFiles(len(d.Files)))
		a.files.Selected = &a.fileRow
		a.files.Label = func(i int) string { return d.Files[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("files"), &a.files, len(d.Files)).Fill().Padding(0, listInset).Label(locales.DetailFilesLabel()).
				Rows(func(row ui.ListRow) {
					fc := d.Files[row.Index]
					// The file in which the commit changes the words looked
					// for says them, as what a search finds is shown.
					line := a.fileLine(row, fc.Status, fc.Path, func() {
						if words := a.insideIn(d.Hash, fc.Path); words != "" {
							found(row.Context, words, strings.ToLower(words), false, 0).FontSize(fs(11)).SingleLine().
								Shrink(0).MaxWidth(fs(110)).Tooltip(locales.SearchInsideHere(words))
						}
					})
					if line.RowClicked() {
						a.openCommitFile(fc)
					}
					line.ContextMenu(func(m *ui.Menu) { a.fileMenu(m, commitFile(d.Hash, fc)) })
				})
		})
	})
}

// fileLine is a row of a list of files: the letter of its status, its
// path, and what more builds after them.
func (a *App) fileLine(row ui.ListRow, status byte, path string, more func()) ui.Element {
	rc := row.Context
	t := rc.Theme()
	return ui.Row(rc).Padding(3, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		color := a.statusColor(t, status)
		if row.Selected() {
			color = t.AccentText
		}
		// The path alone gives way where the row has no room for all: cut
		// short, which a path, one word, is not by MaxLines.
		ui.Text(rc, string(status)).Font(mono()).Bold().Width(fs(12)).Shrink(0).TextColor(color)
		ui.Text(rc, path).Grow(1).Shrink(1).SingleLine()
		a.lfsMark(rc, path)
		if more != nil {
			more()
		}
	})
}

func (a *App) statusColor(t *ui.Theme, status byte) ui.Color {
	switch status {
	case 'A', '?':
		return t.Success
	case 'D', 'U':
		return t.Danger
	case 'R', 'C':
		return a.look.ui.Accent // the lists tone theirs down
	}
	return t.Warning
}

// progressBanner says, over the uncommitted changes, what is stopped
// halfway and how to go on, with the button that gives it up.
func (a *App) progressBanner(c *ui.Context) {
	t := c.Theme()
	if a.doing.Kind == "" {
		a.clashMost = 0
		// Conflicts with nothing under way: a stash that did not apply
		// cleanly. There is nothing to conclude, nor to abort.
		if n := a.conflicts(); n > 0 {
			ui.Column(c).Padding(10, 12).Gap(6).FillWidth().Children(func() {
				ui.Text(c, locales.ProgressLoose()).Bold().TextColor(t.Warning)
				ui.Text(c, locales.ProgressLooseConflicts(n)).FontSize(fs(12)).TextColor(t.TextMuted)
			})
			ui.Divider(c)
		}
		return
	}
	title, abort := a.doingWords()
	left := a.conflicts()
	a.clashMost = max(a.clashMost, left)
	how, ink := locales.ProgressResolved(), t.Success
	if left > 0 {
		how, ink = locales.ProgressConflicts(left), t.Warning
	}
	if a.doing.Kind == "rebase" {
		// Each commit keeps its message: there is none to write.
		how = locales.ProgressRebaseResolved()
		if n := a.conflicts(); n > 0 {
			how = locales.ProgressRebaseConflicts(n)
		}
	}
	ui.Column(c).Padding(10, 12).Gap(6).FillWidth().Children(func() {
		ui.Text(c, title).Bold().TextColor(ink)
		ui.Text(c, how).FontSize(fs(12)).TextColor(t.TextMuted)
		// The commit that concludes it is the one button under the message,
		// which says so: here it is only given up.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if unless(c, ui.Button(c, abort), why(a.busy, locales.OffBusy())).Clicked() {
				a.later(a.askAbort)
			}
		})
	})
	ui.Divider(c)
}

// stagingView is the right panel for the uncommitted changes: what is
// not staged, what is, the message and the button that commits.
func (a *App) stagingView(c *ui.Context) {
	t := c.Theme()
	// The files in conflict are apart from the others not staged: they
	// are what is to be done, one by one, before anything is committed.
	var clashing, unstaged, staged []git.StatusEntry
	for _, e := range a.status {
		switch {
		case e.Unstaged == 'U':
			clashing = append(clashing, e)
		case e.Unstaged != 0:
			unstaged = append(unstaged, e)
		}
		if e.Staged != 0 {
			staged = append(staged, e)
		}
	}
	// The keys do what the button under the files does: in a rebase it
	// goes on with it, and commits nothing. Typed in the terminal, they
	// are the shell's.
	if !a.terminal.focused && c.Shortcut(ui.Cmd, ui.KeyEnter) && a.canCommit() {
		if a.doing.Kind == "rebase" {
			a.later(a.continueRebase)
		} else {
			a.commit()
		}
	}
	// Narrow, the buttons of the headings are a sign, as those of the
	// files: their words would leave the panel.
	narrow := false
	section := func(title, all, sign, off string, do func()) ui.Element {
		return ui.Row(c).AlignItems(ui.Center).Padding(6, 8, 6, 12).Gap(6).FillWidth().Children(func() {
			ui.Text(c, title).FontSize(fs(11)).Bold().TextColor(t.TextMuted).Grow(1).Shrink(1).MaxLines(1)
			button, tip := ui.Button(c, all), ""
			if narrow {
				button, tip = ui.Button(c, sign).Label(all), all
			}
			if unlessTip(c, button.Shrink(0), tip, either(off, why(a.busy, locales.OffBusy()))).Clicked() {
				do()
			}
		})
	}
	panel := ui.Column(c).Fill()
	if w := a.widthOf(c, panel, "staging"); w > 0 {
		narrow = w < fs(300)
	}
	panel.Children(func() {
		a.progressBanner(c)
		// The menu of the panel, on its heading and where it has no file.
		discardAll := func(m *ui.Menu) {
			if unlessItem(m.Item(locales.MenuDiscardAll()), either(why(len(unstaged) == 0, locales.OffNoDiscard()), why(a.busy, locales.OffBusy()))).Chosen() {
				a.later(func() { a.discard("", nil) })
			}
		}
		if len(clashing) > 0 {
			ui.Row(c).AlignItems(ui.Center).Padding(6, 8, 6, 12).MinHeight(fs(40)).FillWidth().Children(func() {
				ui.Text(c, locales.StagingClashing(len(clashing))).FontSize(fs(11)).Bold().TextColor(t.Danger).Grow(1).Shrink(1).MaxLines(1)
			})
			a.clashes.Selected = &a.clashRow
			a.clashes.Key = func(i int) any { return clashing[i].Path }
			a.clashes.Label = func(i int) string { return clashing[i].Path }
			a.inList(c).Grow(1).FillWidth().Children(func() {
				ui.List(c.Key("clashing"), &a.clashes, len(clashing)).Fill().Padding(0, listInset).Label(locales.StagingClashing(len(clashing))).
					Rows(func(row ui.ListRow) {
						e := clashing[row.Index]
						line := a.fileLine(row, e.Unstaged, e.Path, nil)
						if line.RowClicked() {
							a.unstagedRow, a.stagedRow = -1, -1
							a.openChange(e, false)
						}
						line.ContextMenu(func(m *ui.Menu) {
							// One side or the other, whole.
							if m.Item(a.takeWords(false)).Chosen() {
								a.later(func() { a.change(func() error { return a.repo.TakeSide(e.Path, false) }) })
							}
							if m.Item(a.takeWords(true)).Chosen() {
								a.later(func() { a.change(func() error { return a.repo.TakeSide(e.Path, true) }) })
							}
						})
					})
			})
			ui.Divider(c)
		}
		// In the middle of a merge or the like, what is not in conflict
		// is told so, and the files not staged show only if there are any.
		stagedTitle := locales.StagingStaged(len(staged))
		if a.doing.Kind != "" {
			stagedTitle = locales.StagingSettled(len(staged))
		}
		if a.doing.Kind == "" || len(unstaged) > 0 {
			section(locales.StagingUnstaged(len(unstaged)), locales.StagingStageAll(), "+", why(len(unstaged) == 0, locales.OffNoUnstaged()),
				func() { a.change(a.repo.StageAll) }).ContextMenu(discardAll)
			a.unstaged.Selected = &a.unstagedRow
			a.unstaged.Key = func(i int) any { return unstaged[i].Path }
			a.unstaged.Label = func(i int) string { return unstaged[i].Path }
			a.inList(c).Grow(1).FillWidth().ContextMenu(discardAll).Children(func() {
				ui.List(c.Key("unstaged"), &a.unstaged, len(unstaged)).Fill().Padding(0, listInset).Label(locales.StagingUnstaged(len(unstaged))).
					Rows(func(row ui.ListRow) {
						e := unstaged[row.Index]
						line := a.fileLine(row, e.Unstaged, e.Path, func() {
							if unless(row.Context, ui.Button(row.Context, "+").Shrink(0).Label(locales.StagingStage(e.Path)), why(a.busy, locales.OffBusy())).Clicked() {
								a.change(func() error { return a.repo.Stage(e.Path) })
							}
						})
						if line.RowClicked() {
							a.stagedRow, a.clashRow = -1, -1
							a.openChange(e, false)
						}
						line.ContextMenu(func(m *ui.Menu) {
							if e.Unstaged == 'U' {
								// In conflict: one side or the other, whole.
								if m.Item(a.takeWords(false)).Chosen() {
									a.later(func() { a.change(func() error { return a.repo.TakeSide(e.Path, false) }) })
								}
								if m.Item(a.takeWords(true)).Chosen() {
									a.later(func() { a.change(func() error { return a.repo.TakeSide(e.Path, true) }) })
								}
								return
							}
							if m.Item(locales.MenuDiscard(e.Path)).Chosen() {
								a.later(func() { a.discard(e.Path, []string{e.Path}) })
							}
							m.Separator()
							a.fileMenu(m, changedFile(e))
						})
					})
			})
			ui.Divider(c)
		}
		section(stagedTitle, locales.StagingUnstageAll(), "−", why(len(staged) == 0, locales.OffNoStaged()),
			func() { a.change(a.repo.UnstageAll) })
		a.staged.Selected = &a.stagedRow
		a.staged.Key = func(i int) any { return staged[i].Path }
		a.staged.Label = func(i int) string { return staged[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("staged"), &a.staged, len(staged)).Fill().Padding(0, listInset).Label(locales.StagingStaged(len(staged))).
				Rows(func(row ui.ListRow) {
					e := staged[row.Index]
					line := a.fileLine(row, e.Staged, e.Path, func() {
						if unless(row.Context, ui.Button(row.Context, "−").Shrink(0).Label(locales.StagingUnstage(e.Path)), why(a.busy, locales.OffBusy())).Clicked() {
							a.change(func() error { return a.repo.Unstage(e.Path) })
						}
					})
					if line.RowClicked() {
						a.unstagedRow, a.clashRow = -1, -1
						a.openChange(e, true)
					}
				})
		})
		ui.Divider(c)
		ui.Column(c).Padding(10, 12, 12, 12).Gap(8).FillWidth().Children(func() {
			if a.doing.Kind == "rebase" {
				if unless(c, ui.PrimaryButton(c, locales.RebaseContinue()).FillWidth(), a.cannotCommit()).Clicked() {
					a.later(a.continueRebase)
				}
				return
			}
			// Made higher by the bar over it: it grows up, into the files.
			high := a.grip(c, "message-grip", &a.messageHigh, 96, -1)
			// Written as Markdown is, which is how its body reads once
			// committed. The message is what the app has of it: set by
			// the app, it is written there; written there, it is the
			// app's.
			if a.messageIn == nil || a.message != a.messageWas {
				a.messageIn = newWriter(a.message)
			}
			// Not while a model writes it: that would be written over.
			a.writerView(c, "message", a.messageIn, locales.CommitMessage(), a.aiWriting, high, &a.messageRead)
			a.message = a.messageIn.text()
			a.messageWas = a.message
			if a.commitErr != "" {
				ui.Text(c, a.commitErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(8)
			}
			a.messageFromAINotes(c)
			a.identityLine(c)
			// Amending: what is staged joins the last commit, whose message
			// is offered when none is being written.
			if a.doing.Kind == "" && a.head != "" {
				// With what parts the changes into commits at its end: beside
				// the button that commits there is no room for it.
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Checkbox(c, &a.amend, locales.CommitAmend())
					ui.Spacer(c)
					a.splitFromAI(c)
				})
				if a.amend && a.pushed() {
					ui.Text(c, locales.AmendPushed()).FontSize(fs(12)).TextColor(t.Warning)
				}
				// The commit to amend is the last one as the box is ticked,
				// each time it is.
				switch {
				case !a.amend:
					a.amendOf = ""
					a.takeBackOffered()
				case !a.amendWas:
					a.amendOf = a.head
					a.takeBackOffered()
					if strings.TrimSpace(a.message) == "" {
						a.later(a.offerLastMessage)
					}
				}
				a.amendWas = a.amend
			}
			// As large as the button that comments on a request, with
			// the way to read what is written beside it: under them where
			// the panel has no room for it, as with the font of Ubuntu,
			// which is wider.
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				// With a merge or the like stopped halfway and no conflict
				// left, the commit is what concludes it, and says so.
				commit := locales.CommitButton()
				if a.doing.Kind != "" && a.doing.Kind != "rebase" && a.conflicts() == 0 {
					commit = locales.ProgressCommit()
				}
				if unless(c, ui.PrimaryButton(c, commit), a.cannotCommit()).Clicked() {
					a.commit()
				}
				a.messageFromAI(c)
			})
		})
	})
}

func (a *App) diffView(c *ui.Context) {
	of := a.open
	about := ""
	if of.oldPath != "" {
		about = locales.DiffRenamedFrom(of.oldPath)
	}
	ui.Column(c).Fill().Children(func() {
		a.viewBar(c, of.path, about, func() {
			if unless(c, ui.Button(c, locales.HistoryButton()), why(of.at.fresh, locales.OffFresh())).Clicked() {
				a.later(func() { a.showHistory(of.at) })
			}
			if unless(c, ui.Button(c, locales.BlameButton()), why(of.at.fresh, locales.OffFresh())).Clicked() {
				a.later(func() { a.showBlame(of.at) })
			}
		})
		a.diffBody(c)
	})
}

// diffSides says, over the two sides of the diff, what each is: as wide
// as the sides are.
func (a *App) diffSides(c *ui.Context) {
	of := a.open
	if of.before == "" {
		return
	}
	t := c.Theme()
	left := a.diff.SplitPercent
	if left == 0 {
		left = 50
	}
	ui.Row(c).FillWidth().Children(func() {
		side := func(text string, share float32, color ui.Color) {
			ui.Text(c, text).FontSize(fs(12)).TextColor(color).Padding(3, 12).Basis(0).Grow(share).Shrink(1).MaxLines(1)
		}
		side("− "+of.before, left, t.Danger)
		side("+ "+of.after, 100-left, t.Success)
	})
	ui.Divider(c)
}

// diffBody is the diff of the file opened, or why there is none.
func (a *App) diffBody(c *ui.Context) {
	t := c.Theme()
	switch {
	case a.open == nil: // closed by the button, in this frame
	case a.diff != nil:
		ui.Column(c).Grow(1).FillWidth().Children(func() {
			a.diffSides(c)
			a.linesBar(c)
			// Around the diff alone: what it observes is where the diff has it.
			view := ui.Column(c).Grow(1).FillWidth().ObserveInput(a.observeDiff)
			a.lines.width = view.Bounds().W
			if x, y, _ := view.PointerPosition(); a.lines.held {
				a.dragLines(x, y)
			}
			a.annotate()
			view.Children(func() { editor.DiffView(c, a.diff).Grow(1).FillWidth() })
			if words, diff := a.openFind, a.diff; words != "" {
				// Its editors built, it can find.
				a.openFind = ""
				a.later(func() { diff.Find(words) })
			}
		})
	default:
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
			switch {
			case a.diffErr != nil:
				ui.Text(c, a.diffErr.Error()).TextColor(t.Danger).Selectable()
			case a.diffLFS != nil:
				a.lfsView(c, a.diffLFS)
			case a.diffBinary:
				ui.Text(c, locales.DiffBinary()).TextColor(t.TextMuted)
			}
		})
	}
}
