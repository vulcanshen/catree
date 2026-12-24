package app

import (
	"errors"
	"strings"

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
				// With the branches on its way, where git is set to move
				// them with it.
				before := oplog.Only(step.before, after, a.rebased(step.before, after)...)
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

// rebased returns the branches a rebase moved: the one rebased, and,
// where git is set to move those on its way with it (rebase.updateRefs),
// each that was at a commit of it that the rebase made anew, and is at
// one of the branch as it is now. One made meanwhile, or moved
// elsewhere, is not of it.
func (a *App) rebased(before, after oplog.Snapshot) []string {
	own := []string{before.Head}
	was, is := before.Refs[before.Head], after.Refs[before.Head]
	if was == "" || is == "" || !a.repo.RebaseMovesOthers() {
		return own
	}
	in := func(commit, tip string) bool {
		_, err := a.repo.Git("merge-base", "--is-ancestor", commit, tip)
		return err == nil
	}
	for name, at := range before.Refs {
		to, there := after.Refs[name]
		if name == before.Head || !there || to == at || !strings.HasPrefix(name, "refs/heads/") {
			continue
		}
		if in(at, was) && !in(at, is) && in(to, is) {
			own = append(own, name)
		}
	}
	return own
}
