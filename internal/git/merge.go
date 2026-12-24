package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	// Theirs names what is merged, a branch when one is there: "" when
	// it is not a merge, or nothing names it.
	Theirs string
	// Commits are what it brings: those merged that the branch has not,
	// the newest first, or the one picked, reverted or stopped at.
	Commits []Commit
	// Clashed are the files git found in conflict, resolved since or not.
	Clashed []string
	// Of a rebase, the branch whose commits are moved, and what they are
	// moved onto: a branch when one is there, or else the commit, short.
	// Either is "" when git does not say.
	Branch, Onto string
	// Step is which of the Steps commits of a rebase it stopped at,
	// counted from one: both zero when git does not say.
	Step, Steps int
	// Rest are the commits a rebase has still to move, the next first.
	Rest []Commit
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
		p.Commits = r.brought(s.kind, s.ref)
		if s.kind == "merge" {
			if out, err := r.run("for-each-ref", "--points-at", s.ref, "--format=%(refname:short)", "refs/heads", "refs/remotes"); err == nil {
				p.Theirs, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
			}
		}
		if path, err := r.Git("rev-parse", "--path-format=absolute", "--git-path", "MERGE_MSG"); err == nil {
			if data, err := os.ReadFile(path); err == nil {
				// Without the lines git comments out.
				// Among them, the files it found in conflict, a tab before
				// each.
				var lines []string
				for _, line := range strings.Split(string(data), "\n") {
					if file, ok := strings.CutPrefix(line, "#\t"); ok {
						p.Clashed = append(p.Clashed, file)
					}
					if !strings.HasPrefix(line, "#") {
						lines = append(lines, line)
					}
				}
				p.Message = strings.TrimSpace(strings.Join(lines, "\n"))
			}
		}
		return p
	}
	if dir := r.rebaseDir(); dir != "" {
		p := Progress{Kind: "rebase", Commits: r.brought("rebase", "REBASE_HEAD")}
		r.rebaseTold(dir, &p)
		return p
	}
	return Progress{}
}

// rebaseTold fills in what git wrote down of a rebase stopped halfway, in
// the directory it keeps for it: whose commits, onto what, how far it is
// and what is left.
func (r *Repo) rebaseTold(dir string, p *Progress) {
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		return strings.TrimSpace(string(data))
	}
	if name, ok := strings.CutPrefix(read("head-name"), "refs/heads/"); ok {
		p.Branch = name
	}
	if onto := read("onto"); onto != "" {
		p.Onto = onto[:min(len(onto), 7)]
		if out, err := r.run("for-each-ref", "--points-at", onto, "--format=%(refname:short)", "refs/heads", "refs/remotes"); err == nil {
			if name, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); name != "" {
				p.Onto = name
			}
		}
	}
	p.Step, _ = strconv.Atoi(read("msgnum"))
	p.Steps, _ = strconv.Atoi(read("end"))
	if p.Steps == 0 {
		// As the older way of rebasing names them.
		p.Step, _ = strconv.Atoi(read("next"))
		p.Steps, _ = strconv.Atoi(read("last"))
	}
	var rest []string
	for _, line := range strings.Split(read("git-rebase-todo"), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && (f[0] == "pick" || f[0] == "p") && len(rest) < 200 {
			rest = append(rest, f[1])
		}
	}
	if len(rest) == 0 {
		return
	}
	out, err := r.run(append([]string{"log", "--no-walk=unsorted", "--format=" + logFormat}, rest...)...)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		if c, ok := parseCommit(line); ok {
			p.Rest = append(p.Rest, c)
		}
	}
}

// brought lists the commits an operation stopped halfway brings: for a
// merge, those of what is merged that HEAD has not, two hundred at most;
// for the others, the one it stopped at.
func (r *Repo) brought(kind, ref string) []Commit {
	args := []string{"log", "--format=" + logFormat, "-n", "1", ref}
	if kind == "merge" {
		args = []string{"log", "--format=" + logFormat, "-n", "200", "HEAD.." + ref}
	}
	out, err := r.run(args...)
	if err != nil {
		return nil
	}
	var commits []Commit
	for _, line := range strings.Split(string(out), "\n") {
		if c, ok := parseCommit(line); ok {
			commits = append(commits, c)
		}
	}
	return commits
}

// rebasing reports whether a rebase is stopped halfway.
func (r *Repo) rebasing() bool { return r.rebaseDir() != "" }

// rebaseDir is where git keeps what it knows of a rebase stopped
// halfway: "" when none is.
func (r *Repo) rebaseDir() string {
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		if path, err := r.Git("rev-parse", "--path-format=absolute", "--git-path", dir); err == nil && exists(path) {
			return path
		}
	}
	return ""
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// Rebase moves the commits of the branch checked out onto another
// branch, or any commit: they are made again there, one by one. It stops
// at a commit that conflicts, for ContinueRebase to go on from. With an
// operation under way it begins nothing, and the error is ErrUnderWay:
// what failed to begin would be given up, and that one with it.
func (r *Repo) Rebase(onto string) error {
	if p := r.Progress(); p.Kind != "" {
		return ErrUnderWay
	}
	_, err := r.run("rebase", "--quiet", onto)
	return r.rebaseStopped(err)
}

// ContinueRebase goes on with a rebase whose conflicts are resolved and
// staged, keeping the message of the commit it stopped at. It may stop
// again at the next. One that cannot go on is left as it is, and not
// given up: it holds what the user resolved, and it was not begun here.
func (r *Repo) ContinueRebase() error {
	_, err := output(r.unattended("rebase", "--continue"), "rebase")
	if err != nil && r.rebasing() && !r.unmerged() {
		// Resolved to what is already there: the commit is empty, and
		// left out. Not with changes that are not staged, which leaving
		// it out would throw away.
		_, same := r.run("diff", "--cached", "--quiet")
		_, clean := r.run("diff", "--quiet")
		if same == nil && clean == nil {
			_, err = output(r.unattended("rebase", "--skip"), "rebase")
		}
	}
	if err != nil && r.rebasing() && r.unmerged() {
		return ErrConflicts
	}
	return err
}

// unattended is git with no editor to open for a message, which is then
// the one git prepared. The environment says so: an editor it names, as
// GIT_EDITOR, is heard before any the configuration does.
func (r *Repo) unattended(args ...string) *exec.Cmd {
	cmd := r.command(args...)
	cmd.Env = append(cmd.Env, "GIT_EDITOR=true")
	return cmd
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
	if _, err := r.run("checkout", side, "--", ":(literal)"+path); err != nil {
		// Failed with the side there, it failed for something else: the
		// file is left in conflict.
		stage := " 2\t"
		if theirs {
			stage = " 3\t"
		}
		if out, asked := r.run("ls-files", "-u", "--", ":(literal)"+path); asked != nil || strings.Contains(string(out), stage) {
			return err
		}
		_, err = r.run("rm", "-q", "--", ":(literal)"+path)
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
