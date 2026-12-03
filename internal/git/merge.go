package git

import (
	"errors"
	"os"
	"strings"
)

// ErrConflicts: the operation stopped at conflicts, and waits for them
// to be resolved: Progress says what is under way.
var ErrConflicts = errors.New("the changes conflict")

// ErrUnderWay: a merge, a cherry-pick, a revert or a rebase is stopped
// halfway, and nothing of the kind begins before it is concluded or given
// up.
var ErrUnderWay = errors.New("an operation is under way")

// A Progress is an operation stopped halfway, which a commit concludes
// and Abort gives up.
type Progress struct {
	Kind    string // "merge", "cherry-pick", "revert" or "rebase"; "" when nothing is under way
	Message string // the message git prepared for the commit that concludes it
}

var states = []struct{ ref, kind string }{
	{"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"},
}

// Progress reports the operation stopped halfway, if there is one.
func (r *Repo) Progress() Progress {
	for _, s := range states {
		if _, err := r.run("rev-parse", "-q", "--verify", s.ref); err != nil {
			continue
		}
		p := Progress{Kind: s.kind}
		if path, err := r.Git("rev-parse", "--path-format=absolute", "--git-path", "MERGE_MSG"); err == nil {
			if data, err := os.ReadFile(path); err == nil {
				// Without the lines git comments out.
				var lines []string
				for _, line := range strings.Split(string(data), "\n") {
					if !strings.HasPrefix(line, "#") {
						lines = append(lines, line)
					}
				}
				p.Message = strings.TrimSpace(strings.Join(lines, "\n"))
			}
		}
		return p
	}
	if r.rebasing() {
		return Progress{Kind: "rebase"}
	}
	return Progress{}
}

// rebasing reports whether a rebase is stopped halfway.
func (r *Repo) rebasing() bool {
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		if path, err := r.Git("rev-parse", "--path-format=absolute", "--git-path", dir); err == nil && exists(path) {
			return true
		}
	}
	return false
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// Rebase moves the commits of the branch checked out onto another
// branch, or any commit: they are made again there, one by one. It stops
// at a commit that conflicts, for ContinueRebase to go on from.
func (r *Repo) Rebase(onto string) error {
	_, err := r.run("rebase", "--quiet", onto)
	return r.rebaseStopped(err)
}

// ContinueRebase goes on with a rebase whose conflicts are resolved and
// staged, keeping the message of the commit it stopped at. It may stop
// again at the next.
func (r *Repo) ContinueRebase() error {
	_, err := r.run("-c", "core.editor=true", "rebase", "--continue")
	if err != nil && r.rebasing() && !r.unmerged() {
		// Resolved to what is already there: the commit is empty, and
		// left out.
		if _, clean := r.run("diff", "--cached", "--quiet"); clean == nil {
			_, err = r.run("rebase", "--skip")
		}
	}
	return r.rebaseStopped(err)
}

// rebaseStopped tells a rebase that waits at conflicts from one that
// failed.
func (r *Repo) rebaseStopped(err error) error {
	if err != nil && r.rebasing() {
		if r.unmerged() {
			return ErrConflicts
		}
		if _, abortErr := r.run("rebase", "--abort"); abortErr != nil {
			return abortErr
		}
	}
	return err
}

// Abort gives up the operation stopped halfway: the repository is as it
// was before it began.
func (r *Repo) Abort() error {
	p := r.Progress()
	if p.Kind == "" {
		return nil
	}
	_, err := r.run(p.Kind, "--abort")
	return err
}

// TakeSide resolves a file in conflict with the whole of one side: ours,
// what is checked out, or theirs, what is coming in. A side that deleted
// the file deletes it.
func (r *Repo) TakeSide(path string, theirs bool) error {
	side := "--ours"
	if theirs {
		side = "--theirs"
	}
	if _, err := r.run("checkout", side, "--", path); err != nil {
		_, err = r.run("rm", "-q", "--", path)
		return err
	}
	return r.Stage(path)
}

// attempt runs an operation that may stop halfway, as a merge does at
// conflicts, leaving the ref named by state behind. Stopped at conflicts
// it stays so, and the error is ErrConflicts; stopped by anything else,
// as a cherry-pick that changes nothing, it is aborted. Only what it
// began is aborted: one that was under way before, as a merge whose
// conflicts are resolved and that waits for its commit, is left as it is,
// and the error is ErrUnderWay.
func (r *Repo) attempt(state string, args ...string) error {
	if p := r.Progress(); p.Kind != "" {
		return ErrUnderWay
	}
	_, err := r.run(args...)
	if err == nil {
		return nil
	}
	if _, stopped := r.run("rev-parse", "-q", "--verify", state); stopped != nil {
		return err // refused before it began
	}
	unmerged, asked := r.run("diff", "--name-only", "--diff-filter=U")
	if asked != nil {
		return err // not known to be without conflicts: nothing is given up
	}
	if strings.TrimSpace(string(unmerged)) != "" {
		return ErrConflicts
	}
	if _, abortErr := r.run(args[0], "--abort"); abortErr != nil {
		return abortErr
	}
	return err
}

// Merge merges a branch, or any commit, into the branch checked out:
// forward when it can, with a merge commit and git's message when not. It
// fails, changing nothing, when changes not committed would be
// overwritten.
func (r *Repo) Merge(name string) error {
	return r.attempt("MERGE_HEAD", "merge", "--no-edit", "--quiet", name)
}

// CherryPick commits again, on what is checked out, what a commit
// changed.
func (r *Repo) CherryPick(hash string) error {
	return r.attempt("CHERRY_PICK_HEAD", "cherry-pick", hash)
}

// Revert commits the opposite of what a commit changed, with git's
// message.
func (r *Repo) Revert(hash string) error {
	return r.attempt("REVERT_HEAD", "revert", "--no-edit", hash)
}
