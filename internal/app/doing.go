package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// doingTitle says what is stopped halfway, with its names where they are
// known: what is merged and into which branch, or the commit picked or
// reverted and on which.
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
	}
	title, _ := a.doingWords()
	return title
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
					switch d.Kind {
					case "merge":
						heading(locales.DoingCommits(len(d.Commits)))
					case "revert":
						heading(locales.DoingReverted())
					default:
						heading(locales.DoingCommit())
					}
					for _, cm := range d.Commits {
						ui.Row(c.Key(cm.Hash)).Gap(12).Padding(6, 10).Radius(6).AlignItems(ui.Center).FillWidth().Background(t.Surface).Children(func() {
							ui.Text(c, short(cm.Hash)).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
							ui.Text(c, cm.Subject).Grow(1).Shrink(1).Basis(0).MaxLines(1)
							ui.Text(c, cm.Author).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).MaxLines(1)
							ui.Text(c, cm.When.Local().Format("2006-01-02")).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
						})
					}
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
