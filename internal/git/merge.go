package git

import "errors"

// ErrConflicts: the merge stopped at conflicts, and was given up: the
// repository is as it was before.
var ErrConflicts = errors.New("the merge has conflicts")

// Merge merges a branch, or any commit, into the branch checked out:
// forward when it can, with a merge commit and git's message when not. A
// merge with conflicts is aborted. It fails, changing nothing, when
// changes not committed would be overwritten.
func (r *Repo) Merge(name string) error {
	_, err := r.run("merge", "--no-edit", "--quiet", name)
	if err == nil {
		return nil
	}
	if _, stopped := r.run("rev-parse", "-q", "--verify", "MERGE_HEAD"); stopped == nil {
		if _, abortErr := r.run("merge", "--abort"); abortErr != nil {
			return abortErr
		}
		return ErrConflicts
	}
	return err
}
