// Package git reads a repository by running git, as the app does for
// every operation, so that hooks and the user's configuration apply.
package git

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// A Repo is a repository's work tree and the git that reads it.
type Repo struct {
	Dir string // the top of the work tree, or the git directory of a bare one
	Bin string // the git to run
	// Auth, when set, returns what lets git in at the hosts the user is
	// signed in on, for the commands that talk to a remote.
	Auth func() []Cred
	// Told, when set, is told how far those commands are, a line of
	// git's at a time.
	Told func(line string)
	// What is under way with a remote, to be stopped.
	net netRun
}

// netRun is the gits that talk to a remote for a repository now, and
// whether they were asked to stop: none begins then, until let again.
type netRun struct {
	sync.Mutex
	cmds map[*exec.Cmd]*netCmd
	stop bool
}

// netCmd is one of them: started, and ended by a stop.
type netCmd struct{ started, stopped bool }

// Anywhere is git in no repository: for the user's own configuration,
// which is there without one.
func Anywhere() *Repo { return &Repo{Bin: bundled.Git()} }

// Open finds the repository dir is in.
func Open(dir string) (*Repo, error) {
	r := &Repo{Dir: dir, Bin: bundled.Git()}
	top, err := r.run("rev-parse", "--show-toplevel")
	if err != nil {
		// A bare repository has no work tree.
		if bare, _ := r.run("rev-parse", "--is-bare-repository"); strings.TrimSpace(string(bare)) != "true" {
			return nil, err
		}
		top, err = r.run("rev-parse", "--absolute-git-dir")
		if err != nil {
			return nil, err
		}
	}
	r.Dir = strings.TrimSpace(string(top))
	return r, nil
}

// Outside returns the directories git keeps the repository in that are
// not under its working directory: that of a linked worktree, whose
// branches and index are with the repository it was added to. Whoever
// watches the files watches these too.
func (r *Repo) Outside() []string {
	out, err := r.run("rev-parse", "--path-format=absolute", "--git-common-dir", "--git-dir")
	if err != nil {
		return nil
	}
	var dirs []string
	under := func(dir, of string) bool {
		rel, err := filepath.Rel(of, dir)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
next:
	for _, dir := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if dir == "" || under(dir, r.Dir) {
			continue
		}
		for _, have := range dirs {
			if under(dir, have) {
				continue next
			}
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// Batch is how many commits LogOf gives at a time. While what it gives
// them to has not returned, no more are read, and git waits.
var Batch = 2000

// Literal names files to git by their names: a name is no pattern, or
// "[id].txt" would be "d.txt" as well. Each is said so on its own, not
// git as a whole, which would have the hooks it runs told the same of
// the patterns they wrote.
func Literal(paths ...string) []string {
	named := make([]string, len(paths))
	for i, path := range paths {
		named[i] = ":(literal)" + path
	}
	return named
}

// always is what every command of a repository is given.
var always = []string{"--no-optional-locks", "-c", "core.quotepath=false", "-c", "log.showSignature=false"}

// command is git in the repository. It takes no lock it can do without:
// a look at the status that wrote the index would be a change in the
// repository, for whoever watches its files, this app first.
func (r *Repo) command(args ...string) *exec.Cmd {
	cmd := exec.Command(r.Bin, append(append([]string{"-C", r.Dir}, always...), args...)...)
	cmd.Env = bundled.Environ()
	bundled.Quiet(cmd)
	return cmd
}

// run returns what git printed, or an error with what it complained of.
func (r *Repo) run(args ...string) ([]byte, error) { return output(r.command(args...), args[0]) }

func output(cmd *exec.Cmd, name string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	began := time.Now()
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, failed(cmd, began, fmt.Sprintf("git %s: %s", name, msg), err)
		}
		return out, failed(cmd, began, fmt.Sprintf("git %s: %v", name, err), err)
	}
	return out, nil
}

// A Commit is a commit as the graph lists it.
type Commit struct {
	Hash    string
	Parents []string
	Author  string
	Email   string
	When    time.Time
	Subject string
}

const (
	fieldSep  = "\x1f"
	logFormat = "%H%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%s"
)

func parseCommit(line string) (Commit, bool) {
	f := strings.SplitN(line, fieldSep, 6)
	if len(f) < 6 {
		return Commit{}, false
	}
	when, _ := strconv.ParseInt(f[4], 10, 64)
	return Commit{Hash: f[0], Parents: strings.Fields(f[1]), Author: f[2], Email: f[3], When: time.Unix(when, 0), Subject: f[5]}, true
}

// Log reads the commits of every branch and tag and of HEAD, children
// before their parents, and passes them to emit in batches as git prints
// them. It stops when emit returns false. The commits a stash is kept in
// are left out, and those the app keeps for itself under refs/catree.
func (r *Repo) Log(emit func([]Commit) bool) error { return r.LogOf(nil, nil, emit) }

// LogOf reads the commits as Log does, of fewer refs: of only alone when
// there are any, else of every one but those of without. The refs are
// named in full, as refs/heads/main. HEAD is read whichever, and may be
// named in only to be read alone: where no commit is checked out yet,
// it is not asked for.
func (r *Repo) LogOf(only, without []string, emit func([]Commit) bool) error {
	_, none := r.run("rev-parse", "--verify", "--quiet", "HEAD")
	if none != nil {
		only = slices.DeleteFunc(slices.Clone(only), func(name string) bool { return name == "HEAD" })
	}
	args := []string{"log", "--topo-order", "--format=" + logFormat}
	if len(only) > 0 {
		args = append(args, only...)
	} else {
		args = append(args, "--exclude=refs/stash", "--exclude=refs/catree/*")
		for _, ref := range without {
			args = append(args, "--exclude="+ref)
		}
		args = append(args, "--all")
	}
	if none == nil {
		args = append(args, "HEAD")
	}
	cmd := r.command(args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	began := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	batch := Batch
	cs := make([]Commit, 0, batch)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	stopped := false
	for sc.Scan() {
		c, ok := parseCommit(sc.Text())
		if !ok {
			continue
		}
		cs = append(cs, c)
		if len(cs) == batch {
			if !emit(cs) {
				stopped = true
				break
			}
			cs = make([]Commit, 0, batch)
		}
	}
	if stopped {
		bundled.Stop(cmd)
		cmd.Wait()
		return nil
	}
	if len(cs) > 0 {
		emit(cs)
	}
	if err := sc.Err(); err != nil {
		bundled.Stop(cmd)
		cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return failed(cmd, began, "git log: "+strings.TrimSpace(stderr.String()), err)
	}
	return nil
}

// RefKind is what a ref is.
type RefKind uint8

const (
	Branch RefKind = iota
	Remote
	Tag
	Stash
)

// A Ref is a branch, a remote's branch, a tag or a stash.
// Full is the name git knows the ref by, as refs/heads/main.
func (ref Ref) Full() string {
	switch ref.Kind {
	case Branch:
		return "refs/heads/" + ref.Name
	case Remote:
		return "refs/remotes/" + ref.Name
	case Tag:
		return "refs/tags/" + ref.Name
	}
	return ref.Name
}

type Ref struct {
	Kind RefKind
	Name string // as shown: main, origin/main, v1.0, stash@{0}
	Hash string // the commit it points to
	Head bool   // the branch checked out
	Note string // a stash's message
	// A branch's upstream, as origin/main, and how many commits the branch
	// has that it has not, and the other way, as of the last fetch.
	Upstream      string
	Ahead, Behind int
}

// track reads git's "[ahead 1, behind 2]".
func track(s string) (ahead, behind int) {
	for _, part := range strings.Split(strings.Trim(s, "[]"), ", ") {
		if n, ok := strings.CutPrefix(part, "ahead "); ok {
			ahead, _ = strconv.Atoi(n)
		} else if n, ok := strings.CutPrefix(part, "behind "); ok {
			behind, _ = strconv.Atoi(n)
		}
	}
	return ahead, behind
}

// Refs lists the branches, the remotes' branches and the tags, in that
// order, each by name, then the stashes, newest first.
func (r *Repo) Refs() ([]Ref, error) {
	out, err := r.run("for-each-ref", "--format=%(refname)%1f%(objectname)%1f%(*objectname)%1f%(HEAD)%1f%(upstream:short)%1f%(upstream:track)",
		"refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}
	var refs []Ref
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, fieldSep)
		if len(f) < 6 {
			continue
		}
		ref := Ref{Hash: f[1], Head: f[3] == "*"}
		switch name := f[0]; {
		case strings.HasPrefix(name, "refs/heads/"):
			ref.Kind, ref.Name = Branch, strings.TrimPrefix(name, "refs/heads/")
			ref.Upstream = f[4]
			ref.Ahead, ref.Behind = track(f[5])
		case strings.HasPrefix(name, "refs/remotes/"):
			ref.Kind, ref.Name = Remote, strings.TrimPrefix(name, "refs/remotes/")
			if strings.HasSuffix(ref.Name, "/HEAD") {
				continue // the remote's default branch, shown as that branch
			}
		case strings.HasPrefix(name, "refs/tags/"):
			ref.Kind, ref.Name = Tag, strings.TrimPrefix(name, "refs/tags/")
			if f[2] != "" {
				ref.Hash = f[2] // an annotated tag's commit
			}
		}
		refs = append(refs, ref)
	}
	// A repository that never stashed has no refs/stash, and says so.
	if out, err := r.run("stash", "list", "--format=%gd%x1f%H%x1f%gs"); err == nil {
		for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			if f := strings.Split(line, fieldSep); len(f) == 3 {
				refs = append(refs, Ref{Kind: Stash, Name: f[0], Hash: f[1], Note: f[2]})
			}
		}
	}
	return refs, nil
}

// A FileChange is a file a commit changed.
type FileChange struct {
	Status  byte   // A, M, D, R, C or T, as git's --name-status
	Path    string // its path after the commit
	OldPath string // its path before, when renamed or copied
}

// A Detail is a commit with its whole message and the files it changed,
// against its first parent.
type Detail struct {
	Commit
	Body  string // the message after its subject
	Files []FileChange
}

// Detail reads a commit.
func (r *Repo) Detail(hash string) (*Detail, error) {
	out, err := r.run("show", "-s", "--format="+logFormat+"%x1f%b", hash)
	if err != nil {
		return nil, err
	}
	f := strings.SplitN(strings.TrimRight(string(out), "\n"), fieldSep, 7)
	if len(f) < 7 {
		return nil, errors.New("git show: unexpected output")
	}
	c, _ := parseCommit(strings.Join(f[:6], fieldSep))
	d := &Detail{Commit: c, Body: strings.TrimSpace(f[6])}

	out, err = r.run("diff-tree", "--no-commit-id", "--name-status", "-r", "-M", "--root", "-z",
		"--diff-merges=first-parent", hash)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		fc := FileChange{Status: parts[i][0], Path: parts[i+1]}
		if (fc.Status == 'R' || fc.Status == 'C') && i+2 < len(parts) {
			fc.OldPath, fc.Path = parts[i+1], parts[i+2]
			i++
		}
		d.Files = append(d.Files, fc)
	}
	return d, nil
}

// File returns a file's text at a commit, and whether it is binary, in
// which case the text is empty.
func (r *Repo) File(rev, path string) (text string, binary bool, err error) {
	out, err := r.run("show", rev+":"+path)
	if err != nil {
		return "", false, err
	}
	if bytes.IndexByte(out[:min(len(out), 8000)], 0) >= 0 {
		return "", true, nil
	}
	return string(out), false, nil
}

// Git runs git with the arguments in the repository and returns what it
// printed, without the spaces around it, for what the package has no
// method for.
func (r *Repo) Git(args ...string) (string, error) {
	out, err := r.run(args...)
	return strings.TrimSpace(string(out)), err
}
