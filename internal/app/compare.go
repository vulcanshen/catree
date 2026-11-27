package app

import (
	"slices"
	"sort"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// screenCompare shows, in place of the graph, the commits picked to be
// compared: side by side, with the files in which each differs from the
// first of them.
const screenCompare = "compare"

// compareMost is how many commits are compared at once: more columns
// than that are not read at a glance.
const compareMost = 3

// A comparison is the commits picked in the graph, the first of which
// the others are compared with, and what was found of them.
type comparison struct {
	picked []string // their hashes; the first is the base
	// differs are, by commit, the files in which it differs from the
	// base they were read for; of is that base with the commits.
	differs map[string][]git.FileChange
	of      string
	busy    bool
	err     string
	list    ui.ListState
	at      int
}

// comparing reports whether a commit is one of those picked.
func (a *App) comparing(hash string) bool { return slices.Contains(a.compare.picked, hash) }

// compareAdd picks a commit to compare, or takes it back when it is one.
func (a *App) compareAdd(hash string) {
	cmp := &a.compare
	if i := slices.Index(cmp.picked, hash); i >= 0 {
		cmp.picked = slices.Delete(cmp.picked, i, i+1)
	} else if len(cmp.picked) < compareMost {
		cmp.picked = append(cmp.picked, hash)
	}
	if a.screen == screenCompare {
		a.loadCompare()
	}
}

// compareBase makes one of the commits picked the one the others are
// compared with.
func (a *App) compareBase(hash string) {
	cmp := &a.compare
	if i := slices.Index(cmp.picked, hash); i > 0 {
		cmp.picked[0], cmp.picked[i] = cmp.picked[i], cmp.picked[0]
		a.loadCompare()
	}
}

// compareButton is the name of the screen on the toolbar, with how many
// commits are picked when any is.
func (a *App) compareButton() string {
	if n := len(a.compare.picked); n > 0 {
		return locales.CompareButtonCount(strconv.Itoa(n))
	}
	return locales.CompareButton()
}

// loadCompare reads the files in which the commits picked differ from
// the first of them, when they are not those last read.
func (a *App) loadCompare() {
	cmp := &a.compare
	of := ""
	for _, h := range cmp.picked {
		of += h + " "
	}
	if of == cmp.of || len(cmp.picked) < 2 {
		if len(cmp.picked) < 2 {
			cmp.of, cmp.differs, cmp.err = "", nil, ""
		}
		return
	}
	cmp.of, cmp.busy, cmp.err, cmp.at = of, true, "", -1
	cmp.list = ui.ListState{}
	picked := slices.Clone(cmp.picked)
	a.Go(func() {
		differs := map[string][]git.FileChange{}
		var err error
		for _, other := range picked[1:] {
			var files []git.FileChange
			if files, err = a.repo.Between(picked[0], other); err != nil {
				break
			}
			differs[other] = files
		}
		a.Post(func() {
			if cmp.of != of {
				return // others were picked since
			}
			cmp.busy = false
			if err != nil {
				cmp.err = a.explain(err)
				return
			}
			cmp.differs = differs
		})
	})
}

// A compared is a file that differs from the base in one of the commits
// at least, and how in each: nil where it is the same as in the base.
type compared struct {
	path string
	in   []*git.FileChange
}

// compareRows are the files that differ, by their paths.
func (a *App) compareRows() []compared {
	cmp := &a.compare
	if len(cmp.picked) < 2 {
		return nil
	}
	at := map[string]int{}
	var rows []compared
	for k, other := range cmp.picked[1:] {
		files := cmp.differs[other]
		for i := range files {
			j, ok := at[files[i].Path]
			if !ok {
				j = len(rows)
				at[files[i].Path] = j
				rows = append(rows, compared{path: files[i].Path, in: make([]*git.FileChange, len(cmp.picked)-1)})
			}
			rows[j].in[k] = &files[i]
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	return rows
}

// openCompared shows a file as it is in the base beside what it is in
// one of the commits compared with it.
func (a *App) openCompared(other string, fc git.FileChange) {
	base := a.compare.picked[0]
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
}

// short is a hash as it is shown.
func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// compareView is the screen: the commits picked, each a card, and under
// them the files in which the others differ from the first.
func (a *App) compareView(c *ui.Context) {
	t := c.Theme()
	cmp := &a.compare
	ui.Column(c).Fill().Children(func() {
		a.screenBar(c, locales.CompareTitle(), locales.CompareAbout(), func() {
			if len(cmp.picked) > 0 && ui.Button(c, locales.CompareClear()).Shrink(0).Clicked() {
				a.later(func() {
					cmp.picked = nil
					a.loadCompare()
				})
			}
		})
		if len(cmp.picked) == 0 {
			message(c, locales.CompareEmpty(), t.TextMuted)
			return
		}
		// The commits, side by side: the base first.
		ui.Grid(c).Columns(len(cmp.picked)).Gap(10).Padding(10, 12).FillWidth().Children(func() {
			for i, hash := range cmp.picked {
				a.compareCard(c.Key(hash), hash, i == 0)
			}
		})
		ui.Divider(c)
		rows := a.compareRows()
		switch {
		case len(cmp.picked) < 2:
			message(c, locales.CompareOne(), t.TextMuted)
			return
		case cmp.busy:
			waiting(c, locales.CompareLoading())
			return
		case cmp.err != "":
			message(c, cmp.err, t.Danger)
			return
		case len(rows) == 0:
			message(c, locales.CompareSame(), t.TextMuted)
			return
		}
		// The files, in the columns of the cards over them: their paths
		// under the base, and under each other commit how it differs.
		cols := len(cmp.picked)
		ui.Grid(c).Columns(cols).Gap(10).Padding(6, 12, 4, 12).FillWidth().Children(func() {
			ui.Text(c, locales.DetailFiles(len(rows))).FontSize(fs(11)).Bold().TextColor(t.TextMuted).SingleLine()
			for _, other := range cmp.picked[1:] {
				ui.Text(c, short(other)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).TextAlign(ui.Center).SingleLine()
			}
		})
		cmp.list.Selected = &cmp.at
		cmp.list.Key = func(i int) any { return rows[i].path }
		cmp.list.Label = func(i int) string { return rows[i].path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("compared"), &cmp.list, len(rows)).Fill().Padding(0, listInset).Label(locales.CompareTitle()).
				Rows(func(row ui.ListRow) {
					rc, r := row.Context, rows[row.Index]
					ui.Grid(rc).Columns(cols).Gap(10).Padding(3, max(12-listInset, 0)).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(rc, r.path).SingleLine()
						for k, fc := range r.in {
							other := cmp.picked[k+1]
							cc := rc.Key(other)
							if fc == nil {
								// As in the base.
								ui.Text(cc, "—").TextColor(t.TextMuted).TextAlign(ui.Center).Label(locales.CompareSameFile(short(other)))
								continue
							}
							a.compareMark(cc, other, *fc)
						}
					})
				})
		})
	})
}

// compareMark says how a file differs in a commit, and shows it when
// pressed: added, changed, gone or renamed, in the color of each.
func (a *App) compareMark(c *ui.Context, other string, fc git.FileChange) {
	t := c.Theme()
	color := a.statusColor(t, fc.Status)
	name := locales.CompareChanged()
	switch fc.Status {
	case 'A':
		name = locales.CompareAdded()
	case 'D':
		name = locales.CompareGone()
	case 'R', 'C':
		name = locales.CompareRenamed()
	}
	said := locales.CompareShow(fc.Path, short(other))
	cell := ui.Row(c).Justify(ui.Center)
	cell.Children(func() {
		mark := ui.Row(c).Padding(1, 8).Radius(5).Gap(5).AlignItems(ui.Center).Role(ui.RoleButton).Label(said).Tooltip(said).Cursor(ui.CursorPointer).
			Background(theme.Mix(t.Background, color, 0.16))
		if mark.Hovered() {
			mark.Background(theme.Mix(t.Background, color, 0.32))
		}
		mark.Children(func() {
			ui.Text(c, string(fc.Status)).Font(mono()).Bold().FontSize(fs(11)).TextColor(color)
			ui.Text(c, name).FontSize(fs(11)).TextColor(color).SingleLine()
		})
		if mark.Clicked() {
			a.later(func() { a.openCompared(other, fc) })
		}
	})
}

// compareCard is one of the commits picked: what it is, whether the
// others are compared with it, and the ways to make it so or to take it
// out.
func (a *App) compareCard(c *ui.Context, hash string, base bool) {
	t := c.Theme()
	edge := t.Border
	if base {
		edge = a.look.ui.Accent
	}
	ui.Column(c).Padding(10, 12).Gap(6).Radius(8).Border(1, edge).Background(theme.Mix(t.Background, t.Text, 0.04)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, short(hash)).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
			if base {
				chip(c, locales.CompareBase(), a.look.ui.Accent)
			}
			ui.Spacer(c)
			if closeButton(c, locales.CompareRemove(short(hash)), t.TextMuted) {
				a.later(func() { a.compareAdd(hash) })
			}
		})
		// What the graph knows of it, when it has it.
		if i, ok := a.rowOf[hash]; ok && i < len(a.commits) {
			cm := &a.commits[i]
			ui.Text(c, cm.Subject).Bold().MaxLines(2)
			ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, cm.Author).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
				ui.Text(c, cm.When.Local().Format("2006-01-02")).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
			})
			for _, ref := range a.refsAt[hash] {
				ui.Text(c, ref.Name).FontSize(fs(11)).TextColor(a.look.ui.Accent).SingleLine()
			}
		}
		ui.Spacer(c)
		if !base {
			if ui.Button(c, locales.CompareUseBase()).Tooltip(locales.CompareUseBaseTooltip()).AlignSelf(ui.Start).Clicked() {
				a.later(func() { a.compareBase(hash) })
			}
		}
	})
}
