package git

import (
	"errors"
	"os"
	"slices"
	"strings"
)

// Why a push or a pull cannot start.
var (
	// ErrNoRemote: the repository has no remote to push to.
	ErrNoRemote = errors.New("the repository has no remote")
	// ErrDetached: no branch is checked out to push or pull.
	ErrDetached = errors.New("no branch is checked out")
	// ErrNoUpstream: the branch has no branch of a remote to pull from.
	ErrNoUpstream = errors.New("the branch has no upstream")
	// ErrDiverged: the branch and its upstream both have commits the other
	// has not, so a pull cannot just move the branch forward.
	ErrDiverged = errors.New("the branch and its upstream have diverged")
)

// network runs a git command that talks to a remote. It never waits at a
// terminal for a name or a password: git fails instead, and says so.
func (r *Repo) network(args ...string) error {
	cmd := r.command(args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	_, err := output(cmd, args[0])
	return err
}

// Fetch fetches every remote, and drops the branches they no longer have.
func (r *Repo) Fetch() error {
	return r.network("fetch", "--all", "--prune", "--quiet")
}

// Branch is the branch checked out, "" when HEAD is detached.
func (r *Repo) Branch() string {
	out, err := r.run("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Pull brings the branch checked out up to its upstream, when that only
// moves it forward: commits on both sides are left for a merge or a
// rebase to join.
func (r *Repo) Pull() error {
	if r.Branch() == "" {
		return ErrDetached
	}
	if _, err := r.run("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err != nil {
		return ErrNoUpstream
	}
	err := r.network("pull", "--ff-only", "--quiet")
	if err != nil {
		// Commits on both sides, now that the upstream is fetched?
		out, countErr := r.run("rev-list", "--left-right", "--count", "HEAD...@{upstream}")
		if n := strings.Fields(string(out)); countErr == nil && len(n) == 2 && n[0] != "0" && n[1] != "0" {
			return ErrDiverged
		}
	}
	return err
}

// Push pushes the branch checked out to its upstream. A branch without
// one goes to origin, or to the only remote, under its own name, and that
// becomes its upstream.
func (r *Repo) Push() error {
	branch := r.Branch()
	if branch == "" {
		return ErrDetached
	}
	if _, err := r.run("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		return r.network("push", "--quiet")
	}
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
	return r.network("push", "--quiet", "--set-upstream", remote, branch)
}
