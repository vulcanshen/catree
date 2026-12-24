package app

import (
	"errors"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/oplog"
	"github.com/vulcanshen/catree/locales"
)

// A rebase is one step however often it stops at conflicts: where the
// refs were before it began is kept until it ends.
type rebaseStep struct {
	label  string
	before oplog.Snapshot
}

// rebase moves the commits of the branch checked out onto another.
func (a *App) rebase(onto string) {
	label := a.current() + " → " + onto
	a.rebaseRun(func() (*rebaseStep, error) {
		before, err := oplog.Take(a.repo)
		if err != nil {
			return nil, err
		}
		return &rebaseStep{label, before}, a.repo.Rebase(onto)
	})
}

// continueRebase goes on once the conflicts are resolved.
func (a *App) continueRebase() {
	if a.conflicts() > 0 {
		return
	}
	step := a.rebasing
	a.rebaseRun(func() (*rebaseStep, error) { return step, a.repo.ContinueRebase() })
}

// rebaseRun runs a part of a rebase, and records the step when it ends.
func (a *App) rebaseRun(do func() (*rebaseStep, error)) {
	if a.busy {
		return
	}
	a.busy = true
	was := a.rebasing
	a.Go(func() {
		step, err := do()
		stopped := errors.Is(err, git.ErrConflicts)
		// One that could not go on, or was under way when another was
		// asked for, is under way still.
		under := err != nil && !stopped && a.repo.Progress().Kind != ""
		if err == nil && step != nil && a.ops != nil {
			if after, snapErr := oplog.Take(a.repo); snapErr == nil {
				// Of the branch rebased alone: it may have been stopped
				// long, and what was done elsewhere meanwhile is not its.
				// Where git is set to move the branches on the way with
				// it, they cannot be told from those: of all that moved.
				before := step.before
				if !a.repo.RebaseMovesOthers() {
					before = oplog.Only(before, after, before.Head)
				}
				a.ops.Record("rebase", step.label, before, after)
			}
		}
		a.Post(func() {
			a.busy = false
			a.rebasing = nil
			switch {
			case stopped:
				a.rebasing = step
			case under && was != nil:
				a.rebasing = was
			case under:
				a.rebasing = step
			}
			a.reload("")
			if err != nil && !stopped {
				a.notice = a.explain(err)
			}
		})
	})
}

// rebaseItem is the menu item that rebases the branch checked out onto
// another.
func (a *App) rebaseItem(m *ui.Menu, name string) {
	branch := a.current()
	if branch == "" || branch == name || a.doing.Kind != "" {
		return
	}
	if m.Item(locales.MenuRebase(branch, name)).Chosen() {
		a.later(func() { a.rebase(name) })
	}
}
