package git

import "strconv"

// Checkout checks out a branch. It fails, changing nothing, when changes
// not committed would be overwritten.
func (r *Repo) Checkout(branch string) error {
	_, err := r.run("checkout", "-q", branch, "--")
	return err
}

// CheckoutCommit checks out a commit, leaving HEAD detached.
func (r *Repo) CheckoutCommit(hash string) error {
	_, err := r.run("checkout", "-q", "--detach", hash, "--")
	return err
}

// CreateBranch makes a branch at a commit, and checks it out if asked.
func (r *Repo) CreateBranch(name, at string, checkout bool) error {
	if checkout {
		_, err := r.run("checkout", "-q", "-b", name, at, "--")
		return err
	}
	_, err := r.run("branch", "--", name, at)
	return err
}

// DeleteBranch deletes a branch, merged or not: the app's undo brings it
// back. The branch checked out cannot be deleted.
func (r *Repo) DeleteBranch(name string) error {
	_, err := r.run("branch", "-q", "-D", "--", name)
	return err
}

// OnlyOn returns how many commits are on a branch and on nothing else: no
// other branch, no remote's branch, no tag, nor HEAD when it is detached.
// Deleting the branch takes them off the graph.
func (r *Repo) OnlyOn(branch string) (int, error) {
	args := []string{"rev-list", "--count", "refs/heads/" + branch, "--not",
		"--exclude=refs/heads/" + branch, "--exclude=refs/stash", "--exclude=refs/catree/*", "--all"}
	if r.Head() != "" {
		args = append(args, "HEAD")
	}
	out, err := r.Git(args...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// RenameBranch renames a branch, with its configuration.
func (r *Repo) RenameBranch(from, to string) error {
	_, err := r.run("branch", "-m", "--", from, to)
	return err
}

// ValidBranchName reports whether git takes name for a branch.
func (r *Repo) ValidBranchName(name string) bool {
	_, err := r.run("check-ref-format", "--branch", name)
	return err == nil
}

// Reset moves the branch checked out to a commit. Mode says what becomes
// of the changes between the two: "soft" leaves them staged, "mixed" in
// the work tree, not staged, and "hard" throws them away, with every
// change not committed.
func (r *Repo) Reset(mode, hash string) error {
	_, err := r.run("reset", "-q", "--"+mode, hash, "--")
	return err
}
