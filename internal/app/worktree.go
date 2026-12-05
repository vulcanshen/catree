package app

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// A treeDialog asks where to check a branch out beside the repository:
// the directory, and, for a branch that is checked out somewhere already
// and cannot be twice, the name of a new one that starts from it.
type treeDialog struct {
	open   bool
	branch string
	taken  bool // checked out already: a new branch is made of it
	fresh  string
	// Where it goes, and what it is called there: apart, as where a
	// clone goes, so that the name shows whole however long the way is.
	parent, name string
	busy         bool
	err          string
}

// askNewWorktree opens the dialog for a branch, with a directory beside
// that of the repository, named after both.
func (a *App) askNewWorktree(branch string) {
	home := a.repo.Dir
	taken := false
	for i, w := range a.trees {
		if i == 0 {
			home = w.Path // the repository itself, whichever of its directories this is
		}
		taken = taken || w.Branch == branch
	}
	for _, ref := range a.refs {
		taken = taken || ref.Kind == git.Branch && ref.Name == branch && ref.Head
	}
	a.treeDialog = treeDialog{open: true, branch: branch, taken: taken,
		parent: filepath.Dir(home), name: filepath.Base(home) + "-" + strings.ReplaceAll(branch, "/", "-")}
}

// path is the directory asked for, and nothing while either part of it
// is missing.
func (d *treeDialog) path() string {
	parent, name := strings.TrimSpace(d.parent), strings.TrimSpace(d.name)
	if parent == "" || name == "" {
		return ""
	}
	return filepath.Join(parent, name)
}

// submitWorktree adds the directory, then opens it in a tab of its own:
// it is added to be worked in.
func (a *App) submitWorktree() {
	d := &a.treeDialog
	fresh := strings.TrimSpace(d.fresh)
	if d.busy || d.path() == "" || d.taken && fresh == "" {
		return
	}
	path := d.path()
	if d.taken {
		if !a.repo.ValidBranchName(fresh) {
			d.err = locales.BranchNameInvalid()
			return
		}
		for _, ref := range a.refs {
			if ref.Kind == git.Branch && ref.Name == fresh {
				d.err = locales.BranchNameTaken()
				return
			}
		}
	}
	d.busy, d.err = true, ""
	branch := d.branch
	a.Go(func() {
		err := a.repo.AddWorktree(path, branch, fresh)
		a.Post(func() {
			d.busy = false
			if err != nil {
				d.err = a.saying(applog.Git, err)
				if errors.Is(err, git.ErrExists) {
					d.err = locales.WorktreeExists(tilde(path))
				}
				return
			}
			d.open = false
			a.reload(a.head)
			if a.OpenDir != nil {
				a.OpenDir(path)
			}
		})
	})
}

func (a *App) treeDialogView(c *ui.Context) {
	d := &a.treeDialog
	ui.Modal(c, &d.open, func() {
		t := c.Theme()
		ui.Column(c).Gap(12).Width(fs(560)).Label(locales.WorktreeTitle(d.branch)).Children(func() {
			ui.Text(c, locales.WorktreeTitle(d.branch)).FontSize(fs(15)).Bold()
			if d.taken {
				// A branch is in one directory at a time.
				ui.Text(c, locales.WorktreeTaken(d.branch)).FontSize(fs(12)).TextColor(t.TextMuted)
				ui.TextInput(c.Key("fresh"), &d.fresh).Label(locales.BranchName()).Placeholder(locales.BranchName()).AutoFocus().Disabled(d.busy).FillWidth()
			}
			setting(c, locales.CloneInto(), func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.TextInput(c.Key("parent"), &d.parent).Label(locales.CloneInto()).Disabled(d.busy).Grow(1).Shrink(1).Basis(0)
					if unless(c, ui.Button(c, locales.CloneBrowse()), either(why(d.busy, locales.OffBusy()), why(a.PickFolder == nil, locales.OffUnavailable()))).Clicked() {
						if picked := a.PickFolder(); picked != "" {
							d.parent = picked
						}
					}
				})
			})
			setting(c, locales.CloneName(), func() {
				if ui.TextInput(c.Key("name"), &d.name).Label(locales.CloneName()).Disabled(d.busy).FillWidth().Submitted() {
					a.later(a.submitWorktree)
				}
			})
			if d.err != "" {
				ui.Text(c, d.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if unless(c, ui.Button(c, locales.DialogCancel()), why(d.busy, locales.OffBusy())).Clicked() {
					d.open = false
				}
				if d.busy {
					busyButton(c, "adding-tree", locales.WorktreeAdding())
					return
				}
				off := either(why(d.path() == "", locales.OffNoFolder()), why(d.taken && strings.TrimSpace(d.fresh) == "", locales.OffNoName()))
				if unless(c, ui.PrimaryButton(c, locales.WorktreeAdd()), off).Clicked() {
					a.later(a.submitWorktree)
				}
			})
		})
	})
}
