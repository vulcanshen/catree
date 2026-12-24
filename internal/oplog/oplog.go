// Package oplog keeps what the app did to a repository, so that it can
// be undone and done again.
//
// A step holds where HEAD, the branches and the tags pointed before an
// operation and after it, and nothing else: undoing moves them back, and
// redoing forward. The work tree follows them, but for a commit, whose
// undoing leaves the files and the index as they are: what it committed
// is staged again, as before the commit was made. The log lives in
// .catree at the top of the work tree, which ignores itself, so git never
// sees it and nothing of the app's is kept in .git.
package oplog

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vulcanshen/catree/internal/git"
)

// Dir is the app's directory at the top of a work tree.
const Dir = ".catree"

const (
	maxSteps = 50
	maxAge   = 30 * 24 * time.Hour
)

// A Snapshot is where HEAD and the refs point, and how the branches are
// configured.
type Snapshot struct {
	// Head is the branch checked out, as refs/heads/main, or the commit
	// when HEAD is detached.
	Head string `json:"head"`
	// Refs are the branches and tags, by their full names. An annotated
	// tag's is its tag object.
	Refs map[string]string `json:"refs"`
	// Config is the configuration of the branches (branch.<name>.remote,
	// .merge and the like), which deleting or renaming one changes: its
	// upstream comes back with it.
	Config map[string][]string `json:"config,omitempty"`
}

// Equal reports whether HEAD and the refs of two snapshots are the same.
// The configuration is left out: setting an upstream in a terminal is no
// reason to refuse an undo.
func (s Snapshot) Equal(o Snapshot) bool { return s.Head == o.Head && maps.Equal(s.Refs, o.Refs) }

func sameConfig(a, b map[string][]string) bool {
	return maps.EqualFunc(a, b, func(x, y []string) bool { return slices.Equal(x, y) })
}

// Take reads where HEAD and the refs of a repository point.
func Take(r *git.Repo) (Snapshot, error) {
	s := Snapshot{Refs: map[string]string{}}
	out, err := r.Git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags")
	if err != nil {
		return s, err
	}
	for _, line := range strings.Split(out, "\n") {
		if name, hash, ok := strings.Cut(line, " "); ok {
			s.Refs[name] = hash
		}
	}
	if s.Head, err = r.Git("symbolic-ref", "-q", "HEAD"); err != nil {
		s.Head = r.Head() // detached
	}
	// One "key\nvalue" after another, each ended by a NUL; git fails when
	// no branch is configured.
	if out, err := r.Git("config", "--local", "-z", "--get-regexp", `^branch\.`); err == nil {
		for _, entry := range strings.Split(out, "\x00") {
			if key, value, ok := strings.Cut(entry, "\n"); ok {
				if s.Config == nil {
					s.Config = map[string][]string{}
				}
				s.Config[key] = append(s.Config[key], value)
			}
		}
	}
	return s, nil
}

// A Step is one operation of the app.
type Step struct {
	Kind   string    `json:"kind"`  // what it was: "commit"
	Label  string    `json:"label"` // what it was done to, as a commit's subject
	When   time.Time `json:"when"`
	Before Snapshot  `json:"before"`
	After  Snapshot  `json:"after"`
	// Files are what a discard threw away, which moves no ref.
	Files []File `json:"files,omitempty"`
	// Saved is the commit that keeps the changes not committed that a
	// hard reset threw away, "" when there were none.
	Saved string `json:"saved,omitempty"`
}

// A Log is the steps of a repository: those done, oldest first, then
// those undone, which redoing does again until a new step replaces them.
// Its methods are safe from any goroutine: the window asks what there is
// to undo while an operation records its step, or while a step is undone,
// and is not kept waiting for git.
type Log struct {
	// op is held through whatever changes the log or the repository, one
	// at a time; mu only while Steps and Done are written, by who holds
	// op, or read by who does not.
	op    sync.Mutex
	mu    sync.Mutex
	repo  *git.Repo
	path  string
	Steps []Step `json:"steps"`
	Done  int    `json:"done"` // Steps[:Done] are done, the rest undone
	// kept are steps whose copies stay while a discard may yet be refused.
	kept []Step
	// tree names this work tree among those of its repository.
	tree string
}

// Open reads the log of a repository, empty when it has none yet. A bare
// repository has no work tree to keep one in.
func Open(r *git.Repo) (*Log, error) {
	if bare, _ := r.Git("rev-parse", "--is-bare-repository"); bare == "true" {
		return nil, errors.New("oplog: a bare repository keeps no log")
	}
	l := &Log{repo: r, path: filepath.Join(r.Dir, Dir, "oplog.json")}
	// One that came with the repository, committed in it, is not the
	// app's, and says what somebody else would have undone.
	if _, err := r.Git("ls-files", "--error-unmatch", "--", Dir+"/oplog.json"); err == nil {
		return l, nil
	}
	data, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, l); err != nil {
		// A log that cannot be read is no reason not to open the
		// repository: start afresh.
		l.Steps, l.Done = nil, 0
	}
	l.Done = max(0, min(l.Done, len(l.Steps)))
	l.fetched()
	l.prune(time.Now())
	return l, nil
}

// prune drops the steps too old and those beyond the newest maxSteps.
func (l *Log) prune(now time.Time) {
	drop := max(0, len(l.Steps)-maxSteps)
	for drop < len(l.Steps) && now.Sub(l.Steps[drop].When) > maxAge {
		drop++
	}
	l.Steps = l.Steps[drop:]
	l.Done = max(0, l.Done-drop)
}

func (l *Log) save() error {
	dir := filepath.Dir(l.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The directory ignores all it holds, itself included.
	if ignore := filepath.Join(dir, ".gitignore"); !exists(ignore) {
		if err := os.WriteFile(ignore, []byte("*\n"), 0o644); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(l, "", "\t")
	if err != nil {
		return err
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, l.path); err != nil {
		return err
	}
	l.sweep()
	l.sweepSaved()
	return nil
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// Record adds a step that was just done. The steps undone before it can
// no longer be done again. An operation that moved nothing adds none.
func (l *Log) Record(kind, label string, before, after Snapshot) error {
	l.op.Lock()
	defer l.op.Unlock()
	if before.Equal(after) && sameConfig(before.Config, after.Config) {
		return nil
	}
	l.add(Step{Kind: kind, Label: label, When: time.Now(), Before: before, After: after})
	return l.save()
}

// add puts a step after those done, in the place of those undone.
func (l *Log) add(step Step) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Steps = append(l.Steps[:l.Done], step)
	l.Done = len(l.Steps)
	l.prune(time.Now())
}

// Last returns the step Undo would undo, nil when there is none.
func (l *Log) Last() *Step {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last()
}

func (l *Log) last() *Step {
	if l.Done == 0 {
		return nil
	}
	step := l.Steps[l.Done-1]
	return &step
}

// Next returns the step Redo would do again, nil when there is none.
func (l *Log) Next() *Step {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.next()
}

func (l *Log) next() *Step {
	if l.Done == len(l.Steps) {
		return nil
	}
	step := l.Steps[l.Done]
	return &step
}

// Why a step cannot be undone or done again.
var (
	// ErrChangedOutside: the repository is not as the step left it, so
	// something else moved its refs since.
	ErrChangedOutside = errors.New("the repository changed since this step")
	// ErrGone: a commit the step would go back to no longer exists, as
	// after git gc.
	ErrGone = errors.New("a commit of this step no longer exists")
	// ErrLocalChanges: going back would overwrite changes not committed.
	ErrLocalChanges = errors.New("uncommitted changes would be overwritten")
)

// keepsTree reports whether undoing and redoing a kind of step leave the
// work tree and the index alone: a commit only names what was staged, so
// taking it back leaves that staged.
func keepsTree(kind string) bool {
	switch kind {
	case "commit", "amend", "reset soft", "reset mixed":
		return true
	}
	return false
}

// after puts the index right once a step is undone or done again: a
// mixed reset leaves the changes in the work tree, not staged, so the
// index follows HEAD.
func (l *Log) after(kind string) {
	if kind == "reset mixed" {
		l.repo.Git("reset", "-q")
	}
}

// Undo takes the last step back: HEAD and the refs go where they were
// before it. The work tree follows, keeping changes not committed; when
// it cannot keep them, nothing is changed. Undoing a commit leaves the
// work tree as it is, with what was committed staged.
func (l *Log) Undo() error {
	l.op.Lock()
	defer l.op.Unlock()
	step := l.last()
	if step == nil {
		return nil
	}
	var err error
	undone := false
	switch {
	case step.Kind == "discard":
		err = l.undiscard(step)
	case step.Saved != "":
		// Undone, it may still have something to say.
		undone, err = l.unreset(step)
	case step.Kind == "rename branch":
		err = l.rename(step.After, step.Before)
	default:
		err = l.move(step.After, step.Before, keepsTree(step.Kind))
	}
	if err != nil && !undone {
		return err
	}
	l.after(step.Kind)
	l.mu.Lock()
	l.Done--
	l.mu.Unlock()
	return errors.Join(l.save(), err)
}

// Redo does the step last undone again.
func (l *Log) Redo() error {
	l.op.Lock()
	defer l.op.Unlock()
	step := l.next()
	if step == nil {
		return nil
	}
	var err error
	switch {
	case step.Kind == "discard":
		err = l.rediscard(step)
	case step.Saved != "":
		// What it keeps now is the step's only once it is done again.
		var saved string
		if saved, err = l.rereset(step); err == nil {
			l.mu.Lock()
			l.Steps[l.Done].Saved = saved
			l.mu.Unlock()
		}
	case step.Kind == "rename branch":
		err = l.rename(step.Before, step.After)
	default:
		err = l.move(step.Before, step.After, keepsTree(step.Kind))
	}
	if err != nil && !errors.As(err, new(halfway)) {
		return err
	}
	l.after(step.Kind)
	l.mu.Lock()
	l.Done++
	l.mu.Unlock()
	return errors.Join(l.save(), err)
}

// rename takes a branch renamed from the name it has in one snapshot to
// the one it has in the other, as git renames a branch: with what is
// configured of it and what it did, in the other work trees that have it
// checked out too, and where one name is the other but for its capitals
// or is under it, which moving the two refs one after the other is not.
func (l *Log) rename(from, to Snapshot) error {
	var was, will []string
	for name := range from.Refs {
		if _, ok := to.Refs[name]; !ok && strings.HasPrefix(name, "refs/heads/") {
			was = append(was, name)
		}
	}
	for name := range to.Refs {
		if _, ok := from.Refs[name]; !ok && strings.HasPrefix(name, "refs/heads/") {
			will = append(will, name)
		}
	}
	if len(was) != 1 || len(will) != 1 {
		return l.move(from, to, true)
	}
	now, err := Take(l.repo)
	if err != nil {
		return err
	}
	if outside(now, from, to) {
		return ErrChangedOutside
	}
	// Where the two names are one but for their capitals, a disk that
	// does not tell capitals apart has git find the new one there already.
	how := "-m"
	if strings.EqualFold(was[0], will[0]) {
		how = "-M"
	}
	_, err = l.repo.Git("branch", how, strings.TrimPrefix(was[0], "refs/heads/"), strings.TrimPrefix(will[0], "refs/heads/"))
	return err
}

// outside reports whether what a step is to move, from one snapshot to
// another, was moved since: HEAD, or one of the refs that differ between
// the two. What else was done since is not the step's, and does not
// refuse it: a tag a fetch in the background brought, another branch.
func outside(now, from, to Snapshot) bool {
	if now.Head != from.Head {
		return true
	}
	for _, s := range []Snapshot{from, to} {
		for name := range s.Refs {
			if from.Refs[name] != to.Refs[name] && now.Refs[name] != from.Refs[name] {
				return true
			}
		}
	}
	// The branch to be checked out, which the step did not move, is to
	// be there still.
	if _, was := to.Refs[to.Head]; was && from.Refs[to.Head] == to.Refs[to.Head] {
		if _, is := now.Refs[to.Head]; !is {
			return true
		}
	}
	return false
}

// move takes the repository from one snapshot to another, the work tree
// and the index too unless keepTree.
func (l *Log) move(from, to Snapshot, keepTree bool) error {
	r := l.repo
	now, err := Take(r)
	if err != nil {
		return err
	}
	if outside(now, from, to) {
		return ErrChangedOutside
	}
	// Only what a ref is moved to can be gone: the others are where the
	// repository has them now, and asking for each, of every tag there
	// is, starts a program apiece.
	for name, hash := range to.Refs {
		if from.Refs[name] == hash {
			continue
		}
		if _, err := r.Git("cat-file", "-e", hash); err != nil {
			return ErrGone
		}
	}
	if !strings.HasPrefix(to.Head, "refs/") && to.Head != "" {
		if _, err := r.Git("cat-file", "-e", to.Head); err != nil {
			return ErrGone
		}
	}

	// The work tree first, as it is what can refuse: to the commit HEAD
	// will be at, with the changes not committed kept.
	// Where its branch will be: where the step puts it, or, the step not
	// moving it, where it is now, whatever was committed on it since.
	target := to.Head
	if hash, ok := to.Refs[to.Head]; ok {
		if target = hash; from.Refs[to.Head] == hash {
			target = now.Refs[to.Head]
		}
	} else if strings.HasPrefix(to.Head, "refs/") {
		target = "" // a branch with no commit yet
	}
	current := r.Head()
	if !keepTree && target != "" && current != "" && target != current {
		// On the branch it is on, or detached: the refs are put right below.
		if _, err := r.Git("checkout", "-q", "--detach", target); err != nil {
			return ErrLocalChanges
		}
	}

	// Then the refs, which nothing refuses.
	for name, hash := range to.Refs {
		if from.Refs[name] != hash {
			if _, err := r.Git("update-ref", name, hash); err != nil {
				return err
			}
		}
	}
	for name := range from.Refs {
		if _, ok := to.Refs[name]; !ok {
			if _, err := r.Git("update-ref", "-d", name); err != nil {
				return err
			}
		}
	}
	// And HEAD, on its branch again or detached.
	if strings.HasPrefix(to.Head, "refs/") {
		_, err = r.Git("symbolic-ref", "HEAD", to.Head)
	} else if to.Head != "" {
		_, err = r.Git("update-ref", "--no-deref", "HEAD", to.Head)
	}
	if err != nil {
		return err
	}
	// Last, the configuration the step changed, as it was on the other
	// side of it; what was configured since, elsewhere, is left alone.
	// And nothing but what is of a branch, whatever the log says: it is
	// a file, which anyone can have written.
	for key := range from.Config {
		if !strings.HasPrefix(key, "branch.") {
			continue
		}
		if !slices.Equal(from.Config[key], to.Config[key]) {
			r.Git("config", "--local", "--unset-all", key) // fails when already gone
		}
	}
	for key, values := range to.Config {
		if !strings.HasPrefix(key, "branch.") || slices.Equal(from.Config[key], values) {
			continue
		}
		r.Git("config", "--local", "--unset-all", key)
		for _, v := range values {
			if _, err := r.Git("config", "--local", "--add", key, v); err != nil {
				return err
			}
		}
	}
	return nil
}
