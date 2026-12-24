package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// A Worktree is a directory the repository is checked out in: the one
// it was made in, Main, or one added to it since.
type Worktree struct {
	Path   string
	Branch string // the branch checked out there; none when Head is detached
	Head   string // the commit it is on
	Main   bool
	Locked bool
}

// Worktrees returns the directories the repository is checked out in,
// the one it was made in first.
func (r *Repo) Worktrees() []Worktree {
	out, err := r.run("worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	var trees []Worktree
	for _, line := range strings.Split(string(out), "\n") {
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			trees = append(trees, Worktree{Path: filepath.FromSlash(value), Main: len(trees) == 0})
			continue
		}
		if len(trees) == 0 {
			continue
		}
		at := &trees[len(trees)-1]
		switch key {
		case "HEAD":
			at.Head = value
		case "branch":
			at.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "locked":
			at.Locked = true
		}
	}
	return trees
}

// AddWorktree checks a branch out in a directory of its own, beside the
// others; with fresh, a new branch of that name that starts from it,
// for a branch that is checked out somewhere already.
//
// A directory that is there with something in it is ErrExists, said
// before git is asked: git makes the new branch first, and would leave
// it behind. Whatever else fails, a branch it made is taken away again.
func (r *Repo) AddWorktree(path, branch, fresh string) error {
	if in, err := os.ReadDir(path); err == nil && len(in) > 0 {
		return ErrExists
	} else if err != nil && !os.IsNotExist(err) {
		return ErrExists // a file, or what cannot be read
	}
	args := []string{"worktree", "add"}
	had := true
	if fresh != "" {
		_, err := r.run("rev-parse", "--verify", "--quiet", "refs/heads/"+fresh)
		had = err == nil
		args = append(args, "-b", fresh)
	}
	_, err := r.run(append(args, path, branch)...)
	if err != nil && !had {
		r.run("branch", "-D", fresh)
	}
	return err
}

// RemoveWorktree takes away a directory added to the repository, which
// git refuses while it has changes not committed.
func (r *Repo) RemoveWorktree(path string) error {
	_, err := r.run("worktree", "remove", path)
	return err
}

// A Submodule is another repository kept in a directory of this one, at
// a commit this one records.
type Submodule struct {
	Path string
	Hash string
	// State is how its directory stands to what is recorded: ' ' at the
	// commit, '-' not fetched yet, '+' at another commit, 'U' in conflict.
	State byte
}

// Submodules returns the repositories kept in this one.
func (r *Repo) Submodules() []Submodule {
	out, err := r.run("submodule", "status")
	if err != nil {
		return nil
	}
	var subs []Submodule
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) < 2 {
			continue
		}
		hash, rest, _ := strings.Cut(line[1:], " ")
		path, _, _ := strings.Cut(rest, " (") // what git describes it as follows
		if path != "" {
			subs = append(subs, Submodule{Path: path, Hash: hash, State: line[0]})
		}
	}
	return subs
}

// UpdateSubmodule brings a repository kept in this one to the commit
// recorded, fetching it first when it was not.
func (r *Repo) UpdateSubmodule(path string) error {
	_, err := r.run("submodule", "update", "--init", "--", path)
	return err
}

// WouldConflict returns the files a merge of theirs into ours would
// leave in conflict, without touching either or the working directory:
// none when it would go through, and none when this git cannot tell.
func (r *Repo) WouldConflict(ours, theirs string) []string {
	out, err := r.run("merge-tree", "--write-tree", "--name-only", "--no-messages", ours, theirs)
	if err == nil {
		return nil
	}
	// It ends with a status of its own when there are conflicts, having
	// said the tree it made and then the files; anything else it says
	// nothing of.
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 || len(lines[0]) < 40 {
		return nil
	}
	return lines[1:]
}

// Init makes a repository of a directory, which it makes when it is not
// there: git's init, with the name the user's git gives the first branch.
func Init(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cmd := exec.Command(bundled.Git(), "init", "--quiet")
	cmd.Dir, cmd.Env = dir, bundled.Environ()
	bundled.Quiet(cmd)
	_, err := output(cmd, "init")
	return err
}

// Changing returns the commits, of every branch, that added or took away
// the text, each with the files in which it did: those whose changes
// have it more times on one side than on the other, as git's log -S
// finds them. The text is taken as it is, in its case.
func (r *Repo) Changing(text string) (map[string][]string, error) {
	// A line for the commit, marked, then one for each of its files.
	out, err := r.run("-c", "core.quotepath=off", "log", "--all", "--format=commit %H", "--name-only", "-S"+text)
	if err != nil {
		return nil, err
	}
	return commitFiles(out), nil
}

// Touching returns the commits, of every branch, that changed a file
// whose path has the text, in any case, each with those files: the
// commits that touched a file, by its name or by part of where it is.
func (r *Repo) Touching(text string) (map[string][]string, error) {
	// The text as it is: what a pathspec would take for a wildcard is
	// its character alone, each in brackets, since git on Windows takes
	// a backslash before one for what parts two directories.
	plain := strings.NewReplacer(`\`, `\\`, `*`, `[*]`, `?`, `[?]`, `[`, `[[]`).Replace(text)
	out, err := r.run("-c", "core.quotepath=off", "log", "--all", "--format=commit %H", "--name-only", "--", ":(icase)*"+plain+"*")
	if err != nil {
		return nil, err
	}
	return commitFiles(out), nil
}

// commitFiles reads what log wrote with a line for each commit, marked,
// then one for each of its files.
func commitFiles(out []byte) map[string][]string {
	in, hash := map[string][]string{}, ""
	for _, line := range strings.Split(string(out), "\n") {
		if h, ok := strings.CutPrefix(line, "commit "); ok && len(h) >= 40 {
			hash = h
			in[hash] = nil
		} else if line != "" && hash != "" {
			in[hash] = append(in[hash], line)
		}
	}
	return in
}
