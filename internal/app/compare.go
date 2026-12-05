package app

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// screenCompare shows, in place of the graph, the commits picked to be
// compared: side by side, with the files in which each differs from the
// one of them that is the base, and under them the file that is looked
// at.
const screenCompare = "compare"

// compareColumn is the least width of the column of a commit compared:
// in less room, the commits and their files scroll sideways together.
// compareWide is that width while each column shows how the file chosen
// differs there, which wants room to be read.
const (
	compareColumn = 156
	compareWide   = 380
)

// A column is the file chosen as it is in one commit compared: how it
// differs there from the base, or, in the base, all of it. none where
// the commit has no such file, and same where it is as in the base.
type column struct {
	diff               *editor.DiffState
	none, same, binary bool
	err                string
	over               bool // the pointer was over it when last drawn
}

// A comparison is the commits picked in the graph, from the oldest to
// the newest as the graph has them, one of which the others are compared
// with, and what was found of them.
type comparison struct {
	picked []string // their hashes, each in its column, the oldest first
	// base is the one the others are compared with, where it is: the
	// newest, until the user makes another it, which chosen tells.
	base   string
	chosen bool
	// differs are, by commit, the files in which it differs from the
	// base they were read for; of is that base with the commits.
	differs map[string][]git.FileChange
	of      string
	busy    bool
	err     string
	list    ui.ListState
	at      int
	// How far the commits are scrolled sideways.
	scroll ui.ScrollState
	// The names of the files are in the sidebar, which has nothing else
	// to show here, each beside its row: names is their list, down is how
	// far both lists are scrolled, together, and filesY and filesH where
	// the rows were when last drawn, for the names to stand beside them.
	names ui.ListState
	// find is the search of the files, as that of the graph: in their
	// paths, or, findIn, in what they change, which git is asked for.
	// findOf are the words git was last asked for, findHas the files
	// whose changes have them, and findBusy while it looks. fileFound is
	// what the row chosen was last placed for, and atPath the file that
	// row is. overY is where the commits begin, under the bar.
	find              finder
	findIn, findBusy  bool
	findOf            string
	findHas           map[string]bool
	fileFound, atPath string
	overY             float32
	namesY            float32        // where the names of the sidebar begin
	column            float32        // the least width of a commit, as drawn
	down, beside      ui.ScrollState // of the rows, and of the names
	downAt            float32        // where both were when last drawn
	filesY, filesH    float32
	// columns are, by commit, the file chosen as it is there, read for
	// columnsOf: the comparison and the path.
	columns   map[string]*column
	columnsOf string
	// underLine is the line of the base that is at the top of the file
	// as it shows under the pointer, and underMore how far past its top:
	// the others, and the base in the sidebar, show from that line too,
	// whatever each has folded away. findHeld tells that the search of
	// the files had the keys when last drawn, and findLeave that it is to
	// give them to the names.
	underLine           int
	underMore           float64
	findHeld, findLeave bool
	// The file shown under the others, as it differs in one commit:
	// large, it has the screen to itself.
	shownIn, shown string
	large          bool
}

// comparing reports whether a commit is one of those picked.
func (a *App) comparing(hash string) bool { return slices.Contains(a.compare.picked, hash) }

// compareAdd picks a commit to compare, or takes it back when it is one.
func (a *App) compareAdd(hash string) {
	cmp := &a.compare
	if i := slices.Index(cmp.picked, hash); i >= 0 {
		cmp.picked = slices.Delete(cmp.picked, i, i+1)
	} else {
		cmp.picked = append(cmp.picked, hash)
	}
	a.comparePicked()
}

// compareSort puts the commits picked from the oldest to the newest, as
// the graph has them from its end to its top: time reads from left to
// right. One the graph has not read is older than all it has. It reports
// whether any moved.
func (a *App) compareSort() bool {
	cmp := &a.compare
	row := func(hash string) int {
		if i, ok := a.rowOf[hash]; ok {
			return i
		}
		return len(a.commits)
	}
	was := slices.Clone(cmp.picked)
	slices.SortStableFunc(cmp.picked, func(x, y string) int { return row(y) - row(x) })
	return !slices.Equal(was, cmp.picked)
}

// comparePicked keeps the comparison right once its commits changed:
// they are in their order, one of them is the base, and the screen, when
// it shows, reads them again.
func (a *App) comparePicked() {
	cmp := &a.compare
	a.compareSort()
	// The newest is the base: picked in any order, no other can be said
	// to be meant. One the user made the base stays it while it is there.
	if !slices.Contains(cmp.picked, cmp.base) {
		cmp.chosen = false
	}
	if !cmp.chosen {
		cmp.base = ""
		if n := len(cmp.picked); n > 0 {
			cmp.base = cmp.picked[n-1]
		}
	}
	a.keep()
	if a.screen == screenCompare {
		a.loadCompare()
	}
}

// chosenCommits are the commits of the rows chosen in the graph, in the
// order of the graph, when several are.
func (a *App) chosenCommits() []string {
	if a.picks.Len() < 2 {
		return nil
	}
	var hashes []string
	for i := range a.commits {
		if a.picks.Has(a.commits[i].Hash) {
			hashes = append(hashes, a.commits[i].Hash)
		}
	}
	return hashes
}

// compareMany picks the commits not yet picked to be compared, or takes
// out those that are.
func (a *App) compareMany(hashes []string, add bool) {
	cmp := &a.compare
	for _, hash := range hashes {
		i := slices.Index(cmp.picked, hash)
		switch {
		case add && i < 0:
			cmp.picked = append(cmp.picked, hash)
		case !add && i >= 0:
			cmp.picked = slices.Delete(cmp.picked, i, i+1)
		}
	}
	a.comparePicked()
}

// compareBase makes one of the commits picked the one the others are
// compared with, where it is: the columns keep their places.
func (a *App) compareBase(hash string) {
	if cmp := &a.compare; slices.Contains(cmp.picked, hash) && cmp.base != hash {
		cmp.base, cmp.chosen = hash, true
		a.keep()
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
// the base, when they are not those last read. What was shown of the
// ones before is closed: it is of another comparison.
func (a *App) loadCompare() {
	cmp := &a.compare
	of := cmp.base + "|" + strings.Join(cmp.picked, " ")
	if len(cmp.picked) < 2 {
		cmp.of, cmp.differs, cmp.err = "", nil, ""
		a.compareClose()
		return
	}
	if of == cmp.of {
		return
	}
	a.compareClose()
	cmp.of, cmp.busy, cmp.err, cmp.at = of, true, "", -1
	cmp.list = ui.ListState{}
	cmp.findOf, cmp.findHas = "", nil // of other commits
	picked, base := slices.Clone(cmp.picked), cmp.base
	a.Go(func() {
		differs := map[string][]git.FileChange{}
		var err error
		for _, other := range picked {
			if other == base {
				continue
			}
			var files []git.FileChange
			if files, err = a.repo.Between(base, other); err != nil {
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
// at least, and how in each, in the order of their columns: nil where it
// is the same as in the base, and for the base itself.
type compared struct {
	path string
	in   []*git.FileChange
}

// compareRows are the files that differ, by their paths: those whose
// path has what the names are narrowed to, when they are.
func (a *App) compareRows() []compared {
	rows := a.compareAll()
	if !a.compare.find.filter || !a.filesSearched() {
		return rows
	}
	var left []compared
	for _, r := range rows {
		if a.fileHit(r.path) {
			left = append(left, r)
		}
	}
	return left
}

// filesSearched reports whether the files show what a search found: of
// what they change, once git was asked.
func (a *App) filesSearched() bool {
	cmp := &a.compare
	words := strings.TrimSpace(cmp.find.query)
	return words != "" && (!cmp.findIn || cmp.findOf == words)
}

// fileHit reports whether the search found a file: by its path, or by
// what it changes.
func (a *App) fileHit(path string) bool {
	cmp := &a.compare
	switch {
	case !a.filesSearched():
		return false
	case cmp.findIn:
		return cmp.findHas[path]
	}
	return strings.Contains(strings.ToLower(path), cmp.find.words())
}

// fileKey is what the search of the files is of: the row chosen is
// placed again among the rows when it changes.
func (a *App) fileKey() string {
	cmp := &a.compare
	return strconv.FormatBool(cmp.find.filter) + strconv.FormatBool(cmp.findIn) + "|" + cmp.findOf + "|" + cmp.find.query
}

// findInFiles asks git for the files whose changes, from the base to any
// of the commits, add or take away the words.
func (a *App) findInFiles() {
	cmp := &a.compare
	words := strings.TrimSpace(cmp.find.query)
	if words == "" || cmp.findBusy {
		return
	}
	cmp.findBusy = true
	picked, base, of := slices.Clone(cmp.picked), cmp.base, cmp.of
	a.Go(func() {
		has := map[string]bool{}
		var err error
		for _, other := range picked {
			if other == base {
				continue
			}
			var out string
			if out, err = a.repo.Git("-c", "core.quotepath=off", "diff", "--name-only", "-S"+words, base, other); err != nil {
				break
			}
			for _, line := range strings.Split(out, "\n") {
				if line != "" {
					has[line] = true
				}
			}
		}
		a.Post(func() {
			cmp.findBusy = false
			switch {
			case err != nil:
				a.notice = a.saying(applog.Git, err)
			case cmp.of == of:
				cmp.findOf, cmp.findHas = words, has
				a.fileStep(true, true)
			}
		})
	})
}

// fileStep chooses the file found next after the one chosen, or before
// it, around the ends: the chosen one itself if it is found and stay is
// set.
func (a *App) fileStep(forward, stay bool) {
	cmp := &a.compare
	rows := a.compareRows()
	var hits []int
	for i, r := range rows {
		if a.fileHit(r.path) {
			hits = append(hits, i)
		}
	}
	if len(hits) == 0 {
		return
	}
	k, on := slices.BinarySearch(hits, cmp.at)
	switch {
	case on && stay:
	case forward && on:
		k++
	case !forward:
		k--
	}
	row := hits[(k+len(hits))%len(hits)]
	cmp.at, cmp.atPath, cmp.fileFound = row, rows[row].path, a.fileKey()
	for _, list := range []*ui.ListState{&cmp.names, &cmp.list} {
		list.Choose(row)
		list.ScrollTo(row, ui.Center)
	}
	cmp.find.pop = true
}

// compareAll are all the files that differ.
func (a *App) compareAll() []compared {
	cmp := &a.compare
	if len(cmp.picked) < 2 {
		return nil
	}
	at := map[string]int{}
	var rows []compared
	for k, other := range cmp.picked {
		files := cmp.differs[other]
		for i := range files {
			j, ok := at[files[i].Path]
			if !ok {
				j = len(rows)
				at[files[i].Path] = j
				rows = append(rows, compared{path: files[i].Path, in: make([]*git.FileChange, len(cmp.picked))})
			}
			rows[j].in[k] = &files[i]
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	return rows
}

// openCompared shows, under the files, one of them as it is in the base
// beside what it is in a commit compared with it.
func (a *App) openCompared(other string, fc git.FileChange) {
	cmp := &a.compare
	base := cmp.base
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
	cmp.shownIn, cmp.shown = other, fc.Path
}

// compareColumns reads the file chosen among those that differ as it is
// in each commit, when it is not the one last read: under each column,
// how it differs there from the base, with no mark to press.
func (a *App) compareColumns(rows []compared) {
	cmp := &a.compare
	if cmp.at < 0 || cmp.at >= len(rows) {
		cmp.columns, cmp.columnsOf = nil, ""
		return
	}
	r := rows[cmp.at]
	of := cmp.of + "|" + r.path
	if of == cmp.columnsOf {
		return
	}
	cmp.columns, cmp.columnsOf, cmp.underLine, cmp.underMore = nil, of, 0, 0
	picked, base := slices.Clone(cmp.picked), cmp.base
	in := make([]*git.FileChange, len(r.in))
	for k, fc := range r.in {
		if fc != nil {
			copied := *fc
			in[k] = &copied
		}
	}
	lang := editor.LanguageFor(r.path)
	buffer := func(text string) *editor.Buffer {
		b := editor.NewBuffer(text)
		b.SetLanguage(lang)
		return b
	}
	a.Go(func() {
		columns := map[string]*column{}
		for k, other := range picked {
			col := &column{}
			columns[other] = col
			fc := in[k]
			var before, after string
			var binBefore, binAfter bool
			var err error
			switch {
			case other == base:
				// All of it, as the others are compared with it.
				if before, binBefore, err = a.repo.File(base, r.path); err != nil {
					col.none, err = true, nil
				}
				after, binAfter = before, binBefore
			case fc == nil:
				col.same = true
			default:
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
			}
			switch {
			case col.none || col.same:
			case err != nil:
				col.err = a.saying(applog.Git, err)
			case binBefore || binAfter:
				col.binary = true
			default:
				col.diff = &editor.DiffState{Old: buffer(before), New: buffer(after), Layout: editor.DiffUnified, ExpandUnchanged: other == base}
			}
		}
		a.Post(func() {
			if cmp.columnsOf == of {
				cmp.columns = columns
			}
		})
	})
}

// compareColumnsShow reports whether each column shows the file chosen:
// one is, and no file has the room under them to itself.
func (a *App) compareColumnsShow() bool {
	cmp := &a.compare
	return cmp.columnsOf != "" && cmp.at >= 0 && !a.compareShows()
}

// compareUnder is the file chosen, under each commit as it is there.
func (a *App) compareUnder(c *ui.Context) {
	t := c.Theme()
	cmp := &a.compare
	named := a.compareNamed()
	ui.Row(c).Gap(10).Padding(4, 12, 8, 12).FillWidth().Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
		// They scroll together, and the base in the sidebar with them:
		// the one under the pointer leads, and the others show from the
		// line of the base it shows from, each as far as it goes.
		for _, hash := range cmp.picked {
			if col := cmp.columns[hash]; col != nil && col.diff != nil && col.over {
				side := editor.DiffOld
				if hash == cmp.base {
					side = editor.DiffNew // all of it, as it is there
				}
				cmp.underLine, cmp.underMore = diffLineAt(col.diff, side, col.diff.ScrollY())
			}
		}
		for _, hash := range cmp.picked {
			cc := c.Key("under-" + hash)
			box := a.compareCell(cc, hash).Border(1, t.Border).Radius(6).Clip()
			if hash == cmp.base && named {
				// All of it is in the sidebar, where it stays.
				box.Center().Padding(8).Children(func() {
					ui.Text(cc, locales.CompareBase()).FontSize(fs(12)).TextColor(t.TextMuted).TextAlign(ui.Center)
				})
				continue
			}
			a.compareColumn(cc, box, cmp.columns[hash], editor.DiffOld)
		}
	})
}

// diffLineAt is the line of a side of a diff that is at y, as far down as it
// is scrolled, and how far past the top of that line y is.
func diffLineAt(d *editor.DiffState, side editor.DiffSide, y float64) (line int, more float64) {
	text := d.Old
	if side == editor.DiffNew {
		text = d.New
	}
	n := text.LineCount()
	line = max(sort.Search(n, func(i int) bool { return d.LineTop(side, i) > y })-1, 0)
	return line, min(max(y-d.LineTop(side, line), 0), 40)
}

// compareColumn fills a box with the file chosen as it is in a commit:
// how it differs, or what stands for that. It scrolls with the others,
// from the line of the base they show from, which is of side there.
func (a *App) compareColumn(c *ui.Context, box ui.Element, col *column, side editor.DiffSide) {
	t := c.Theme()
	cmp := &a.compare
	said := ""
	switch {
	case col == nil:
		box.Center().Children(func() { turning(c, t.TextMuted) })
		return
	case col.diff != nil:
		a.styleOf(col.diff)
		if col.over = box.Hovered(); !col.over {
			if y := col.diff.LineTop(side, cmp.underLine) + cmp.underMore; col.diff.ScrollY() != y {
				col.diff.SetScrollY(y) // as far as it goes
			}
		}
		box.Children(func() { editor.DiffView(c, col.diff).Grow(1).FillWidth() })
		return
	case col.none:
		said = locales.CompareNoFile()
	case col.same:
		said = locales.CompareSameHere()
	case col.binary:
		said = locales.DiffBinary()
	default:
		said = col.err
	}
	box.Center().Padding(8).Children(func() {
		ui.Text(c, said).FontSize(fs(12)).TextColor(t.TextMuted).TextAlign(ui.Center)
	})
}

// compareCell is the room of a commit in a row of the screen: as wide as
// the others', but the base's, which keeps the room of its card alone
// while the sidebar tells of it.
func (a *App) compareCell(c *ui.Context, hash string) ui.Element {
	cmp := &a.compare
	cell := ui.Column(c).Shrink(0).MinWidth(0)
	if hash == cmp.base && a.compareNamed() {
		return cell.Width(fs(compareColumn))
	}
	return cell.Basis(cmp.column).Grow(1)
}

// compareShows reports whether the screen shows a file of its own under
// its files, or in their place.
func (a *App) compareShows() bool {
	return a.screen == screenCompare && a.compare.shown != "" && a.open != nil
}

// compareClose closes the file the screen shows, and leaves the screen.
func (a *App) compareClose() {
	cmp := &a.compare
	if cmp.shown != "" {
		cmp.shownIn, cmp.shown, cmp.large = "", "", false
		a.closeDiff()
	}
}

// short is a hash as it is shown.
func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// compareView is the screen: the commits picked, each a card, under
// them the files in which the others differ from the base, each column
// under its card, and under those the file looked at.
func (a *App) compareView(c *ui.Context) {
	t := c.Theme()
	cmp := &a.compare
	if cmp.shown != "" && a.open == nil {
		cmp.shownIn, cmp.shown, cmp.large = "", "", false // closed elsewhere
	}
	if cmp.large && a.compareShows() {
		a.compareLarge(c)
		return
	}
	ui.Column(c).Fill().Children(func() {
		a.screenBar(c, locales.CompareTitle(), locales.CompareAbout(), func() {
			if len(cmp.picked) > 0 && ui.Button(c, locales.CompareClear()).Shrink(0).Clicked() {
				a.later(func() {
					cmp.picked, cmp.base, cmp.chosen = nil, "", false
					a.keep()
					a.loadCompare()
				})
			}
		})
		if len(cmp.picked) == 0 {
			message(c, locales.CompareEmpty(), t.TextMuted)
			return
		}
		// The commits, side by side, from the oldest to the newest, and
		// under them their files: in a window too narrow for them, they
		// scroll sideways together, each column still under its card.
		cols := len(cmp.picked)
		shows := a.compareShows()
		column := fs(compareColumn)
		if a.compareColumnsShow() {
			column = fs(compareWide)
		}
		cmp.column = column
		// The base is told of in the sidebar: its column keeps the room of
		// its card alone.
		wide := float32(cols)*column + float32(cols-1)*10 + 24
		if a.compareNamed() {
			wide += fs(compareColumn) - column
		}
		over := ui.ScrollHorizontal(c.Key("compared-over")).FillWidth().TrackScroll(&cmp.scroll)
		// Not laid out yet, as the first time it is built, it is nowhere:
		// where it was the last time stands until it is.
		if b := over.Bounds(); b.W <= 0 && b.H <= 0 {
			c.AnimationFrame()
		} else if b.Y != cmp.overY {
			cmp.overY = b.Y
			c.AnimationFrame() // the sidebar is ruled where the bar is
		}
		if shows {
			over.Shrink(0) // the file looked at has the room left
		} else {
			over.Grow(1).Basis(0)
		}
		over.Children(func() {
			ui.Column(c).Width(max(wide, over.Bounds().W)).FillHeight().Children(func() { a.compareFiles(c, cols, shows) })
		})
		if shows {
			ui.Divider(c)
			a.compareShown(c, false)
		}
	})
}

// compareFiles is the cards of the commits and, under them, the files
// in which the others differ from the base, each column under its card.
func (a *App) compareFiles(c *ui.Context, cols int, shows bool) {
	t := c.Theme()
	cmp := &a.compare
	// Over the commits, the wheel goes through time as it does in the
	// graph, where down is toward the old: here the old are to the left.
	// Under them it scrolls what it is over, as anywhere: where the
	// pointer is tells which, and nothing else does.
	ui.Row(c).Gap(10).Padding(10, 12).FillWidth().AlignItems(ui.Stretch).HandleInput(func(ev ui.InputEvent) bool {
		// A touchpad's fingers never go quite straight: it is the wheel
		// turned up or down when it goes that way more than sideways.
		if ev.Kind != ui.InputScroll || abs(ev.DY) <= abs(ev.DX) || ev.Mods&ui.Shift != 0 {
			return false
		}
		cmp.scroll.X = min(max(cmp.scroll.X-ev.DY, 0), max(cmp.scroll.MaxX, 0))
		return true
	}).Children(func() {
		for _, hash := range cmp.picked {
			cc := c.Key(hash)
			a.compareCell(cc, hash).Children(func() { a.compareCard(cc, hash, hash == cmp.base, false) })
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
	case len(rows) == 0 && cmp.find.filter && a.filesSearched():
		message(c, locales.FindNone(), t.TextMuted)
		return
	case len(rows) == 0:
		message(c, locales.CompareSame(), t.TextMuted)
		return
	}
	// Under each commit, how the file differs there: their names are in
	// the sidebar, beside their rows.
	ui.Row(c).Gap(10).Padding(6, 12, 4, 12).FillWidth().Children(func() {
		for _, hash := range cmp.picked {
			cc := c.Key("head-" + hash)
			a.compareCell(cc, hash).Children(func() {
				if hash == cmp.base {
					ui.Text(cc, locales.CompareBase()).FontSize(fs(11)).Bold().TextColor(t.TextMuted).TextAlign(ui.Center).FillWidth().SingleLine()
					return
				}
				ui.Text(cc, short(hash)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).TextAlign(ui.Center).FillWidth().SingleLine()
			})
		}
	})
	if a.fileKey() == cmp.fileFound {
		// The file the row chosen is, to find it again among fewer.
		cmp.atPath = ""
		if cmp.at >= 0 && cmp.at < len(rows) {
			cmp.atPath = rows[cmp.at].path
		}
	}
	cmp.list.Selected = &cmp.at
	cmp.list.Key = func(i int) any { return rows[i].path }
	cmp.list.Label = func(i int) string { return rows[i].path }
	a.later(func() { a.compareColumns(rows) })
	under := a.compareColumnsShow() && cmp.at < len(rows)
	files := a.inList(c).FillWidth()
	if shows || under {
		// The file looked at has the room: the files keep a few rows.
		files.Height(min(float32(len(rows))*compareRow(), fs(190))).Shrink(0)
	} else {
		files.Grow(1)
	}
	if b := files.Bounds(); b.W <= 0 && b.H <= 0 {
		c.AnimationFrame() // not laid out yet: where it was stands
	} else if b.Y != cmp.filesY || b.H != cmp.filesH {
		cmp.filesY, cmp.filesH = b.Y, b.H
		c.AnimationFrame() // the names stand beside the rows once more
	}
	files.Children(func() {
		ui.List(c.Key("compared"), &cmp.list, len(rows)).Fill().Padding(0, listInset).Label(locales.CompareTitle()).TrackScroll(&cmp.down).
			Rows(func(row ui.ListRow) {
				rc, r := row.Context, rows[row.Index]
				line := ui.Row(rc).Gap(10).Padding(0, max(12-listInset, 0)).Height(compareRow()).AlignItems(ui.Center).FillWidth()
				if a.filesSearched() && !a.fileHit(r.path) {
					line.Opacity(0.35) // what the search did not find stands back
				}
				line.Children(func() {
					for k, fc := range r.in {
						other := cmp.picked[k]
						cc := rc.Key(other)
						a.compareCell(cc, other).Children(func() {
							switch {
							case other == cmp.base:
								ui.Text(cc, "·").TextColor(t.TextMuted).TextAlign(ui.Center).FillWidth().Label(locales.CompareBase())
							case fc == nil:
								// As in the base.
								ui.Text(cc, "—").TextColor(t.TextMuted).TextAlign(ui.Center).FillWidth().Label(locales.CompareSameFile(short(other)))
							default:
								a.compareMark(cc, other, *fc)
							}
						})
					}
				})
			})
	})
	if under {
		ui.Divider(c)
		// Which file it is, and which of how many: it stays where the
		// window is while the commits scroll sideways under it, the base
		// and the path under it gone with them.
		ui.Row(c).Padding(6, 12, 2, 12+cmp.scroll.X).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, rows[cmp.at].path).Font(mono()).FontSize(fs(12)).Bold().SingleLine().Shrink(0)
			ui.Text(c, locales.SearchCount(strconv.Itoa(cmp.at+1), strconv.Itoa(len(rows)))).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine().Shrink(0)
		})
		a.compareUnder(c)
	}
}

// compareUnchoose leaves no file chosen: the commits have the screen to
// themselves again.
func (a *App) compareUnchoose() {
	cmp := &a.compare
	cmp.at, cmp.atPath = -1, ""
	cmp.names.Choose(-1)
	cmp.list.Choose(-1)
}

// compareRow is how high a file is, in its row and in the sidebar.
func compareRow() float32 { return fs(26) }

// compareNamed reports whether the sidebar has the names of the files
// compared: the screen shows them, and no file has it to itself.
func (a *App) compareNamed() bool {
	cmp := &a.compare
	return a.screen == screenCompare && len(cmp.picked) >= 2 && !cmp.busy && cmp.err == "" && !(cmp.large && a.compareShows()) && cmp.filesH > 0 && len(a.compareAll()) > 0
}

// compareNames is the sidebar while commits are compared: the names of
// the files that differ, each beside its row, in the room the branches
// have no use of here. As wide as the sidebar is drawn, a long name has
// the room it is given, and the commits keep theirs.
func (a *App) compareNames(c *ui.Context) {
	t := c.Theme()
	cmp := &a.compare
	rows := a.compareRows()
	// Searched otherwise, the file chosen is chosen still, where it is
	// among the rows there are.
	if key := a.fileKey(); key != cmp.fileFound {
		cmp.fileFound, cmp.at = key, -1
		for i, r := range rows {
			if r.path == cmp.atPath && r.path != "" {
				cmp.at = i
			}
		}
		cmp.names.Choose(cmp.at)
		cmp.list.Choose(cmp.at)
	}
	// The two lists go down together: the one that moved since they were
	// last drawn takes the other with it.
	switch {
	case cmp.down.Y != cmp.downAt:
		cmp.beside.Y = cmp.down.Y
	case cmp.beside.Y != cmp.downAt:
		cmp.down.Y = cmp.beside.Y
	}
	cmp.downAt = cmp.down.Y
	under := a.compareColumnsShow() && cmp.at >= 0 && cmp.at < len(rows)
	f := &cmp.find
	// In the colors of the widgets, but for the list of the names: the
	// lists tone theirs down, and a field would not show that it has the
	// keys, nor a way of the search that it is chosen.
	box := ui.Themed(c.Key("compare-names"), a.look.ui).Background(a.look.sidebar).Fill()
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		f.focus = true
	}
	// Ruled as the screen beside it is: a bar as high as its own, the
	// search of the files in it, then, beside the commits, the one the
	// others are compared with, which is here wherever they are scrolled
	// to, and what the search does.
	if b := box.Bounds(); b.W > 0 || b.H > 0 {
		cmp.namesY = b.Y // where it was laid out, once it is
	} else {
		c.AnimationFrame()
	}
	bar := max(cmp.overY-cmp.namesY-1, 0)
	top := max(cmp.filesY-cmp.overY, 0)
	var hits []int
	for i, r := range rows {
		if a.fileHit(r.path) {
			hits = append(hits, i)
		}
	}
	box.Children(func() {
		ui.Row(c).Height(bar).Padding(0, 10).AlignItems(ui.Center).FillWidth().Children(func() {
			hint := locales.CompareFind()
			if cmp.findIn {
				hint = locales.CompareFindInside()
			}
			field := ui.SearchField(c.Key("file-find"), &f.query).Placeholder(hint).Label(locales.CompareFind()).Tooltip(hint).Grow(1).Shrink(1).MinWidth(0)
			if f.focus {
				f.focus = false
				field.Focus()
			}
			cmp.findHeld = field.Focused()
			switch {
			case cmp.findIn && field.Submitted() && cmp.findOf != strings.TrimSpace(f.query):
				a.later(a.findInFiles)
			case cmp.findIn && field.Changed():
				// Nothing is found of what git was not asked.
			case field.Changed():
				a.later(func() { a.fileStep(true, true) })
			case field.Submitted():
				forward := c.Modifiers()&ui.Shift == 0
				a.later(func() { a.fileStep(forward, false) })
			}
		})
		ui.Divider(c)
		ui.Column(c).Height(top).FillWidth().Padding(10, 10, 6, 10).Gap(6).Clip().Children(func() {
			ui.Column(c).FillWidth().Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() { a.compareCard(c.Key("side-base"), cmp.base, true, true) })
			// The two ways of the search, and where it looks, as the
			// graph's: one under the other, the sidebar being narrow.
			was := cmp.findIn
			// In the colors of the widgets: the lists tone theirs down.
			// One row: the two ways share its width, and where it looks is
			// its picture alone, the sidebar being narrow.
			ui.Row(c).Gap(6).Shrink(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
				if twoWays(c.Key("file-mode"), &f.filter, true) {
					f.focus = true
				}
				whereButton(c.Key("file-where"), &cmp.findIn, cmp.findBusy, true, locales.CompareInNames(), locales.CompareInNamesTooltip(), locales.CompareInChangesTooltip())
			})
			if cmp.findIn != was {
				f.focus = true
				if cmp.findIn && strings.TrimSpace(f.query) != "" && cmp.findOf != strings.TrimSpace(f.query) {
					a.later(a.findInFiles)
				}
			}
			// How many files, or which of those found, and the ways from
			// one found to the next.
			ui.Row(c).Gap(4).AlignItems(ui.Center).FillWidth().Height(fs(24)).Shrink(0).Children(func() {
				said := locales.DetailFiles(len(rows))
				if a.filesSearched() {
					said = locales.FindNone()
					if k, on := slices.BinarySearch(hits, cmp.at); on {
						said = locales.SearchCount(strconv.Itoa(k+1), strconv.Itoa(len(hits)))
					} else if len(hits) > 0 {
						said = locales.SearchFound(len(hits))
					}
				}
				ui.Text(c, said).FontSize(fs(11)).Bold().TextColor(t.TextMuted).SingleLine().Shrink(1)
				if !a.filesSearched() {
					return
				}
				ui.Spacer(c)
				if unlessTip(c, ui.Button(c, "↑").Label(locales.SearchPrevious()).Padding(0, 6).FontSize(fs(11)), locales.SearchPrevious(), why(len(hits) == 0, locales.OffNoMatch())).Shrink(0).Clicked() {
					a.later(func() { a.fileStep(false, false) })
				}
				if unlessTip(c, ui.Button(c, "↓").Label(locales.SearchNext()).Padding(0, 6).FontSize(fs(11)), locales.SearchNext(), why(len(hits) == 0, locales.OffNoMatch())).Shrink(0).Clicked() {
					a.later(func() { a.fileStep(true, false) })
				}
			})
		})
		cmp.names.Selected = &cmp.at
		cmp.names.Key = func(i int) any { return rows[i].path }
		cmp.names.Label = func(i int) string { return rows[i].path }
		a.inList(c).Height(cmp.filesH).Shrink(0).FillWidth().Background(a.look.sidebar).Children(func() {
			names := ui.List(c.Key("names"), &cmp.names, len(rows)).Fill().Padding(0, listInset).Label(locales.CompareTitle()).TrackScroll(&cmp.beside).
				Rows(func(row ui.ListRow) {
					rc, r := row.Context, rows[row.Index]
					line := ui.Row(rc).Height(compareRow()).Padding(0, 12, 0, 8).AlignItems(ui.Center).FillWidth()
					if a.filesSearched() && !a.fileHit(r.path) {
						line.Opacity(0.35) // what the search did not find stands back
					}
					words := ""
					if !cmp.findIn {
						words = f.words() // found in the name, it shows there
					}
					line.Children(func() {
						found(rc, r.path, words, false, f.swell(rc, row.Selected())).SingleLine().Shrink(1).Tooltip(r.path)
					})
				})
			if cmp.findLeave {
				cmp.findLeave = false
				names.Focus()
			}
		})
		if !under {
			return
		}
		// Beside the file as it differs in each commit, all of it as it
		// is in the base: what the others are read against.
		ui.Divider(c)
		ui.Row(c).Padding(6, 12, 2, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, locales.CompareBase()).FontSize(fs(12)).Bold().SingleLine().Shrink(0)
			ui.Text(c, short(cmp.base)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).SingleLine().Shrink(1)
		})
		ui.Column(c).Grow(1).Basis(0).FillWidth().Padding(4, 8, 8, 10).Children(func() {
			cc := c.Key("side-under")
			a.compareColumn(cc, ui.Column(cc).Grow(1).FillWidth().MinWidth(0).Border(1, t.Border).Radius(6).Clip(), cmp.columns[cmp.base], editor.DiffNew)
		})
	})
}

// compareShown is the file looked at: what it is and between which
// commits, the ways to give it the screen or to close it, and its diff.
func (a *App) compareShown(c *ui.Context, large bool) {
	t := c.Theme()
	cmp := &a.compare
	ui.Column(c).Grow(1).Basis(0).FillWidth().Children(func() {
		ui.Row(c).Padding(6, 12).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
			if large {
				// The way back is said as what it goes back to.
				if ui.Button(c, locales.CompareBack()).Shrink(0).Clicked() {
					a.later(func() { cmp.large = false })
				}
			}
			ui.Text(c, cmp.shown).Bold().Shrink(1).SingleLine()
			ui.Text(c, locales.CompareOf(short(cmp.base), short(cmp.shownIn))).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0).SingleLine()
			ui.Spacer(c)
			if !large {
				if ui.Button(c, locales.CompareEnlarge()).Tooltip(locales.CompareEnlargeTooltip()).Shrink(0).Clicked() {
					a.later(func() { cmp.large = true })
				}
			}
			if closeButton(c, locales.CompareCloseDiff(), t.TextMuted) {
				a.later(a.compareClose)
			}
		})
		ui.Divider(c)
		a.diffBody(c)
	})
}

// compareLarge gives the screen to the file looked at, until the user
// goes back to the commits compared.
func (a *App) compareLarge(c *ui.Context) {
	ui.Column(c).Fill().Children(func() { a.compareShown(c, true) })
}

// compareMark says how a file differs in a commit, and shows it under
// the files when pressed: added, changed, gone or renamed, in the color
// of each. The one shown is outlined.
func (a *App) compareMark(c *ui.Context, other string, fc git.FileChange) {
	t := c.Theme()
	cmp := &a.compare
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
	ui.Row(c).Justify(ui.Center).Children(func() {
		mark := ui.Row(c).Padding(1, 8).Radius(5).Gap(5).AlignItems(ui.Center).Role(ui.RoleButton).Label(said).Tooltip(said).Cursor(ui.CursorPointer).
			Background(theme.Mix(t.Background, color, 0.16)).Border(1, ui.RGBA(0, 0, 0, 0))
		if mark.Hovered() {
			mark.Background(theme.Mix(t.Background, color, 0.32))
		}
		if a.compareShows() && cmp.shownIn == other && cmp.shown == fc.Path {
			mark.BorderColor(color).Background(theme.Mix(t.Background, color, 0.32))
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
func (a *App) compareCard(c *ui.Context, hash string, base, small bool) {
	t := c.Theme()
	edge := t.Border
	if base {
		edge = a.look.ui.Accent
	}
	ui.Column(c).Grow(1).Padding(10, 12).Gap(6).Radius(8).Border(1, edge).Background(theme.Mix(t.Background, t.Text, 0.04)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, short(hash)).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
			if small {
				// Beside its hash, in the little room the sidebar has.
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
		if small {
			return
		}
		ui.Spacer(c)
		if base {
			// Where the others have the way to be it.
			ui.Row(c).Height(fs(30)).AlignItems(ui.Center).Children(func() { chip(c, locales.CompareBase(), a.look.ui.Accent) })
		} else {
			if ui.Button(c, locales.CompareUseBase()).Tooltip(locales.CompareUseBaseTooltip()).AlignSelf(ui.Start).Clicked() {
				a.later(func() { a.compareBase(hash) })
			}
		}
	})
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
