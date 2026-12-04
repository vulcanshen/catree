package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/conflict"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// doingTitle says what is stopped halfway, with its names where they are
// known: what is merged and into which branch, or the commit picked or
// reverted and on which, or the branch rebased and onto what.
func (a *App) doingTitle() string {
	d, on := a.doing, a.current()
	commit := ""
	if len(d.Commits) > 0 {
		commit = short(d.Commits[0].Hash)
	}
	switch {
	case d.Kind == "merge" && d.Theirs != "" && on != "":
		return locales.DoingMerge(d.Theirs, on)
	case d.Kind == "cherry-pick" && commit != "" && on != "":
		return locales.DoingPick(commit, on)
	case d.Kind == "revert" && commit != "" && on != "":
		return locales.DoingRevert(commit, on)
	case d.Kind == "rebase" && d.Branch != "" && d.Onto != "":
		return locales.DoingRebase(d.Branch, d.Onto)
	}
	title, _ := a.doingWords()
	return title
}

// rebaseSides reports whether a rebase is stopped halfway and what it is
// onto is known. The sides of its conflicts are then called by other
// names than a merge's: git has them the other way round, the branch
// rebased onto as the one checked out and the commit moved as incoming.
func (a *App) rebaseSides() bool { return a.doing.Kind == "rebase" && a.doing.Onto != "" }

// takeWords is the menu item that takes one side of a file whole.
func (a *App) takeWords(theirs bool) string {
	switch {
	case a.rebaseSides() && theirs:
		return locales.MenuTakeYours()
	case a.rebaseSides():
		return locales.MenuTakeBase()
	case theirs:
		return locales.MenuTakeTheirs()
	}
	return locales.MenuTakeOurs()
}

// bothWords is the button that keeps both sides of a conflict.
func (a *App) bothWords() string {
	if a.rebaseSides() {
		return locales.ConflictUseBothBase()
	}
	return locales.ConflictUseBoth()
}

// sidesTold names the two sides of a conflict as a model is told of
// them.
func (a *App) sidesTold(b conflict.Block) (ours, theirs string) {
	if a.rebaseSides() && b.TheirsName != "" {
		return "the branch rebased onto, " + a.doing.Onto, "the commit being moved, " + b.TheirsName
	}
	return "the current branch", theirsOf(b)
}

// doingView is what shows in place of the graph while a merge or the like
// is stopped halfway and no file of it is looked at: what it is, the
// commits it brings, and its files, each with whether git found it in
// conflict. A file is opened from here and come back from to here: the
// commits show again once it is concluded or given up.
func (a *App) doingView(c *ui.Context) {
	t := c.Theme()
	d := a.doing
	left := a.conflicts()
	rebase := d.Kind == "rebase"
	heading := func(text string) {
		ui.Text(c, text).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
	}
	commits := func(list []git.Commit) {
		for _, cm := range list {
			ui.Row(c.Key(cm.Hash)).Gap(12).Padding(6, 10).Radius(6).AlignItems(ui.Center).FillWidth().Background(t.Surface).Children(func() {
				ui.Text(c, short(cm.Hash)).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
				ui.Text(c, cm.Subject).Grow(1).Shrink(1).Basis(0).MaxLines(1)
				ui.Text(c, cm.Author).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).MaxLines(1)
				ui.Text(c, cm.When.Local().Format("2006-01-02")).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
			})
		}
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(22, 26).Gap(22).FillWidth().Children(func() {
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.Text(c, a.doingTitle()).FontSize(fs(19)).Bold()
				switch {
				case left > 0 && rebase:
					ui.Text(c, locales.ProgressRebaseConflicts(left)).TextColor(t.Danger)
				case left > 0:
					ui.Text(c, locales.ProgressConflicts(left)).TextColor(t.Danger)
				case rebase:
					ui.Text(c, locales.ProgressRebaseResolved()).TextColor(t.Success)
				default:
					ui.Text(c, locales.ProgressResolved()).TextColor(t.Success)
				}
			})
			if len(d.Commits) > 0 {
				ui.Column(c).Gap(6).FillWidth().Children(func() {
					switch {
					case d.Kind == "merge":
						heading(locales.DoingCommits(len(d.Commits)))
					case d.Kind == "revert":
						heading(locales.DoingReverted())
					case rebase && d.Steps > 0:
						heading(locales.DoingStep(d.Step, d.Steps))
					default:
						heading(locales.DoingCommit())
					}
					commits(d.Commits)
				})
			}
			if len(d.Rest) > 0 {
				ui.Column(c).Gap(6).FillWidth().Children(func() {
					heading(locales.DoingRest(len(d.Rest)))
					commits(d.Rest)
				})
			}
			if len(a.status) > 0 {
				ui.Column(c).Gap(6).FillWidth().Children(func() {
					heading(locales.DoingFiles(len(a.status)))
					for _, e := range a.status {
						a.doingFile(c.Key(e.Path), e, slices.Contains(d.Clashed, e.Path))
					}
				})
			}
		})
	})
}

// doingFile is a file of what is stopped halfway, with what became of
// it: still in conflict, its conflict resolved, or none found. A click
// shows it, to resolve or to read.
func (a *App) doingFile(c *ui.Context, e git.StatusEntry, clashed bool) {
	t := c.Theme()
	said, ink := locales.DoingFileMerged(), t.TextMuted
	switch {
	case e.Unstaged == 'U':
		said, ink = locales.DoingFileClash(), t.Danger
	case clashed:
		said, ink = locales.DoingFileResolved(), t.Success
	}
	row := ui.Row(c).Gap(12).Padding(6, 10).Radius(6).AlignItems(ui.Center).FillWidth().Background(t.Surface).
		Role(ui.RoleButton).Label(e.Path).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, e.Path).Grow(1).Shrink(1).Basis(0).MaxLines(1)
		ui.Text(c, said).FontSize(fs(12)).TextColor(ink).Shrink(0)
	})
	if row.Clicked() {
		a.later(func() { a.openChange(e, e.Unstaged == 0) })
	}
}

// backWord is what the button that leaves a file or a screen says: back to the graph,
// or, while a merge or the like is stopped halfway, to what is told of it.
func (a *App) backWord() string {
	if a.doing.Kind != "" {
		return locales.DoingBack()
	}
	return locales.DiffBack()
}
