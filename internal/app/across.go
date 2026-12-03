package app

import (
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/graph"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// The graph across: its commits side by side, the oldest to the left,
// each a column under the line that joins them, with the files it changed
// under it. What a file went through is read from left to right.

// lanesOf is how high the line of the graph laid across is.
func lanesOf(g *graph.Graph) float32 { return float32(min(g.Lanes(), maxLanes)+1) * laneW() }

// acrossW is how wide the column of a commit is.
func acrossW() float32 { return fs(230) }

// acrossState is what the graph laid across keeps: how far it is scrolled,
// the files of the commits it has shown, and those it is reading.
type acrossState struct {
	scroll ui.ScrollState
	files  map[string][]git.FileChange
	asked  map[string]bool
	// was is how far it was scrolled the frame before, and fast whether
	// it went more than a commit since.
	was  float32
	fast bool
	// aim is where a notch of the wheel is taking the commits, on its way.
	aim float32
	// lists is how far the files of a commit are scrolled, of those that
	// have many: only the files that show are built.
	lists map[string]*ui.ScrollState
	// bodies are their messages after the first line, read with them.
	bodies map[string]string
	// word is the commit whose message shows whole over the window, ""
	// for none: it grows from the frame it was opened from, wordFrom,
	// and goes back to it, wordGoing, once it came, wordCame.
	word                string
	wordFrom            ui.Rect
	wordCame, wordGoing bool
	placed              bool    // it was scrolled to where it begins
	to                  int     // the row to bring into view, -1 for none
	width               float32 // of what shows of it, as last drawn
	// lines is how high the lines of the graph show over the commits,
	// which the user drags: more of them than that scroll up and down.
	// above is how high the whole of it is over a file that shows.
	lines, above float32
	// settle is how many more times it is drawn before it rests where
	// it begins: its width is not known the first time, and changes as
	// the right panel gives its room.
	settle int
	// beside tells that the right panel showed beside it when it was
	// last drawn: the commit chosen is kept in view when the panel comes.
	beside bool
	// shown tells that the commit chosen is to be in view, as after the
	// arrows: no further than it takes, and smoothly.
	shown bool
}

// setAcross lays the graph across, or down again.
func (a *App) setAcross(on bool) {
	if a.sideways == on {
		return
	}
	a.sideways = on
	a.wide.placed, a.wide.to, a.wide.settle = false, a.chosen, 20
	a.keep()
	if !on {
		a.later(func() { a.scrollTo(a.chosen, ui.Center) })
	}
}

// acrossFiles are the files a commit changed, once read: asked for, they
// are read behind, and the graph is drawn again when they are.
func (a *App) acrossFiles(hash string) ([]git.FileChange, bool) {
	w := &a.wide
	if files, ok := w.files[hash]; ok {
		return files, true
	}
	if w.asked[hash] || w.fast {
		return nil, false
	}
	if w.asked == nil {
		w.asked, w.files, w.bodies = map[string]bool{}, map[string][]git.FileChange{}, map[string]string{}
	}
	w.asked[hash] = true
	a.Go(func() {
		d, err := a.repo.Detail(hash)
		a.Post(func() {
			if err != nil {
				delete(w.asked, hash) // asked again when it shows again
				return
			}
			w.files[hash], w.bodies[hash] = d.Files, strings.TrimSpace(d.Body)
		})
	})
	return nil, false
}

// acrossView is the graph laid across: the lines that join its commits,
// over the commits themselves, with a divider between them that is
// dragged. Only the columns that show are built, between two rooms as
// wide as those that do not.
func (a *App) acrossView(c *ui.Context) {
	t := c.Theme()
	w := &a.wide
	rows := min(a.offset()+len(a.commits), a.graph.Len())
	if rows == 0 {
		if !a.loaded {
			waiting(c, locales.GraphLoading())
			return
		}
		message(c, locales.GraphEmpty(), t.TextMuted)
		return
	}
	// The rows of the graph, the newest first, are its columns, the
	// oldest first: alone, those the search found, when it leaves the
	// others out.
	hits, filtering := a.shown()
	if filtering && len(hits) == 0 {
		message(c, locales.FindNone(), t.TextMuted)
		return
	}
	n := rows
	if filtering {
		n = len(hits)
	}
	row := func(col int) int {
		if filtering {
			return hits[len(hits)-1-col] + a.offset()
		}
		return rows - 1 - col
	}
	col := func(row int) int {
		if !filtering {
			return rows - 1 - row
		}
		if k, on := slices.BinarySearch(hits, row-a.offset()); on {
			return len(hits) - 1 - k
		}
		return -1
	}
	cw := acrossW()
	lanes := lanesOf(&a.graph)
	if w.lines <= 0 {
		w.lines = min(lanes, fs(200)) // all of them, when they are few
	}
	// Where it begins: at its newest, to the right, or at the commit
	// chosen, brought to the middle when the app chose it.
	// Not drawn yet, it is as wide as the graph laid down was: all its
	// columns that show are there the first time, not after.
	if w.width <= 0 {
		w.width = a.widths["graph"]
	}
	if !w.placed && w.width > 0 {
		w.placed = true
		if w.to < 0 {
			w.scroll.X = max(float32(n)*cw-w.width, 0)
		}
	}
	// And it is put there again while its width settles, as when the
	// right panel gives its room: it does not jump once that is done.
	if w.settle > 0 && w.to < 0 {
		if w.settle--; a.commitAt(a.chosen) != nil || a.onWIP() {
			w.to = a.chosen
		} else {
			w.scroll.X = max(float32(n)*cw-w.width, 0)
		}
		c.AnimationFrame()
	}
	if k := col(w.to); w.to >= 0 && w.width > 0 {
		w.to = -1
		if x := min(max(float32(k)*cw-(w.width-cw)/2, 0), max(float32(n)*cw-w.width, 0)); k >= 0 && w.settle > 0 {
			w.scroll.X = x // where it begins, at once
		} else if k >= 0 && abs(x-w.scroll.X) > acrossFar*w.width {
			w.scroll.X = x // far, it is there at once, as down the graph
		} else if k >= 0 {
			w.scroll.ScrollTo(x, 0, ui.Smooth) // as a search goes to what it found
		}
	}
	// The right panel come, it has less room, and the commit chosen may be
	// under it: it is brought into what is left, before the panel is
	// there, and again once the room is what it will be.
	// where is how far it is to be scrolled for the commit chosen to be in
	// view in a width, and whether that is further than it is.
	where := func(width float32) (float32, bool) {
		k := col(a.chosen)
		if k < 0 || width <= 0 {
			return 0, false
		}
		switch left := float32(k) * cw; {
		case left < w.scroll.X:
			return left, true
		case left+cw > w.scroll.X+width:
			return left + cw - width, true
		}
		return 0, false
	}
	// As the room changes, it follows at once: the room does it smoothly.
	inView := func(width float32) {
		if x, moves := where(width); moves {
			w.scroll.X = x
		}
	}
	// Chosen with the arrows, out of view, it comes into it smoothly.
	if w.shown {
		w.shown = false
		if x, moves := where(w.width); moves && w.settle == 0 {
			w.scroll.ScrollTo(x, 0, ui.Smooth)
		}
	}
	if beside := !a.rightHidden(); beside != w.beside {
		if w.beside = beside; beside && w.settle == 0 {
			inView(w.width - a.widths["right"] - 1)
		}
	}
	// Going by fast, the commits are not read: they are gone before they
	// would show, and those it comes to are read sooner for it.
	if w.fast = abs(w.scroll.X-w.was) > cw; w.fast {
		c.AnimationFrame() // at rest, those that show are
	}
	w.was = w.scroll.X
	first := max(int(w.scroll.X/cw)-1, 0)
	last := min(first+int(w.width/cw)+3, n)
	// The old are to the left: near the oldest commit read, more are, and
	// all of them for what is searched.
	if a.more && (a.searching() || a.awaited()) {
		a.wantAll()
	} else if a.more && first < a.commitsNear() {
		a.wantMore()
	}
	// A notch of a wheel glides there, as it does down the graph, a notch
	// more going on from where the last was going; a touchpad's moves
	// follow the fingers already.
	sideways := func(ev ui.InputEvent, d float32) {
		from := w.scroll.X
		if w.scroll.Scrolling() {
			from = w.aim
		}
		to := min(max(from+d, 0), max(float32(n)*cw-w.width, 0))
		if ev.Precise {
			w.scroll.X = to
			return
		}
		w.aim = to
		w.scroll.ScrollTo(to, 0, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
	}
	// Over the commits the wheel goes through time, as down the graph:
	// down is toward the old, which are to the left.
	through := func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || abs(ev.DY) <= abs(ev.DX) || ev.Mods&ui.Shift != 0 {
			return false
		}
		sideways(ev, -ev.DY)
		return true
	}
	// Over the lines it goes up and down them, when there are more than
	// show: sideways they go only as the commits do, which a touchpad or
	// Shift says.
	along := func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind != ui.InputScroll:
			return false
		case ev.Mods&ui.Shift != 0 && ev.DX == 0:
			sideways(ev, ev.DY)
		case abs(ev.DX) > abs(ev.DY):
			sideways(ev, ev.DX)
		default:
			return false
		}
		return true
	}
	ui.SplitVertical(c.Key("across-split"), &w.lines, func() {
		ui.Scroll(c.Key("across-lines")).Fill().HandleInput(along).Children(func() {
			// Each row of the graph, turned a quarter, so that what was
			// above is to the right: where its column is.
			ui.Box(c).Height(lanes).FillWidth().Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
				// As many steps as fit a column, as close as in a row: an
				// even number, so that the next starts on the same foot.
				steps := 2 * max(int(cw*stepsPerRow/rowH()/2+0.5), 1)
				p.Clip(r, 0, func() {
					for k := first; k < last; k++ {
						i := row(k)
						cm := a.commitAt(i)
						lk := rowLook{dots: a.Settings.DotNodes(), lines: a.Settings.PlainLines(), hollow: cm == nil, steps: steps}
						if cm != nil {
							lk.merge, lk.seed = len(cm.Parents) > 1, cm.Hash
						}
						x := r.X + float32(k)*cw - w.scroll.X
						p.Transform(ui.Rotation(90), x+cw, r.Y, func() {
							drawRow(p, ui.Rect{X: x + cw, Y: r.Y, W: lanes, H: cw}, &a.graph, i, lk, a.color)
						})
					}
				})
			})
		})
	}, func() {
		over := ui.ScrollHorizontal(c.Key("across")).Fill().TrackScroll(&w.scroll)
		// Not laid out yet, it has no width to go by: the last one stands.
		if b := over.Bounds(); b.W > 0 && b.W != w.width {
			if w.settle == 0 {
				inView(b.W)
			}
			w.width = b.W
			c.AnimationFrame()
		}
		over.Children(func() {
			ui.Row(c).Width(float32(n) * cw).FillHeight().AlignItems(ui.Stretch).Children(func() {
				ui.Box(c).Width(float32(first) * cw).Shrink(0)
				for k := first; k < last; k++ {
					a.acrossColumn(c, row(k), through)
				}
				ui.Box(c).Width(float32(n-last) * cw).Shrink(0)
			})
		})
	}).Fill()
	// The arrows go from a commit to the one beside it.
	if !c.FocusTakesText() && !a.settingsUI && a.open == nil {
		step := 0
		switch {
		case c.Shortcut(0, ui.KeyLeft):
			step = -1
		case c.Shortcut(0, ui.KeyRight):
			step = 1
		}
		if k := col(a.chosen) + step; step != 0 && col(a.chosen) >= 0 && k >= 0 && k < n {
			to := row(k)
			a.later(func() { a.acrossChoose(to, 0) })
		}
	}
}

// acrossChoose chooses the commit of a row, as a click on it does in the
// graph laid down: alone, or, with Cmd, with those chosen already.
func (a *App) acrossChoose(row int, mods ui.Modifiers) {
	cm := a.commitAt(row)
	if from, on := a.rowOf[a.first]; mods&ui.Shift != 0 && cm != nil && on {
		// All from the one chosen first to this one, of those that show.
		hits, filtering := a.shown()
		a.picks.Clear()
		for r := min(from+a.offset(), row); r <= max(from+a.offset(), row); r++ {
			if _, found := slices.BinarySearch(hits, r-a.offset()); filtering && !found {
				continue
			}
			if at := a.commitAt(r); at != nil {
				a.picks.Add(at.Hash)
			}
		}
	} else if mods&ui.Cmd != 0 && cm != nil {
		// With the one chosen before, which is of them from now on.
		if was := a.commitAt(a.chosen); was != nil && a.picks.Len() == 0 {
			a.picks.Add(was.Hash)
		}
		if a.picks.Has(cm.Hash) {
			a.picks.Remove(cm.Hash)
		} else {
			a.picks.Add(cm.Hash)
		}
	} else {
		a.picks.Clear()
		if cm != nil {
			a.picks.Add(cm.Hash)
		}
	}
	a.sideFocus = false
	a.viewing, a.peek = nil, ""
	a.chosen = row
	a.wide.shown = true
	if a.picks.Len() <= 1 {
		a.first = ""
		if cm != nil {
			a.first = cm.Hash
		}
	}
	a.showDetail()
}

// acrossColumn is a commit of the graph laid across: what it is, and the
// files it changed.
func (a *App) acrossColumn(c *ui.Context, i int, through func(ui.InputEvent) bool) {
	t := c.Theme()
	cm := a.commitAt(i)
	key := wipKey
	if cm != nil {
		key = cm.Hash
	}
	cc := c.Key("col-" + key)
	chosen := i == a.chosen || cm != nil && a.picks.Has(cm.Hash)
	box := ui.Column(cc).Width(acrossW()).Shrink(0).FillHeight()
	if _, filtering := a.shown(); !filtering && a.searching() && !a.isFound(i) {
		box.Opacity(0.35) // what the search did not find stands back
	}
	box.Children(func() {
		// Above its files the wheel goes through time wherever the pointer
		// is, between the commits as over them: the columns touch, and a
		// line parts what is the commits' from what is the files'. Only
		// over a message that does not all show is the wheel the message's.
		reads := false
		head := ui.Column(cc.Key("head")).FillWidth().Shrink(0).Padding(6, 0, 0, 0).HandleInput(func(ev ui.InputEvent) bool {
			return !reads && through(ev)
		})
		head.Children(func() {
			// What it is: pressed, it is chosen.
			edge, back := t.Border, theme.Mix(t.Background, t.Text, 0.04)
			if chosen {
				edge, back = a.look.ui.Accent, theme.Mix(t.Background, a.look.ui.Accent, 0.14)
			}
			card := ui.Column(cc).Margin(0, 5).Padding(8, 10).Gap(4).Height(fs(104)).Shrink(0).Radius(8).Border(1, edge).Background(back).
				Role(ui.RoleButton).Cursor(ui.CursorPointer).Clip()
			if cm == nil {
				card.Label(locales.WipTitle())
			} else {
				card.Label(cm.Subject)
				many := a.chosenCommits()
				card.ContextMenu(func(m *ui.Menu) {
					if slices.Contains(many, cm.Hash) {
						a.commitsMenu(m, many)
						return
					}
					a.commitMenu(cc, m, cm)
				})
			}
			card.Children(func() {
				if cm == nil {
					ui.Text(cc, locales.WipTitle()).Italic().Bold().SingleLine()
					ui.Text(cc, locales.WipFiles(len(a.status))).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine()
					return
				}
				query := ""
				if a.isFound(i) {
					query = a.search.of
				}
				swell := a.swell(cc, i)
				found(cc, cm.Subject, query, false, swell).Bold().MaxLines(2)
				ui.Row(cc).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
					found(cc, cm.Author, query, false, swell).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
					ui.Text(cc, cm.When.Format("2006-01-02")).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0).SingleLine()
					ui.Spacer(cc)
					found(cc, cm.Hash[:7], query, true, swell).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0).SingleLine()
				})
				if refs := a.refsAt[cm.Hash]; len(refs) > 0 {
					names := make([]string, len(refs))
					for k, ref := range refs {
						names[k] = ref.Name
					}
					found(cc, strings.Join(names, "  "), query, false, swell).FontSize(fs(11)).TextColor(a.look.ui.Accent).SingleLine()
				}
			})
			if card.Clicked() {
				mods := card.ClickModifiers()
				a.later(func() { a.acrossChoose(i, mods) })
			}
			acrossParting(cc)
			reads = a.acrossMessage(cc, i, cm)
			acrossParting(cc)
		})
		a.acrossList(cc, i, cm)
	})
}

// acrossMessageH is how high the frame of a commit's message is: the same
// under every commit, the files under them beginning level.
func acrossMessageH() float32 { return fs(84) }

// acrossWhole is the whole message of a commit: its first paragraph,
// which git has as its subject however long, and what is after it, once
// read.
func (a *App) acrossWhole(cm *git.Commit) string {
	if body := a.wide.bodies[cm.Hash]; body != "" {
		return cm.Subject + "\n\n" + body
	}
	return cm.Subject
}

// acrossMessage is the whole message of a commit, in a frame under what
// it is: over it only as much of its subject shows as there is room for.
// The wheel over it scrolls it, when there is more of it than shows:
// else it goes along the commits, as over what is above it. Pressed, the
// whole message shows over the window, which a mark says as the pointer
// is over it.
func (a *App) acrossMessage(c *ui.Context, i int, cm *git.Commit) (reads bool) {
	t := c.Theme()
	if cm == nil {
		// What is not committed has no message yet: its room is kept.
		ui.Box(c).Height(acrossMessageH()).Margin(6, 5, 0, 5).Shrink(0)
		return false
	}
	w := &a.wide
	a.acrossFiles(cm.Hash) // its message is read with them
	box := ui.Column(c.Key("message")).Height(acrossMessageH()).Shrink(0).Margin(6, 5, 0, 5).Radius(6).Clip().Border(1, t.Border).
		Role(ui.RoleButton).Cursor(ui.CursorPointer).Label(locales.AcrossMessage()).Tooltip(locales.AcrossMessageTooltip())
	box.Children(func() {
		scroll := ui.Scroll(c.Key("text")).Fill().Padding(6, 8)
		var text ui.Element
		scroll.Children(func() {
			text = ui.Text(c, a.acrossWhole(cm)).FontSize(fs(12))
		})
		// More of it than shows, the wheel over it is its own.
		reads = text.Bounds().H > acrossMessageH()-12 && box.Hovered()
		if box.Hovered() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
				ui.Icon(c, iconPress).FontSize(fs(40)).TextColor(t.Text).Opacity(0.22)
			})
		}
	})
	if box.Clicked() {
		w.word, w.wordFrom, w.wordCame, w.wordGoing = cm.Hash, box.Bounds(), false, false
	}
	return reads
}

// acrossParting is the line under a part of the commits laid across: it
// goes on from a column to the next, from one side to the other.
func acrossParting(c *ui.Context) {
	ui.Box(c).Height(1).FillWidth().Shrink(0).Margin(6, 0, 0, 0).Background(c.Theme().Border)
}

// acrossWord is the whole message of a commit, over the window: it grows
// from the frame it was opened from, and goes back to it. As large for
// every commit, a message longer than it scrolls.
func (a *App) acrossWord(c *ui.Context) {
	w := &a.wide
	if w.word == "" {
		return
	}
	i, ok := a.rowOf[w.word]
	if !ok || i >= len(a.commits) || !a.sideways {
		w.word = ""
		return
	}
	cm := &a.commits[i]
	t := c.Theme()
	open := true
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		to := float32(1)
		if !w.wordCame || w.wordGoing {
			to = 0 // it begins, and ends, as its frame
		}
		if !w.wordCame {
			w.wordCame = true
			c.AnimationFrame()
		}
		k := panel.Animate("grown", to, 180*time.Millisecond)
		if w.wordGoing && k <= 0.01 {
			a.later(func() { w.word = "" })
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4*k))
		wide, high := c.Size()
		panel.Width(fs(560)).Height(fs(420)).MaxWidth(wide-40).MaxHeight(high-40).
			Padding(16).Gap(10).Radius(10).Background(t.Background).Border(1, t.Border).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3*k)).Label(locales.AcrossMessage())
		if b, from := panel.Bounds(), w.wordFrom; b.W > 0 && b.H > 0 && from.W > 0 {
			sx, sy := from.W/b.W, from.H/b.H
			panel.TransformOrigin(0.5, 0.5).
				Translate((from.X+from.W/2-b.X-b.W/2)*(1-k), (from.Y+from.H/2-b.Y-b.H/2)*(1-k)).
				Scale(sx+(1-sx)*k, sy+(1-sy)*k).Opacity(min(k*2, 1))
		} else {
			panel.Opacity(0) // not measured yet
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Shrink(0).Children(func() {
			ui.Text(c, cm.Author).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
			ui.Text(c, cm.When.Format("2006-01-02 15:04")).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0).SingleLine()
			ui.Spacer(c)
			ui.Text(c, cm.Hash[:7]).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0).Selectable()
		})
		ui.Box(c).Height(1).FillWidth().Shrink(0).Background(t.Border)
		// All of it scrolls: a subject may be the whole of a long message.
		ui.Scroll(c.Key("whole")).Grow(1).Basis(0).FillWidth().Children(func() {
			ui.Text(c, a.acrossWhole(cm)).FontSize(fs(13)).Selectable()
		})
	})
	if !open {
		w.wordGoing = true
	}
}

// acrossList is the files a commit changed, under it: each after the
// letter of what the commit did to it. Pressed, a file shows under the
// graph as the commit changed it. A commit may change thousands: only
// those that show are built, between two rooms as high as the others.
func (a *App) acrossList(c *ui.Context, i int, cm *git.Commit) {
	t := c.Theme()
	type entry struct {
		status   byte
		path     string
		open     func()
		openedAs fileAt
	}
	var changed []git.FileChange
	n, read, key := len(a.status), true, wipKey
	if cm != nil {
		changed, read = a.acrossFiles(cm.Hash)
		n, key = len(changed), cm.Hash
	}
	at := func(k int) entry {
		if cm == nil {
			e := a.status[k]
			status, staged := e.Unstaged, false
			if status == 0 {
				status, staged = e.Staged, true
			}
			return entry{status, e.Path, func() { a.acrossChoose(i, 0); a.openChange(e, staged) }, changedFile(e)}
		}
		fc := changed[k]
		return entry{fc.Status, fc.Path, func() {
			a.acrossChoose(i, 0)
			a.openFileOf(cm.Hash, cm.Parents, fc)
		}, commitFile(cm.Hash, fc)}
	}
	// Over the files the wheel is theirs, as under the commits compared:
	// where the pointer is tells what it scrolls, and nothing else does.
	list := ui.Scroll(c.Key("files")).Grow(1).Basis(0).FillWidth().Padding(6, 5, 8, 5)
	high := fs(22)
	first, last := 0, n
	if n > acrossFilesAtOnce {
		w := &a.wide
		if w.lists == nil {
			w.lists = map[string]*ui.ScrollState{}
		}
		state := w.lists[key]
		if state == nil {
			state = &ui.ScrollState{}
			w.lists[key] = state
		}
		list.TrackScroll(state)
		shows := list.Bounds().H
		if shows <= 0 {
			shows = high * acrossFilesAtOnce // not measured yet
		}
		first = min(max(int(state.Y/high)-4, 0), n)
		last = min(first+int(shows/high)+10, n)
	}
	list.Children(func() {
		if !read {
			ui.Row(c).Padding(6, 8).Children(func() { turning(c, t.TextMuted) })
			return
		}
		if first > 0 {
			ui.Box(c.Key("above")).Height(float32(first) * high).Shrink(0)
		}
		for k := first; k < last; k++ {
			f := at(k)
			fc := c.Key(f.path)
			color := a.statusColor(t, f.status)
			line := ui.Row(fc).Height(high).Shrink(0).Padding(0, 6).Gap(6).Radius(5).AlignItems(ui.Center).FillWidth().Role(ui.RoleButton).Label(f.path).Tooltip(f.path).Cursor(ui.CursorPointer)
			switch {
			case a.open != nil && a.open.at == f.openedAs:
				line.Background(theme.Mix(t.Background, a.look.ui.Accent, 0.22))
			case line.Hovered():
				line.Background(theme.Mix(t.Background, t.Text, 0.07))
			}
			line.Children(func() {
				ui.Text(fc, string(f.status)).Font(mono()).Bold().FontSize(fs(11)).TextColor(color).Width(fs(10)).Shrink(0)
				// Its name, which is what it is known by, then where it is.
				ui.Text(fc, path.Base(f.path)).FontSize(fs(12)).SingleLine().Shrink(0)
				if dir := path.Dir(f.path); dir != "." {
					ui.Text(fc, dir).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine().Shrink(1)
				}
			})
			if line.Clicked() {
				a.later(f.open)
			}
		}
		if last < n {
			ui.Box(c.Key("below")).Height(float32(n-last) * high).Shrink(0)
		}
	})
}

// acrossFar is how many times its width away a commit gone to is far: the
// graph does not glide there past all those between.
const acrossFar = 2.5

// acrossFilesAtOnce is how many files of a commit are built whether they
// show or not: more than that, only those that show are.
const acrossFilesAtOnce = 60
