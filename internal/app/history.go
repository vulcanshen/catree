package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// A fileAt is a file as it is at a commit, or in the work tree for "".
type fileAt struct {
	path  string
	rev   string
	fresh bool // not committed yet: it has no history
	gone  bool // deleted there
}

// commitFile is a file a commit changed, as the commit left it.
func commitFile(hash string, fc git.FileChange) fileAt {
	return fileAt{path: fc.Path, rev: hash, gone: fc.Status == 'D'}
}

// changedFile is a file with changes not committed.
func changedFile(e git.StatusEntry) fileAt {
	if e.OldPath != "" {
		// Renamed since: its history is under the name it was committed with.
		return fileAt{path: e.OldPath, rev: "HEAD"}
	}
	return fileAt{
		path:  e.Path,
		fresh: e.Unstaged == '?' || e.Staged == 'A',
		gone:  e.Unstaged == 'D' || e.Staged == 'D',
	}
}

// fileMenu adds to a file's menu what shows where it comes from.
func (a *App) fileMenu(m *ui.Menu, f fileAt) {
	if unlessItem(m.Item(locales.MenuFileHistory()), why(f.fresh, locales.OffFresh())).Chosen() {
		a.later(func() { a.showHistory(f) })
	}
	if unlessItem(m.Item(locales.MenuBlame()), why(f.fresh, locales.OffFresh())).Chosen() {
		a.later(func() { a.showBlame(f) })
	}
}

// A history is the commits that changed a file, which replace the graph,
// over the diff of the one selected.
type history struct {
	file   fileAt
	revs   []git.FileRev
	err    error
	loaded bool
	list   ui.ListState
	row    int
	// pending: the first of revs is no commit, but what the file has that
	// is not committed yet.
	pending bool
}

// uncommitted reports whether a file has changes not committed.
func (a *App) uncommitted(path string) bool {
	for _, e := range a.status {
		if e.Path == path || e.OldPath == path {
			return true
		}
	}
	return false
}

// showHistory shows the commits that changed a file: all those of the
// branch checked out when the file is still there, else those before the
// commit the file is seen at.
func (a *App) showHistory(f fileAt) {
	a.closeDiff()
	h := &history{file: f, row: -1}
	a.history = h
	a.Go(func() {
		from := f.rev
		if from != "" && a.repo.Has("HEAD", f.path) {
			from = ""
		}
		revs, err := a.repo.FileLog(from, f.path)
		a.Post(func() {
			if a.history != h {
				return
			}
			// Seen from the branch checked out, what the file has that
			// is not committed yet comes before its commits.
			if from == "" && err == nil && a.uncommitted(f.path) {
				revs = append([]git.FileRev{{FileChange: git.FileChange{Path: f.path, Status: 'M'}}}, revs...)
				h.pending = true
			}
			h.revs, h.err, h.loaded = revs, err, true
			if len(revs) > 0 {
				h.row = 0
				h.list.Choose(0)
				a.openRev(0)
			}
		})
	})
}

// openRev shows what a commit of the history did to the file, and
// selects the commit, for the right panel to show it.
func (a *App) openRev(i int) {
	h := a.history
	if h == nil || i < 0 || i >= len(h.revs) {
		return
	}
	rev := h.revs[i]
	a.openEntry = nil
	if rev.Hash == "" {
		// Not committed yet: the file against the last commit.
		path, head := rev.Path, a.head
		a.openDiff(openFile{path: path, at: h.file, before: locales.DiffLastCommit(), after: locales.DiffWorkFile()},
			func() (before, after string, binary bool, err error) {
				var binBefore, binAfter bool
				if head != "" {
					before, binBefore, _ = a.repo.File(head, path)
				}
				// Deleted, it has nothing now.
				after, binAfter, _ = a.repo.WorkFile(path)
				return before, after, binBefore || binAfter, nil
			})
		return
	}
	a.openDiff(openFile{path: rev.Path, oldPath: rev.OldPath, at: commitFile(rev.Hash, rev.FileChange),
		before: locales.DiffBeforeCommit(), after: locales.DiffAtCommit(rev.Hash[:7])},
		func() (before, after string, binary bool, err error) {
			var binBefore, binAfter bool
			if rev.Status != 'A' && len(rev.Parents) > 0 {
				path := rev.Path
				if rev.OldPath != "" {
					path = rev.OldPath
				}
				before, binBefore, err = a.repo.File(rev.Parents[0], path)
			}
			if err == nil && rev.Status != 'D' {
				after, binAfter, err = a.repo.File(rev.Hash, rev.Path)
			}
			return before, after, binBefore || binAfter, err
		})
	a.pick(rev.Hash)
}

// pick selects a commit in the graph, which another view covers, so that
// the right panel shows it.
func (a *App) pick(hash string) {
	if i, ok := a.rowOf[hash]; ok {
		a.choose(i + a.offset())
		a.scrollTo(a.chosen, ui.Center)
		a.showDetail()
	}
}

// viewBar is the bar over a view that replaces the graph: the way back,
// what the view is of, and what more builds at its end.
func (a *App) viewBar(c *ui.Context, title, about string, more func()) {
	ui.Row(c).Padding(6, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
		a.sideButton(c)
		if ui.Button(c, a.backWord()).Clicked() {
			a.later(a.closeDiff)
		}
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, title).Bold().MaxLines(1)
			if about != "" {
				ui.Text(c, about).FontSize(fs(12)).TextColor(c.Theme().TextMuted).MaxLines(1)
			}
		})
		if more != nil {
			more()
		}
	})
	ui.Divider(c)
}

// message is what a view says in place of what it has not.
func message(c *ui.Context, text string, color ui.Color) {
	ui.Column(c).Fill().Center().Padding(24).Children(func() {
		ui.Text(c, text).TextColor(color).TextAlign(ui.Center).Selectable()
	})
}

func (a *App) historyView(c *ui.Context) {
	t := c.Theme()
	h := a.history
	about := ""
	if h.loaded && h.err == nil {
		n := len(h.revs)
		if h.pending {
			n--
		}
		about = locales.HistoryCount(n)
	}
	ui.Column(c).Fill().Children(func() {
		a.viewBar(c, h.file.path, about, func() {
			if unless(c, ui.Button(c, locales.BlameButton()), why(h.file.fresh, locales.OffFresh())).Clicked() {
				a.later(func() { a.showBlame(h.file) })
			}
		})
		switch {
		case h.err != nil:
			message(c, h.err.Error(), t.Danger)
			return
		case !h.loaded:
			waiting(c, locales.HistoryLoading())
			return
		case len(h.revs) == 0:
			message(c, locales.HistoryNone(), t.TextMuted)
			return
		}
		ui.SplitVerticalPercent(c, &a.historyPct,
			func() { a.inList(c).Fill().Children(func() { a.historyList(c) }) },
			func() { a.diffBody(c) },
		).SplitReset(defaultHistoryPct).Grow(1).FillWidth()
	})
}

func (a *App) historyList(c *ui.Context) {
	t := c.Theme()
	h := a.history
	h.list.Selected = &h.row
	h.list.Key = func(i int) any { return h.revs[i].Hash } // "" for what is not committed
	h.list.Label = func(i int) string { return h.revs[i].Subject }
	list := ui.List(c.Key("history"), &h.list, len(h.revs)).Fill().Padding(2, listInset).Label(locales.HistoryLabel())
	listW := a.widthOf(c, list, "history")
	rowW := listW - 2*listInset
	author, date, _ := columns(listW)
	list.Rows(func(row ui.ListRow) {
		rc, rev := row.Context, h.revs[row.Index]
		muted, status := t.TextMuted, a.statusColor(t, rev.Status)
		if row.Selected() {
			muted, status = t.AccentText, t.AccentText
		}
		line := ui.Row(rc).Height(rowH()).AlignItems(ui.Center).Gap(8).Padding(0, 12)
		if rowW > 0 {
			line.Width(rowW) // as the rows of the graph
		}
		if rev.Hash == "" {
			line.Children(func() {
				ui.Text(rc, string(rev.Status)).Font(mono()).Bold().Width(fs(12)).TextColor(status)
				ui.Text(rc, locales.BlameUncommitted()).Italic().Grow(1).Shrink(1).MaxLines(1)
			})
			return
		}
		line.ContextMenu(func(m *ui.Menu) {
			if _, ok := a.rowOf[rev.Hash]; ok && m.Item(locales.MenuShowInGraph()).Chosen() {
				a.later(func() { a.reveal(rev.Hash) })
			}
			if m.Item(locales.MenuCopySHA()).Chosen() {
				rc.WriteClipboard(rev.Hash)
			}
		})
		line.Children(func() {
			ui.Text(rc, string(rev.Status)).Font(mono()).Bold().Width(fs(12)).TextColor(status)
			ui.Text(rc, rev.Subject).Basis(0).Grow(1).Shrink(1).SingleLine()
			if rev.OldPath != "" {
				ui.Text(rc, locales.DiffRenamedFrom(rev.OldPath)).FontSize(fs(12)).Shrink(2).MaxLines(1).TextColor(muted)
			}
			if author {
				ui.Row(rc).Width(fs(130)).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
					a.avatar(rc, rev.Author, rev.Email, rev.Hash, fs(16))
					ui.Text(rc, rev.Author).Grow(1).Shrink(1).Basis(0).SingleLine().TextColor(muted)
				})
			}
			if date {
				ui.Text(rc, rev.When.Format("2006-01-02")).Width(fs(86)).Shrink(0).MaxLines(1).TextColor(muted)
			}
			ui.Text(rc, rev.Hash[:7]).Font(mono()).FontSize(fs(12)).Width(fs(64)).Shrink(0).MaxLines(1).TextColor(muted)
		})
	})
	if list.Changed() {
		a.later(func() { a.openRev(h.row) })
	}
}
