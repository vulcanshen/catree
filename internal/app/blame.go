package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A blame is the lines of a file under the commits that wrote them last,
// the newest commit first, over what the commit selected did to the file.
// It replaces the graph.
type blame struct {
	file   fileAt
	rev    string // the commit the file is read at, "" for the work tree
	lines  []git.BlameLine
	groups []blameGroup
	rows   []blameRow
	err    error
	loaded bool
	list   ui.ListState
	row    int
	shown  int // the group whose diff shows, -1 for none
}

// A blameGroup is a commit and the lines of the file that are its own, in
// the file's order.
type blameGroup struct {
	git.BlameLine // the commit: its Text is not used
	lines         []int
}

// A blameRow is a row of the list: a commit, or one of its lines.
type blameRow struct {
	group int
	line  int // of the file, -1 for the commit itself
}

// showBlame shows who wrote each line of a file: of what it was before,
// when it is deleted there.
func (a *App) showBlame(f fileAt) {
	a.closeDiff()
	rev := f.rev
	if f.gone {
		rev = "HEAD"
		if f.rev != "" {
			rev = f.rev + "^"
		}
	}
	b := &blame{file: f, rev: rev, row: -1, shown: -1}
	a.blame = b
	a.Go(func() {
		lines, err := a.repo.Blame(rev, f.path)
		a.Post(func() {
			if a.blame != b {
				return
			}
			b.lines, b.err, b.loaded = lines, err, true
			b.group(a.rowOf)
			if len(b.rows) > 0 {
				b.row = 0
				b.list.Choose(0)
				a.openBlamed(0)
			}
		})
	})
}

// group puts the lines under their commits: what is not committed yet
// first, then the commits from the newest: in the order of the graph,
// which has their rows, for those it shows, and by their dates.
func (b *blame) group(rowOf map[string]int) {
	at := map[string]int{}
	for i, l := range b.lines {
		g, ok := at[l.Hash]
		if !ok {
			g = len(b.groups)
			at[l.Hash] = g
			b.groups = append(b.groups, blameGroup{BlameLine: l})
		}
		b.groups[g].lines = append(b.groups[g].lines, i)
	}
	slices.SortStableFunc(b.groups, func(x, y blameGroup) int {
		switch {
		case x.Hash == "" || y.Hash == "":
			return len(x.Hash) - len(y.Hash)
		default:
			if at, ok := rowOf[x.Hash]; ok {
				if to, ok := rowOf[y.Hash]; ok {
					return at - to
				}
			}
			return y.When.Compare(x.When)
		}
	})
	for g, grp := range b.groups {
		b.rows = append(b.rows, blameRow{g, -1})
		for _, i := range grp.lines {
			b.rows = append(b.rows, blameRow{g, i})
		}
	}
}

// openBlamed shows, under the blame, what the commit of a row did to the
// file, and selects the commit, for the right panel to show it.
func (a *App) openBlamed(row int) {
	b := a.blame
	if b == nil || row < 0 || row >= len(b.rows) || b.rows[row].group == b.shown {
		return
	}
	b.shown = b.rows[row].group
	g := b.groups[b.shown]
	a.openEntry = nil
	if g.Hash == "" {
		// Not committed yet: the work tree against the last commit.
		path, head := b.file.path, a.head
		a.openDiff(openFile{path: path, at: b.file, before: locales.DiffLastCommit(), after: locales.DiffWorkFile()},
			func() (before, after string, binary bool, err error) {
				var binBefore, binAfter bool
				if head != "" {
					before, binBefore, _ = a.repo.File(head, path)
				}
				after, binAfter, err = a.repo.WorkFile(path)
				return before, after, binBefore || binAfter, err
			})
		return
	}
	of := openFile{path: g.Path, at: b.file, before: locales.DiffBeforeCommit(), after: locales.DiffAtCommit(g.Hash[:7])}
	if g.PrevPath != g.Path {
		of.oldPath = g.PrevPath
	}
	a.openDiff(of, func() (before, after string, binary bool, err error) {
		var binBefore, binAfter bool
		if g.Prev != "" {
			before, binBefore, err = a.repo.File(g.Prev, g.PrevPath)
		}
		if err == nil {
			after, binAfter, err = a.repo.File(g.Hash, g.Path)
		}
		return before, after, binBefore || binAfter, err
	})
	a.pick(g.Hash)
}

func (a *App) blameView(c *ui.Context) {
	t := c.Theme()
	b := a.blame
	what := locales.BlameNow()
	switch {
	case b.file.gone:
		what = locales.BlameBefore()
	case b.rev != "":
		what = locales.BlameAt(b.rev[:min(7, len(b.rev))])
	}
	ui.Column(c).Fill().Children(func() {
		a.viewBar(c, b.file.path, locales.BlameAbout(what), func() {
			if ui.Button(c, locales.HistoryButton()).Clicked() {
				a.later(func() { a.showHistory(b.file) })
			}
		})
		switch {
		case b.err != nil:
			message(c, b.err.Error(), t.Danger)
		case !b.loaded:
			message(c, locales.BlameLoading(), t.TextMuted)
		case len(b.lines) == 0:
			message(c, locales.BlameEmpty(), t.TextMuted)
		default:
			ui.SplitVerticalPercent(c, &a.historyPct,
				func() { a.inList(c).Fill().Children(func() { a.blameList(c) }) },
				func() { a.diffBody(c) },
			).SplitReset(defaultHistoryPct).Grow(1).FillWidth()
		}
	})
}

func (a *App) blameList(c *ui.Context) {
	t := c.Theme()
	b := a.blame
	b.list.Selected = &b.row
	b.list.Label = func(i int) string {
		if r := b.rows[i]; r.line >= 0 {
			return b.lines[r.line].Text
		}
		return b.groups[b.rows[i].group].Subject
	}
	digits := fs(float32(len(strconv.Itoa(len(b.lines))))*8 + 6)
	list := ui.List(c.Key("blame"), &b.list, len(b.rows)).Fill().Padding(2, listInset).Label(locales.BlameLabel())
	list.Rows(func(row ui.ListRow) {
		rc, r := row.Context, b.rows[row.Index]
		g := b.groups[r.group]
		muted := t.TextMuted
		if row.Selected() {
			muted = t.AccentText
		}
		line := ui.Row(rc).Height(rowH()).AlignItems(ui.Center).Gap(8).Padding(0, 12)
		if g.Hash != "" {
			line.ContextMenu(func(m *ui.Menu) {
				if _, ok := a.rowOf[g.Hash]; ok && m.Item(locales.MenuShowInGraph()).Chosen() {
					a.later(func() { a.reveal(g.Hash) })
				}
				if m.Item(locales.MenuCopySHA()).Chosen() {
					rc.WriteClipboard(g.Hash)
				}
			})
		}
		if r.line >= 0 {
			// A line of the commit over it: its number in the file, and itself.
			line.Children(func() {
				ui.Text(rc, strconv.Itoa(r.line+1)).Font(mono()).FontSize(fs(12)).Width(fs(24) + digits).Shrink(0).
					TextAlign(ui.End).MaxLines(1).TextColor(muted)
				ui.Text(rc, strings.ReplaceAll(b.lines[r.line].Text, "\t", "    ")).Font(mono()).FontSize(fs(12.5)).
					Grow(1).Shrink(1).MaxLines(1).PreserveSpaces()
			})
			return
		}
		if !row.Selected() {
			line.Background(theme.Mix(t.Background, t.Text, 0.06)) // a commit stands out of its lines
		}
		line.Children(func() {
			if g.Hash == "" {
				ui.Text(rc, locales.BlameUncommitted()).Bold().Italic().Grow(1).Shrink(1).MaxLines(1)
			} else {
				ui.Text(rc, g.Subject).Bold().Grow(1).Shrink(1).MaxLines(1)
				ui.Row(rc).Width(fs(130)).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
					a.avatar(rc, g.Author, g.Email, g.Hash, fs(16))
					ui.Text(rc, g.Author).Grow(1).Shrink(1).Basis(0).SingleLine().TextColor(muted)
				})
				ui.Text(rc, g.When.Format("2006-01-02")).Width(fs(86)).MaxLines(1).TextColor(muted)
				ui.Text(rc, g.Hash[:7]).Font(mono()).FontSize(fs(12)).Width(fs(64)).MaxLines(1).TextColor(muted)
			}
			ui.Text(rc, locales.BlameLines(len(g.lines))).FontSize(fs(12)).Width(fs(48)).TextAlign(ui.End).MaxLines(1).
				TextColor(muted)
		})
	})
	if list.Changed() {
		a.later(func() { a.openBlamed(b.row) })
	}
}
