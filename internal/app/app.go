// Package app is Catree's window for one repository: the refs on the
// left, the commit graph in the middle, and the commit selected on the
// right, whose files open as diffs in place of the graph.
package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/graph"
	"github.com/vulcanshen/catree/locales"
)

// An App is the state of the window.
type App struct {
	// Go runs work off the UI thread, and Post runs what it found on it.
	// Both run at once by default, as tests want; the window sets them.
	Go   func(func())
	Post func(func())

	repo *git.Repo
	err  error // of reading the repository

	commits []git.Commit
	graph   graph.Graph
	rowOf   map[string]int // a commit's row
	loaded  bool           // every commit is read
	list    ui.ListState
	chosen  int // the row selected, -1 for none

	refs    []git.Ref
	refsAt  map[string][]git.Ref
	side    []sideRow
	sideUI  ui.ListState
	sideRow int

	detail    *git.Detail
	detailFor string // the commit the right panel shows, or is reading
	detailErr error
	files     ui.ListState
	fileRow   int

	open       *git.FileChange // the file whose diff replaces the graph
	diff       *editor.DiffState
	diffBinary bool
	diffErr    error

	sidebarW  float32
	centerPct float32
}

// New returns the window's state for a repository. Load reads it.
func New(repo *git.Repo) *App {
	return &App{
		Go: func(f func()) { f() }, Post: func(f func()) { f() },
		repo: repo, rowOf: map[string]int{}, refsAt: map[string][]git.Ref{},
		chosen: -1, sideRow: -1, fileRow: -1,
		sidebarW: 220, centerPct: 70,
	}
}

// Load reads the refs, then the commits, which show as they arrive.
func (a *App) Load() {
	a.Go(func() {
		refs, err := a.repo.Refs()
		a.Post(func() {
			if err != nil {
				a.err = err
				return
			}
			a.setRefs(refs)
		})
		err = a.repo.Log(func(cs []git.Commit) bool {
			a.Post(func() {
				for _, c := range cs {
					a.rowOf[c.Hash] = len(a.commits)
					a.commits = append(a.commits, c)
					a.graph.Add(c.Hash, c.Parents)
				}
			})
			return true
		})
		a.Post(func() {
			a.loaded = true
			if err != nil {
				a.err = err
			}
		})
	})
}

func (a *App) setRefs(refs []git.Ref) {
	a.refs = refs
	clear(a.refsAt)
	a.side = a.side[:0]
	titles := map[git.RefKind]string{
		git.Branch: locales.SidebarBranches(), git.Remote: locales.SidebarRemotes(),
		git.Tag: locales.SidebarTags(), git.Stash: locales.SidebarStashes(),
	}
	last := git.RefKind(255)
	for i := range refs {
		ref := &refs[i]
		if ref.Kind != git.Stash {
			a.refsAt[ref.Hash] = append(a.refsAt[ref.Hash], *ref)
		}
		if ref.Kind != last {
			last = ref.Kind
			a.side = append(a.side, sideRow{title: titles[ref.Kind]})
		}
		a.side = append(a.side, sideRow{ref: ref})
	}
}

// reveal selects a commit and scrolls the graph to it, if it is loaded.
func (a *App) reveal(hash string) {
	row, ok := a.rowOf[hash]
	if !ok {
		return
	}
	a.closeDiff()
	a.chosen = row
	a.list.ScrollTo(row, ui.Center)
	a.showDetail()
}

// showDetail reads the selected commit for the right panel.
func (a *App) showDetail() {
	if a.chosen < 0 || a.chosen >= len(a.commits) {
		a.detail, a.detailFor, a.detailErr = nil, "", nil
		return
	}
	hash := a.commits[a.chosen].Hash
	if hash == a.detailFor {
		return
	}
	a.detail, a.detailFor, a.detailErr = nil, hash, nil
	a.files, a.fileRow = ui.ListState{}, -1
	a.Go(func() {
		d, err := a.repo.Detail(hash)
		a.Post(func() {
			if a.detailFor == hash {
				a.detail, a.detailErr = d, err
			}
		})
	})
}

// openDiff shows the diff of a file of the selected commit in place of
// the graph.
func (a *App) openDiff(fc git.FileChange) {
	d := a.detail
	a.open, a.diff, a.diffBinary, a.diffErr = &fc, nil, false, nil
	a.Go(func() {
		var before, after string
		var binBefore, binAfter bool
		var err error
		if fc.Status != 'A' && len(d.Parents) > 0 {
			path := fc.Path
			if fc.OldPath != "" {
				path = fc.OldPath
			}
			before, binBefore, err = a.repo.File(d.Parents[0], path)
		}
		if err == nil && fc.Status != 'D' {
			after, binAfter, err = a.repo.File(d.Hash, fc.Path)
		}
		a.Post(func() {
			if a.open != &fc {
				return // another file was opened meanwhile, or this one closed
			}
			switch {
			case err != nil:
				a.diffErr = err
			case binBefore || binAfter:
				a.diffBinary = true
			default:
				lang := editor.LanguageFor(fc.Path)
				buffer := func(text string) *editor.Buffer {
					b := editor.NewBuffer(text)
					b.SetLanguage(lang)
					return b
				}
				a.diff = &editor.DiffState{Old: buffer(before), New: buffer(after)}
			}
		})
	})
}

func (a *App) closeDiff() {
	a.open, a.diff, a.diffBinary, a.diffErr = nil, nil, false, nil
	a.fileRow = -1
}

// View builds the window.
func (a *App) View(c *ui.Context) {
	if a.err != nil && len(a.commits) == 0 {
		t := c.Theme()
		ui.Column(c).Fill().Center().Gap(8).Padding(24).Children(func() {
			ui.Text(c, locales.ErrorOpen()).FontSize(16).Bold()
			ui.Text(c, a.err.Error()).TextColor(t.TextMuted).Selectable()
		})
		return
	}
	if a.open != nil && c.Shortcut(0, ui.KeyEscape) {
		a.closeDiff()
	}
	ui.Split(c, &a.sidebarW,
		func() { a.sidebar(c) },
		func() {
			ui.SplitPercent(c, &a.centerPct,
				func() {
					if a.open != nil {
						a.diffView(c)
					} else {
						a.graphView(c)
					}
				},
				func() { a.detailView(c) },
			).Fill()
		},
	).SplitReset(220).Fill()
}
