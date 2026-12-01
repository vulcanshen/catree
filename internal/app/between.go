package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A between is what differs between two commits chosen together in the
// graph: the one chosen first is the base, as the comparison has one, and
// the other is compared with it.
type between struct {
	base, other string
	files       []git.FileChange
	err         error
	done        bool   // read, whatever came of it
	shown       string // the file of it the diff shows, "" for none
}

// severalChosen are the commits chosen together in the graph, in its
// order, when several are and nothing looked at from outside it shows.
func (a *App) severalChosen() []string {
	if a.peek != "" {
		return nil
	}
	return a.chosenCommits()
}

// betweenOf tells, of two commits chosen, which is the base: the one
// chosen first. Where that is not known, as of a choice the app made, it
// is the one the choice is not on now, and failing that the older.
func (a *App) betweenOf(many []string) (base, other string) {
	base, other = many[1], many[0]
	switch cm := a.commitAt(a.chosen); {
	case a.first == other:
		base, other = other, base
	case a.first == base:
	case cm != nil && cm.Hash == base:
		base, other = other, base
	}
	return base, other
}

// chooseFirst leaves chosen, of the commits chosen together, the one
// chosen first alone: where that is not known, the one the choice is on.
func (a *App) chooseFirst() {
	hash := a.first
	if !a.picks.Has(hash) {
		cm := a.commitAt(a.chosen)
		if cm == nil {
			return
		}
		hash = cm.Hash
	}
	i, ok := a.rowOf[hash]
	if !ok {
		return
	}
	a.picks.Clear()
	a.picks.Add(hash)
	a.first = hash
	a.choose(i + a.offset())
	a.showDetail()
}

// betweenLoad reads what differs between two commits, unless it is what
// the panel has already.
func (a *App) betweenLoad(base, other string) {
	if b := a.between; b != nil && b.base == base && b.other == other {
		return
	}
	a.betweenDrop()
	b := &between{base: base, other: other}
	a.between, a.betweenFiles, a.betweenRow = b, ui.ListState{}, -1
	a.Go(func() {
		files, err := a.repo.Between(base, other)
		a.Post(func() {
			if a.between == b {
				b.files, b.err, b.done = files, err, true
			}
		})
	})
}

// betweenDrop forgets what differed between two commits, as when they
// are no more the two chosen, and closes the diff that showed a file of
// it: a diff of what is no more chosen is not left on the screen.
func (a *App) betweenDrop() {
	b := a.between
	if b == nil {
		return
	}
	a.between = nil
	if b.shown != "" && a.open != nil {
		a.later(a.closeDiff)
	}
}

// betweenOpen shows a file as it is in the base beside what it is in the
// commit compared with it.
func (a *App) betweenOpen(fc git.FileChange) {
	b := a.between
	if b == nil {
		return
	}
	base, other := b.base, b.other
	a.openEntry, a.history, a.blame = nil, nil, nil
	of := openFile{fc.Path, fc.OldPath, commitFile(other, fc), locales.CompareAt(short(base)), locales.CompareAt(short(other))}
	a.openDiff(of, func() (before, after string, binary bool, err error) {
		var binBefore, binAfter bool
		if fc.Status != 'A' {
			path := fc.Path
			if fc.OldPath != "" {
				path = fc.OldPath
			}
			before, binBefore, err = a.repo.File(base, path)
		}
		if err == nil && fc.Status != 'D' {
			after, binAfter, err = a.repo.File(other, fc.Path)
		}
		return before, after, binBefore || binAfter, err
	})
	b.shown = fc.Path
}

// betweenView is the right panel when two commits are chosen: which is
// the base and which is compared with it, and the files that differ, each
// of which a click shows.
func (a *App) betweenView(c *ui.Context, many []string) {
	t := c.Theme()
	base, other := a.betweenOf(many)
	b := a.between
	if b == nil || b.base != base || b.other != other {
		// Read after the frame: what is built is not changed while it is.
		a.later(func() { a.betweenLoad(base, other) })
		b = &between{base: base, other: other}
	}
	if a.open == nil {
		b.shown = "" // its diff was closed
	}
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Padding(12).Gap(6).FillWidth().Children(func() {
			ui.Text(c, locales.BetweenTitle()).FontSize(fs(15)).Bold()
			card := theme.Mix(t.Background, t.Text, 0.06)
			ui.Column(c).FillWidth().Gap(8).Padding(10).Margin(4, 0, 0, 0).Radius(8).Background(card).Children(func() {
				side := func(name, hash string) {
					ui.Column(c.Key(name)).Gap(2).FillWidth().Children(func() {
						ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, name).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine().Shrink(0)
							ui.Text(c, short(hash)).Font(mono()).FontSize(fs(12)).TextColor(t.Warning).SingleLine().Shrink(0).Selectable()
						})
						if i, ok := a.rowOf[hash]; ok {
							ui.Text(c, a.commits[i].Subject).SingleLine().FillWidth().Tooltip(a.commits[i].Subject)
						}
					})
				}
				side(locales.CompareBase(), base)
				ui.Divider(c)
				side(locales.BetweenOther(), other)
			})
		})
		ui.Divider(c)
		switch {
		case !b.done:
			sectionTitle(c, locales.CompareLoading())
			return
		case b.err != nil:
			ui.Text(c, b.err.Error()).TextColor(t.Danger).Padding(10, 12).Selectable()
			return
		case len(b.files) == 0:
			ui.Text(c, locales.BetweenSame()).TextColor(t.TextMuted).Padding(10, 12)
			return
		}
		sectionTitle(c, locales.DetailFiles(len(b.files)))
		a.betweenFiles.Selected = &a.betweenRow
		a.betweenFiles.Label = func(i int) string { return b.files[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("between"), &a.betweenFiles, len(b.files)).Fill().Padding(0, listInset).Label(locales.DetailFilesLabel()).
				Rows(func(row ui.ListRow) {
					fc := b.files[row.Index]
					line := a.fileLine(row, fc.Status, fc.Path, nil)
					if line.RowClicked() {
						a.betweenOpen(fc)
					}
					line.ContextMenu(func(m *ui.Menu) { a.fileMenu(m, commitFile(other, fc)) })
				})
		})
	})
}

// severalView is the right panel when three commits or more are chosen:
// it compares two, and says where more are compared, with the button
// that takes them there.
func (a *App) severalView(c *ui.Context, many []string) {
	t := c.Theme()
	a.betweenDrop()
	ui.Column(c).Fill().Center().Padding(24).Gap(10).Children(func() {
		ui.Text(c, locales.SeveralChosen(len(many))).FontSize(fs(15)).Bold().TextAlign(ui.Center)
		ui.Text(c, locales.SeveralHint()).TextColor(t.TextMuted).TextAlign(ui.Center)
		// The button, and its keys beside it: a capital D, where no text is
		// being typed.
		open := func() {
			a.compareMany(many, true)
			if a.screen != screenCompare {
				a.show(screenCompare)
			}
		}
		if ui.PrimaryButton(c, locales.SeveralCompare(len(many))).Clicked() || !c.FocusTakesText() && !a.settingsUI && c.Shortcut(ui.Shift, ui.KeyD) {
			a.later(open)
		}
		ui.Text(c, locales.SeveralKey()).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
}
