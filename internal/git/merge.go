package git

import (
	"errors"
	"os"
	"strings"
)

// ErrConflicts: the operation stopped at conflicts, and waits for them
// to be resolved: Progress says what is under way.
var ErrConflicts = errors.New("the changes conflict")

// A Progress is an operation stopped halfway, which a commit concludes
// and Abort gives up.
type Progress struct {
	Kind    string // "merge", "cherry-pick" or "revert"; "" when nothing is under way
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
	return Progress{}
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
// as a cherry-pick that changes nothing, it is aborted.
func (r *Repo) attempt(state string, args ...string) error {
	_, err := r.run(args...)
	if err == nil {
		return nil
	}
	if _, stopped := r.run("rev-parse", "-q", "--verify", state); stopped != nil {
		return err // refused before it began
	}
	if unmerged, _ := r.run("diff", "--name-only", "--diff-filter=U"); strings.TrimSpace(string(unmerged)) != "" {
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
