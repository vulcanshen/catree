package app

import (
	"errors"
	"strings"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// fetch gets what the remotes have. It moves none of the branches; the
// tags it may bring are a step, so that undo still knows where it is.
func (a *App) fetch() {
	a.fetchFailed = false
	a.working = locales.Fetching()
	a.operate("fetch", "", a.chosenHash(), a.repo.Fetch)
}

// fetchQuietly fetches in the background: nothing shows but what the
// remotes brought, and a failure is kept for the tab to tell, not said.
func (a *App) fetchQuietly() {
	if a.busy || a.doing.Kind != "" {
		return
	}
	a.Go(func() {
		err := a.repo.Fetch()
		a.Post(func() {
			a.fetchFailed = err != nil
			a.Refresh()
		})
	})
}

// behind is how many commits the upstream of the branch checked out has
// that it has not, as of the last fetch.
func (a *App) behind() int {
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Head {
			return ref.Behind
		}
	}
	return 0
}

// pull brings the upstream's commits into the branch checked out.
func (a *App) pull() {
	a.working = locales.Pulling()
	a.operate("pull", a.repo.Branch(), "", func() error { return stopped(a.repo.Pull()) })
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
	}
	// Git's own words for the commonest refusal of all.
	if strings.Contains(err.Error(), "would be overwritten") {
		// It lists the files, each on a line after a tab.
		var files []string
		for _, line := range strings.Split(err.Error(), "\n") {
			if file, ok := strings.CutPrefix(line, "\t"); ok {
				files = append(files, file)
			}
		}
		if len(files) == 0 {
			return locales.UndoLocalChanges()
		}
		return locales.LocalChangesInTheWay(strings.Join(files, ", "))
	}
	return err.Error()
}
