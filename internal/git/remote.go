package git

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// Why a push or a pull cannot start.
var (
	// ErrNoRemote: the repository has no remote to push to.
	ErrNoRemote = errors.New("the repository has no remote")
	// ErrDetached: no branch is checked out to push or pull.
	ErrDetached = errors.New("no branch is checked out")
	// ErrNoUpstream: the branch has no branch of a remote to pull from.
	ErrNoUpstream = errors.New("the branch has no upstream")
)

// network runs a git command that talks to a remote, with what lets it
// in at the hosts the user is signed in on. It never waits at a terminal
// for a name or a password: git fails instead, and says so.
func (r *Repo) network(args ...string) error {
	if r.Told != nil {
		// Told how far it is, in the place of told nothing.
		for i, arg := range args {
			if arg == "--quiet" {
				args[i] = "--progress"
			}
		}
	}
	cmd := r.command(args...)
	var creds []Cred
	if r.Auth != nil {
		creds = r.Auth()
	}
	cmd.Env = withCreds(bundled.Environ(), creds)
	n, run := &r.net, &netCmd{}
	n.Lock()
	if n.stop {
		n.Unlock()
		return ErrStopped
	}
	if n.cmds == nil {
		n.cmds = map[*exec.Cmd]*netCmd{}
	}
	n.cmds[cmd] = run
	n.Unlock()
	began := time.Now()
	said, err := followHeard(cmd, r.Told, func() {
		// Started: asked to stop before, it is stopped now.
		n.Lock()
		first := !run.started
		run.started = true
		stop := first && n.stop
		run.stopped = run.stopped || stop
		n.Unlock()
		if stop {
			bundled.End(cmd)
		}
	})
	n.Lock()
	stopped := run.stopped
	delete(n.cmds, cmd)
	n.Unlock()
	switch {
	case err == nil:
		return nil
	case stopped:
		return ErrStopped
	case said != "":
		return failed(cmd, began, fmt.Sprintf("git %s: %s", args[0], said), err)
	}
	return failed(cmd, began, fmt.Sprintf("git %s: %v", args[0], err), err)
}

// ErrStopped is what git was doing with a remote, given up by the user.
var ErrStopped = errors.New("stopped")

// StopNetwork gives up what git does with a remote, now and until
// LetNetwork: each ends with ErrStopped, and so does one not begun yet,
// as the fetch of a pull that was still asking what to pull.
func (r *Repo) StopNetwork() {
	n := &r.net
	n.Lock()
	defer n.Unlock()
	n.stop = true
	for cmd, run := range n.cmds {
		if run.started && !run.stopped {
			run.stopped = true
			bundled.End(cmd)
		}
	}
}

// LetNetwork lets git talk to a remote again after StopNetwork: what
// was stopped is over.
func (r *Repo) LetNetwork() {
	r.net.Lock()
	r.net.stop = false
	r.net.Unlock()
}

// stopped reports whether what is done with a remote was given up.
func (r *Repo) stopped() bool {
	r.net.Lock()
	defer r.net.Unlock()
	return r.net.stop
}

// Fetch fetches every remote, and drops the branches they no longer have.
func (r *Repo) Fetch() error {
	return r.network("fetch", "--all", "--prune", "--quiet")
}

// ErrSilent is a remote that said nothing for too long: it was given up.
var ErrSilent = errors.New("a remote stopped answering")

// FetchUnlessSilent is Fetch for when nobody waits for it, as in the
// background: it is given up, with ErrSilent, once git has said nothing
// for as long as silent, as it does of a remote that takes the connection
// and never answers. A fetch that brings much is not given up for taking
// long: git tells how far it is all the while.
func (r *Repo) FetchUnlessSilent(silent time.Duration) error {
	return r.unlessSilent(silent, "fetch", "--all", "--prune", "--progress")
}

// unlessSilent runs what git does with a remote, which tells how far it
// is as args ask it to, and gives it up with ErrSilent once it has said
// nothing for as long as silent.
func (r *Repo) unlessSilent(silent time.Duration, args ...string) error {
	cmd := r.command(args...)
	var creds []Cred
	if r.Auth != nil {
		creds = r.Auth()
	}
	cmd.Env = withCreds(bundled.Environ(), creds)
	var gave atomic.Bool
	// Counted from when git is started, which is the first it is heard
	// of: stopped before, there is nothing yet to stop.
	var wait *time.Timer
	defer func() {
		if wait != nil {
			wait.Stop()
		}
	}()
	began := time.Now()
	said, err := followHeard(cmd, r.Told, func() {
		if wait != nil {
			wait.Reset(silent)
			return
		}
		wait = time.AfterFunc(silent, func() {
			gave.Store(true)
			bundled.Stop(cmd)
		})
	})
	switch {
	case err == nil:
		// Done, though the count ended as it was: not given up.
		return nil
	case gave.Load():
		return ErrSilent
	case said != "":
		return failed(cmd, began, "git "+args[0]+": "+said, err)
	}
	return err
}

// How long a remote may say nothing of the branch a request is to be
// merged into before it is taken as it was fetched last: as long as one
// fetched in the background may, and long for one that only answers
// slowly.
const baseSilence = 90 * time.Second

// Branch is the branch checked out, "" when HEAD is detached.
func (r *Repo) Branch() string {
	out, err := r.run("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ErrDiverged is a pull that found commits on both sides: the branch has
// some its upstream has not, and the upstream some the branch has not.
var ErrDiverged = errors.New("the branch and its upstream both have commits")

// Pull fetches the upstream of the branch checked out and moves the
// branch forward to it. When the branch has commits of its own too, it
// moves nothing and fails with ErrDiverged: PullMerge or PullRebase then
// brings the two together.
func (r *Repo) Pull() error {
	if r.Branch() == "" {
		return ErrDetached
	}
	if r.Progress().Kind != "" {
		return ErrUnderWay // before it asks how to bring the two together
	}
	if _, err := r.run("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err != nil {
		return ErrNoUpstream
	}
	if err := r.network("fetch", "--quiet"); err != nil {
		return err
	}
	if r.stopped() {
		return ErrStopped // given up as the fetch ended: nothing is merged
	}
	out, err := r.run("rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err != nil {
		return err
	}
	if sides := strings.Fields(string(out)); len(sides) == 2 && sides[0] != "0" && sides[1] != "0" {
		return ErrDiverged
	}
	return r.PullMerge()
}

// PullMerge merges the upstream, as last fetched, into the branch checked
// out: with a merge commit when both sides have commits. Conflicts stop
// it as they stop a merge.
func (r *Repo) PullMerge() error {
	return r.attempt("MERGE_HEAD", "merge", "--no-edit", "--quiet", "@{upstream}")
}

// PullRebase makes the commits of the branch checked out again on its
// upstream, as last fetched. Conflicts stop it as they stop a rebase.
func (r *Repo) PullRebase() error { return r.Rebase("@{upstream}") }

// ErrRejected is a push the remote refused: its branch has commits the
// one pushed has not, or had them, as after an amend or a rebase.
var ErrRejected = errors.New("the remote has commits this branch has not")

// rejected tells a push the remote refused for its commits from one that
// failed otherwise.
func rejected(err error) error {
	if err != nil {
		for _, sign := range []string{"non-fast-forward", "fetch first", "stale info", "[rejected]"} {
			if strings.Contains(err.Error(), sign) {
				return ErrRejected
			}
		}
	}
	return err
}

// ForcePush pushes the branch checked out over what a branch of its
// remote has, whose commits that it has not are lost: unless the remote
// has moved since the last fetch, which fails as ErrRejected. The branch
// there is the one named, as the push refused was to it, or with "" the
// one it follows. Where to is always said: left to the configuration, a
// push may go to a branch that was not meant, or take others along.
func (r *Repo) ForcePush(name string) error {
	branch, remote, ref, err := r.forceTo(name)
	if err != nil {
		return err
	}
	return rejected(r.network("push", "--quiet", "--force-with-lease", remote, "refs/heads/"+branch+":"+ref))
}

// ForceLoses returns how many commits the branch a ForcePush would push
// over has, as of the last fetch, that the branch checked out has not:
// those a push over it loses. The branch there is told as for ForcePush.
func (r *Repo) ForceLoses(name string) int {
	_, remote, ref, err := r.forceTo(name)
	if err != nil {
		return 0
	}
	// Of the branch followed, as git has it, wherever the remote is set
	// to put what it fetches; of another, where a remote usually does.
	there := "refs/remotes/" + remote + "/" + strings.TrimPrefix(ref, "refs/heads/")
	if _, followed, ok := r.upstreamOf(r.Branch()); ok && followed == ref {
		there = "@{upstream}"
	}
	out, err := r.run("rev-list", "--count", "HEAD.."+there)
	if err != nil {
		return 0 // not fetched: nothing is known of it
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// forceTo tells where a ForcePush goes: the branch checked out, the
// remote, and the ref there.
func (r *Repo) forceTo(name string) (branch, remote, ref string, err error) {
	branch = r.Branch()
	if branch == "" {
		return "", "", "", ErrDetached
	}
	remote, ref, ok := r.upstreamOf(branch)
	if !ok {
		// Not pushed yet: where a first push goes.
		out, err := r.run("remote")
		if err != nil {
			return "", "", "", err
		}
		remotes := strings.Fields(string(out))
		if len(remotes) == 0 {
			return "", "", "", ErrNoRemote
		}
		remote, ref = remotes[0], "refs/heads/"+branch
		if slices.Contains(remotes, "origin") {
			remote = "origin"
		}
	}
	switch {
	case name != "":
		ref = "refs/heads/" + name
	case ref != "refs/heads/"+branch:
		// One of another name is this one's to replace only where
		// pushes are set to go to what is followed.
		out, _ := r.run("config", "--get", "push.default")
		if to := strings.TrimSpace(string(out)); to != "upstream" && to != "tracking" {
			return "", "", "", ErrOtherName
		}
	}
	return branch, remote, ref, nil
}

// Push pushes the branch checked out to its upstream. A branch without
// one goes to origin, or to the only remote, under its own name, and that
// becomes its upstream. The remote refusing it for commits of its own is
// ErrRejected.
func (r *Repo) Push() error {
	branch := r.Branch()
	if branch == "" {
		return ErrDetached
	}
	if _, err := r.run("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		err := r.network("push", "--quiet")
		if err != nil && strings.Contains(err.Error(), "does not match") {
			if _, _, ok := r.Follows(branch); ok {
				return ErrOtherName
			}
		}
		return rejected(err)
	}
	return r.PushNew(branch)
}

// ErrOtherName is a push git refused because the branch follows a branch
// of the remote that has another name: where it goes is to be chosen,
// and PushAs sends it there.
var ErrOtherName = errors.New("the branch follows one of another name")

// Follows is what a branch follows, when that is a branch of a remote:
// the remote, and the name of the branch there.
func (r *Repo) Follows(branch string) (remote, name string, ok bool) {
	remote, ref, ok := r.upstreamOf(branch)
	return remote, strings.TrimPrefix(ref, "refs/heads/"), ok
}

// PushAs pushes a branch to the remote it follows, to the branch named
// there, which it follows from then on: the one it follows already, one
// of its own name, or any other.
func (r *Repo) PushAs(branch, name string) error {
	remote, _, ok := r.upstreamOf(branch)
	if !ok {
		return r.PushNew(branch)
	}
	return rejected(r.network("push", "--quiet", "--set-upstream", remote, "refs/heads/"+branch+":refs/heads/"+name))
}

// PushNew pushes a branch that has no upstream to origin, or to the only
// remote, under its own name, and that becomes its upstream.
func (r *Repo) PushNew(branch string) error {
	out, err := r.run("remote")
	if err != nil {
		return err
	}
	remotes := strings.Fields(string(out))
	if len(remotes) == 0 {
		return ErrNoRemote
	}
	remote := remotes[0]
	if slices.Contains(remotes, "origin") {
		remote = "origin"
	}
	return rejected(r.network("push", "--quiet", "--set-upstream", remote, branch))
}

// upstreamOf is what a branch follows: the remote, and the ref there.
func (r *Repo) upstreamOf(branch string) (remote, ref string, ok bool) {
	get := func(key string) string {
		out, _ := r.run("config", "--get", "branch."+branch+"."+key)
		return strings.TrimSpace(string(out))
	}
	remote, ref = get("remote"), get("merge")
	return remote, ref, remote != "" && remote != "." && ref != ""
}

// PullBranch moves a branch that is not checked out forward to what its
// upstream has now. With commits of its own too it moves nothing and
// fails with ErrDiverged: bringing the two together takes a checkout.
func (r *Repo) PullBranch(branch string) error {
	remote, ref, ok := r.upstreamOf(branch)
	if !ok {
		return ErrNoUpstream
	}
	err := rejected(r.network("fetch", "--quiet", remote, ref+":refs/heads/"+branch))
	if errors.Is(err, ErrRejected) {
		return ErrDiverged
	}
	return err
}

// PushBranch pushes a branch, checked out or not, to its upstream, or as
// PushNew does when it has none.
func (r *Repo) PushBranch(branch string) error {
	remote, ref, ok := r.upstreamOf(branch)
	if !ok {
		return r.PushNew(branch)
	}
	return rejected(r.network("push", "--quiet", remote, "refs/heads/"+branch+":"+ref))
}

// A RemoteAt is a remote of the repository: its name, and its address as
// the repository has it.
type RemoteAt struct {
	Name string
	URL  string
}

// Remotes returns the remotes of the repository, by name.
func (r *Repo) Remotes() []RemoteAt {
	out, err := r.run("config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		return nil // none
	}
	var remotes []RemoteAt
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		key, address, _ := strings.Cut(line, " ")
		name := strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".url")
		if name != "" && !slices.ContainsFunc(remotes, func(have RemoteAt) bool { return have.Name == name }) {
			remotes = append(remotes, RemoteAt{name, address})
		}
	}
	slices.SortFunc(remotes, func(a, b RemoteAt) int { return strings.Compare(a.Name, b.Name) })
	return remotes
}

// RemoteURL is where the repository's remote is: origin's address, or the
// only remote's, "" without one. It is the address as the repository has
// it, which names the host it is on: not what git makes of it by the
// user's rules, which may send it another way.
func (r *Repo) RemoteURL() string {
	out, err := r.run("remote")
	if err != nil {
		return ""
	}
	remotes := strings.Fields(string(out))
	if len(remotes) == 0 {
		return ""
	}
	remote := remotes[0]
	if slices.Contains(remotes, "origin") {
		remote = "origin"
	}
	address, err := r.Git("config", "--get", "remote."+remote+".url")
	if err != nil || address == "" {
		address, _ = r.Git("remote", "get-url", remote)
	}
	return address
}

// PullFiles fetches the commit a ref of the remote is at, as that of a
// request to merge is, and returns what it changes since it left a
// branch of the remote: the commit they parted at, and the files changed
// from there to head.
func (r *Repo) PullFiles(ref, head, base string) (from string, files []FileChange, err error) {
	remote := "origin"
	if out, rerr := r.run("remote"); rerr == nil {
		if names := strings.Fields(string(out)); len(names) > 0 && !slices.Contains(names, remote) {
			remote = names[0]
		}
	}
	if _, has := r.run("cat-file", "-e", head+"^{commit}"); has != nil {
		if err := r.network("fetch", "--quiet", remote, ref); err != nil {
			return "", nil, err
		}
	}
	// The branch as the remote has it now: as it was fetched last it may
	// be behind where the request left it, and what was merged since
	// would be told as the request's. Where it cannot be fetched, as it
	// was is what there is.
	tracked := "refs/remotes/" + remote + "/" + base
	if err := r.unlessSilent(baseSilence, "fetch", "--progress", remote, "+refs/heads/"+base+":"+tracked); err != nil {
		if _, has := r.run("rev-parse", "-q", "--verify", tracked); has != nil {
			return "", nil, err
		}
	}
	from, err = r.Git("merge-base", head, remote+"/"+base)
	if err != nil {
		return "", nil, err
	}
	files, err = r.Between(from, head)
	return from, files, err
}

// Between returns the files that are not the same in two commits: what
// would change from the first to make the second.
func (r *Repo) Between(from, to string) ([]FileChange, error) {
	out, err := r.run("diff", "--name-status", "-M", "-z", from, to)
	if err != nil {
		return nil, err
	}
	var files []FileChange
	parts := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		fc := FileChange{Status: parts[i][0], Path: parts[i+1]}
		if (fc.Status == 'R' || fc.Status == 'C') && i+2 < len(parts) {
			fc.OldPath, fc.Path = parts[i+1], parts[i+2]
			i++
		}
		files = append(files, fc)
	}
	return files, nil
}

// Aside is the repository for what is done with a remote beside what the
// user asked for and may give up, as the files of a request read while a
// push is under way: StopNetwork does not end it, and it is not told how
// far it is.
func (r *Repo) Aside() *Repo { return &Repo{Dir: r.Dir, Bin: r.Bin, Auth: r.Auth} }
