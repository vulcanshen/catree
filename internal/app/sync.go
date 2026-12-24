package app

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// fetch gets what the remotes have. It moves none of the branches; the
// tags it may bring are a step, so that undo still knows where it is.
func (a *App) fetch() {
	// Something else running, none is begun: nothing is said of it, and
	// what is known of the last stays.
	if !a.busy {
		a.fetchFailed = false
		a.working = locales.Fetching()
	}
	// What the host has is asked again too: its requests, and the one shown.
	a.pullsChanged()
	a.refreshPull()
	a.operate("fetch", "", a.chosenHash(), func() error {
		err := a.repo.Fetch()
		a.Post(func() { a.fetchEnded(err) })
		return err
	})
}

// stopNetwork gives up what is under way with a remote.
func (a *App) stopNetwork() {
	if !a.busy || a.working == "" || a.stopping {
		return
	}
	a.stopping = true
	// Now, and for what of it has not begun: let again as it ends.
	a.repo.StopNetwork()
}

// couldNotFetch is how git names a remote it could not fetch, among all.
var couldNotFetch = regexp.MustCompile(`could not fetch (\S+)`)

// fetchEnded keeps how the last fetch ended, asked for or not: failed, it is
// told where it is seen, on the tab, on the button that fetches and on
// the remotes it failed for, until one succeeds.
func (a *App) fetchEnded(err error) {
	if errors.Is(err, git.ErrStopped) {
		return // given up: what is known of the last stays
	}
	a.fetchFailed, a.fetchErr, a.fetchOf = err != nil, "", nil
	if err == nil {
		return
	}
	a.fetchErr = a.explain(err)
	for _, m := range couldNotFetch.FindAllStringSubmatch(err.Error(), -1) {
		a.fetchOf = append(a.fetchOf, m[1])
	}
}

// unfetched reports whether the last fetch failed for a remote.
func (a *App) unfetched(remote string) bool {
	return a.fetchFailed && (len(a.fetchOf) == 0 || slices.Contains(a.fetchOf, remote))
}

// fetchQuietly fetches in the background: nothing shows but what the
// remotes brought, and a failure is kept for the tab to tell, not said.
func (a *App) fetchQuietly() {
	// One at a time: the next is not begun while the last has not ended,
	// as with a remote that is slow to say it cannot be reached.
	if a.busy || a.doing.Kind != "" || a.fetching {
		return
	}
	a.fetching = true
	a.Go(func() {
		err := a.repo.FetchUnlessSilent(fetchSilence)
		a.Post(func() {
			a.fetching = false
			was := a.fetchErr
			a.fetchEnded(err)
			if err != nil && a.fetchErr != was {
				a.failed(applog.Fetch, err, a.fetchErr)
			}
			if err == nil {
				// What the host has is asked again with it, as with a
				// fetch asked for.
				a.pullsChanged()
				a.refreshPull()
			}
			a.Refresh()
		})
	})
}

// apart is how many commits there are to pull, and to push, in all the
// branches of the repository together, as of the last fetch: those their
// upstreams have that they have not, and those they have that their
// upstreams have not. It is of them all, not of the one checked out alone:
// the buttons of the toolbar tell that something is left to pull or to
// push somewhere, and the sidebar in which branch.
func (a *App) apart() (behind, ahead int) {
	for _, ref := range a.refs {
		if ref.Kind == git.Branch {
			behind, ahead = behind+ref.Behind, ahead+ref.Ahead
		}
	}
	return behind, ahead
}

// fetchSilence is how long a fetch in the background may say nothing
// before it is given up: a remote that takes the connection and never
// answers would keep it for good.
const fetchSilence = 90 * time.Second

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

// pull brings the upstream's commits into the branch checked out. With
// commits on both sides it asks how, moving nothing yet.
func (a *App) pull() {
	if !a.settled() || a.busy {
		return
	}
	a.working = locales.Pulling()
	a.operate("pull", a.repo.Branch(), "", func() error {
		err := a.repo.Pull()
		if errors.Is(err, git.ErrDiverged) {
			// Asked how, nothing was moved by it: no step, whatever was
			// done elsewhere while it waited on the remote.
			a.Post(func() { a.diverged = true })
			return errAsked
		}
		return stopped(err)
	})
}

// pullMerge merges the upstream in, after a pull found commits on both
// sides.
func (a *App) pullMerge() {
	if !a.settled() || a.busy {
		return
	}
	a.working = locales.Pulling()
	a.operate("pull", a.repo.Branch(), "", func() error { return stopped(a.repo.PullMerge()) })
}

// pullRebase rebases the branch onto its upstream instead: a rebase like
// any other, which stops at conflicts and is one step.
func (a *App) pullRebase() {
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Head && ref.Upstream != "" {
			a.rebase(ref.Upstream)
		}
	}
}

// divergedView asks, after a pull found commits on both sides, how to
// bring them together.
func (a *App) divergedView(c *ui.Context) {
	switch ui.AlertDialog(c, &a.diverged, locales.PullAskTitle(a.current()), locales.PullAskBody(),
		locales.DialogCancel(), locales.PullAskRebase(), locales.PullAskMerge()) {
	case 1:
		a.later(a.pullRebase)
	case 2:
		a.later(a.pullMerge)
	}
}

// push sends the branch checked out to its remote. Nothing here moves,
// so there is no step: a push is not taken back.
func (a *App) push() {
	if a.busy {
		return // not begun, it is not said to be
	}
	a.working = locales.Pushing()
	a.operate("", "", a.chosenHash(), func() error {
		err := a.repo.Push()
		if errors.Is(err, git.ErrRejected) {
			// Asked rather than said: it can be pushed over what is there.
			lost := a.repo.ForceLoses("")
			a.Post(func() { a.forcing, a.forceTo, a.forceLost = true, "", lost })
			return nil
		}
		if errors.Is(err, git.ErrOtherName) {
			// Asked too: git will not choose between the branch it
			// follows and one of its own name.
			branch := a.repo.Branch()
			if remote, name, ok := a.repo.Follows(branch); ok {
				a.Post(func() { a.pushAsk = pushAsk{true, branch, remote, remote + "/" + name, branch} })
				return nil
			}
		}
		return err
	})
}

// pushAsk asks where a branch that follows one of another name is pushed:
// the name of the branch of the remote is written, its own offered. There
// is the branch it follows now, said and not offered: written, it goes
// there as before.
type pushAsk struct {
	open                        bool
	branch, remote, there, name string
}

// pushAskView asks it, after git refused the push.
func (a *App) pushAskView(c *ui.Context) {
	d := &a.pushAsk
	submit := func() {
		branch, name := d.branch, strings.TrimSpace(d.name)
		if name == "" {
			return
		}
		d.open = false
		a.later(func() {
			if a.busy {
				return
			}
			a.working = locales.Pushing()
			a.operate("", "", a.chosenHash(), func() error {
				err := a.repo.PushAs(branch, name)
				if errors.Is(err, git.ErrRejected) {
					lost := a.repo.ForceLoses(name)
					a.Post(func() { a.forcing, a.forceTo, a.forceLost = true, name, lost })
					return nil
				}
				return err
			})
		})
	}
	ui.Modal(c, &d.open, func() {
		ui.Column(c).Gap(12).Width(fs(420)).Children(func() {
			ui.Text(c, locales.PushAskTitle(d.branch)).FontSize(fs(15)).Bold()
			ui.Text(c, locales.PushAskBody(d.branch, d.there, d.remote)).FontSize(fs(12)).TextColor(c.Theme().TextMuted)
			if ui.TextInput(c, &d.name).Label(locales.PushAskName(d.remote)).Placeholder(locales.PushAskName(d.remote)).AutoFocus().FillWidth().Submitted() {
				submit()
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					d.open = false
				}
				if unless(c, ui.PrimaryButton(c, locales.PushAskConfirm(d.remote)), why(strings.TrimSpace(d.name) == "", locales.OffNoName())).Clicked() {
					submit()
				}
			})
		})
	})
}

// told is a failure already in the user's words.
type told string

func (t told) Error() string { return string(t) }

// pullBranch brings the upstream's commits into one branch: as pull for
// the one checked out, else forward only, which touches no file.
func (a *App) pullBranch(ref git.Ref) {
	if ref.Head {
		a.pull()
		return
	}
	if a.busy {
		return
	}
	a.working, a.workingOn = locales.Pulling(), ref.Name
	a.operate("pull", ref.Name, a.chosenHash(), func() error { return a.repo.PullBranch(ref.Name) })
}

// pushBranch sends one branch to its remote: as push for the one checked
// out, which can ask to push over what is there.
func (a *App) pushBranch(ref git.Ref) {
	if ref.Head {
		a.push()
		return
	}
	if a.busy {
		return
	}
	a.working, a.workingOn = locales.Pushing(), ref.Name
	a.operate("", "", a.chosenHash(), func() error {
		err := a.repo.PushBranch(ref.Name)
		if errors.Is(err, git.ErrRejected) {
			return told(locales.SyncBranchRejected())
		}
		return err
	})
}

// forcePush pushes the branch checked out over what its upstream has.
func (a *App) forcePush() {
	if a.busy {
		return
	}
	a.working = locales.Pushing()
	to := a.forceTo
	a.operate("", "", a.chosenHash(), func() error { return a.repo.ForcePush(to) })
}

// forceView asks, after the remote refused a push, whether to push over
// what it has: with how many commits of others would be lost, when the
// branch is behind, or none, when it only made its own again.
func (a *App) forceView(c *ui.Context) {
	// Of the branch the push goes over, which is not always the one
	// followed: it may have somebody else's commits.
	message := locales.ForceAskRewritten()
	if n := a.forceLost; n > 0 {
		message = locales.ForceAskBehind(n)
	}
	answer := ui.AlertDialog(c, &a.forcing, locales.ForceAskTitle(a.current()), message,
		locales.DialogCancel(), locales.ForceAskConfirm())
	if answer == 1 {
		a.later(a.forcePush)
	}
}

// pushed reports whether the commit checked out is on the upstream of its
// branch, as of the last fetch: changing it there takes a push over it.
func (a *App) pushed() bool {
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Head {
			return ref.Upstream != "" && ref.Ahead == 0
		}
	}
	return false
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
	case errors.Is(err, git.ErrRejected):
		return locales.ForceStale()
	case errors.Is(err, git.ErrDiverged):
		return locales.SyncBranchDiverged()
	case errors.Is(err, git.ErrUnderWay):
		return locales.OffUnderWay(a.repo.Progress().Kind)
	case errors.Is(err, git.ErrStopped):
		return locales.SyncStopped()
	case errors.Is(err, git.ErrSilent):
		return locales.SyncSilent()
	}
	if said, ok := err.(told); ok {
		return string(said)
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
	// A name that is the start of another, up to a slash: git keeps
	// branches as files, and one cannot be a file and a folder.
	if m := nameClash.FindStringSubmatch(err.Error()); m != nil {
		return locales.SyncNameClash(m[2], m[1])
	}
	return err.Error()
}

var nameClash = regexp.MustCompile(`cannot lock ref 'refs/heads/([^']+)': 'refs/heads/([^']+)' exists`)
