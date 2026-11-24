package git

import (
	"errors"
	"strings"
)

// ErrConflicts: the operation stopped at conflicts, and was given up:
// the repository is as it was before.
var ErrConflicts = errors.New("the changes conflict")

// attempt runs an operation that may stop halfway, as a merge does at
// conflicts, leaving the ref named by state behind. Stopped, it is
// aborted, and the error is ErrConflicts when conflicts stopped it.
func (r *Repo) attempt(state string, args ...string) error {
	_, err := r.run(args...)
	if err == nil {
		return nil
	}
	if _, stopped := r.run("rev-parse", "-q", "--verify", state); stopped != nil {
		return err // refused before it began
	}
	unmerged, _ := r.run("diff", "--name-only", "--diff-filter=U")
	if _, abortErr := r.run(args[0], "--abort"); abortErr != nil {
		return abortErr
	}
	if strings.TrimSpace(string(unmerged)) != "" {
		return ErrConflicts
	}
	return err
}

// Merge merges a branch, or any commit, into the branch checked out:
// forward when it can, with a merge commit and git's message when not. A
// merge with conflicts is aborted. It fails, changing nothing, when
// changes not committed would be overwritten.
func (r *Repo) Merge(name string) error {
	return r.attempt("MERGE_HEAD", "merge", "--no-edit", "--quiet", name)
}

// CherryPick commits again, on what is checked out, what a commit
// changed. With conflicts it is aborted.
func (r *Repo) CherryPick(hash string) error {
	return r.attempt("CHERRY_PICK_HEAD", "cherry-pick", hash)
}

// Revert commits the opposite of what a commit changed, with git's
// message. With conflicts it is aborted.
func (r *Repo) Revert(hash string) error {
	return r.attempt("REVERT_HEAD", "revert", "--no-edit", hash)
}
