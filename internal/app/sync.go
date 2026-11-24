package app

import (
	"errors"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// fetch gets what the remotes have. It moves none of the branches; the
// tags it may bring are a step, so that undo still knows where it is.
func (a *App) fetch() {
	a.working = locales.Fetching()
	a.operate("fetch", "", a.chosenHash(), a.repo.Fetch)
}

// pull moves the branch checked out forward to its upstream.
func (a *App) pull() {
	a.working = locales.Pulling()
	a.operate("pull", a.repo.Branch(), "", a.repo.Pull)
}

// push sends the branch checked out to its remote. Nothing here moves,
// so there is no step: a push is not taken back.
func (a *App) push() {
	a.working = locales.Pushing()
	a.operate("", "", a.chosenHash(), a.repo.Push)
}

// explain says in the user's words why an operation did not start, or
// what git said.
func (a *App) explain(err error) string {
	switch {
	case errors.Is(err, git.ErrNoRemote):
		return locales.SyncNoRemote()
	case errors.Is(err, git.ErrDetached):
		return locales.SyncDetached()
	case errors.Is(err, git.ErrNoUpstream):
		return locales.SyncNoUpstream()
	case errors.Is(err, git.ErrDiverged):
		return locales.SyncDiverged()
	case errors.Is(err, git.ErrConflicts):
		return locales.MergeConflicts()
	}
	return err.Error()
}
