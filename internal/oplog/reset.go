package oplog

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// savedRefs name the commits that keep what hard resets threw away, so
// that git does not clean them up while a step needs them: under it,
// those of each work tree under a name of its own, as its log is its
// own, so that the log of one does not take away what another keeps.
// Through 1.1.2 they were under it with no such name, all together.
//
// Not under refs/worktree, which git keeps apart for each work tree: it
// cleans up from one what another keeps there (git 2.56).
const savedRefs = "refs/catree/saved/"

// saved returns where this work tree's are kept.
func (l *Log) saved() string {
	if l.tree == "" {
		l.tree = "main"
		dir, _ := l.repo.Git("rev-parse", "--absolute-git-dir")
		common, _ := l.repo.Git("rev-parse", "--path-format=absolute", "--git-common-dir")
		if dir != "" && filepath.Clean(dir) != filepath.Clean(common) {
			l.tree = "tree-" + filepath.Base(dir) // as git names it, in its worktrees
		}
	}
	return savedRefs + l.tree + "/"
}

// ErrStashed: an undo put the branch back, but could not put back the
// changes a hard reset threw away, for others made since. They are a
// stash now.
var ErrStashed = errors.New("the changes thrown away are kept as a stash")

// HardReset moves the branch checked out to a commit and makes the work
// tree and the index its: git's reset --hard. The changes not committed
// are kept first, in a commit no branch has, and the reset is a step:
// undoing it brings them back, staged as they were.
func (l *Log) HardReset(label, hash string) error {
	l.op.Lock()
	defer l.op.Unlock()
	before, err := Take(l.repo)
	if err != nil {
		return err
	}
	if lost, err := l.unknownIn(hash); err != nil {
		return err
	} else if len(lost) > 0 {
		// As git says it of a checkout, for the same to be said of it.
		return fmt.Errorf("git reset: untracked working tree files would be overwritten by the reset:\n\t%s", strings.Join(lost, "\n\t"))
	}
	saved, err := l.keep()
	if err != nil {
		return err
	}
	if _, err := l.repo.Git("reset", "-q", "--hard", "--no-recurse-submodules", hash, "--"); err != nil {
		// Not made through, as with a file something holds, it may have
		// written over some of the changes all the same: put back, or
		// kept as a stash.
		return errors.Join(err, l.unkeep(saved, label))
	}
	after, err := Take(l.repo)
	if err != nil {
		return err
	}
	// Of the branch checked out alone, as the others are of what they
	// moved.
	before = Only(before, after, before.Head)
	if before.Equal(after) && saved == "" {
		return nil
	}
	l.add(Step{Kind: "reset hard", Label: label, When: time.Now(), Before: before, After: after, Saved: saved})
	return l.save()
}

// unknownIn returns the files git does not know, ignored or not, that a
// commit has: a reset to it writes its own over them, and what is kept
// of the changes has none of them.
func (l *Log) unknownIn(hash string) ([]string, error) {
	names := func(args ...string) (map[string]bool, error) {
		out, err := l.repo.Git(args...)
		if err != nil {
			return nil, err
		}
		set := map[string]bool{}
		for _, name := range strings.FieldsFunc(out, func(c rune) bool { return c == 0 }) {
			set[name] = true
		}
		return set, nil
	}
	known, err := names("ls-files", "-z")
	if err != nil {
		return nil, err
	}
	// Its files alone: a repository within is a directory the reset
	// leaves as it is, with what is in it.
	listed, err := l.repo.Git("ls-tree", "-r", "-z", hash)
	if err != nil {
		return nil, err
	}
	there := map[string]bool{}
	for _, entry := range strings.FieldsFunc(listed, func(c rune) bool { return c == 0 }) {
		if what, name, ok := strings.Cut(entry, "\t"); ok && !strings.HasPrefix(what, "160000 ") {
			there[name] = true
		}
	}
	// Known under a name written otherwise, where the disk tells no
	// capital from a small letter, a file is known.
	folded := map[string]string{}
	for name := range known {
		folded[strings.ToLower(name)] = name
	}
	same := func(name string, at os.FileInfo) bool {
		other, ok := folded[strings.ToLower(name)]
		if !ok {
			return false
		}
		as, err := os.Lstat(l.abs(other))
		return err == nil && os.SameFile(at, as)
	}
	lost := map[string]bool{}
	for name := range there {
		if known[name] {
			continue
		}
		at, err := os.Lstat(l.abs(name))
		switch {
		case err == nil && at.IsDir():
			// A directory where the commit has a file: what is in it
			// that git does not know goes with it.
			filepath.WalkDir(l.abs(name), func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if rel, err := filepath.Rel(l.repo.Dir, path); err == nil && !known[filepath.ToSlash(rel)] {
					lost[filepath.ToSlash(rel)] = true
				}
				return nil
			})
		case err == nil:
			if !same(name, at) {
				lost[name] = true
			}
		default:
			// A file where the commit has a directory.
			for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
				if at, err := os.Lstat(l.abs(dir)); err == nil && !at.IsDir() && !known[dir] && !same(dir, at) {
					lost[dir] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(lost)), nil
}

// keep makes a commit of the changes not committed, those staged apart,
// as a stash is, and returns it: "" when there is none to keep. Files
// git does not know are not in it: a reset that would write over one is
// refused before.
func (l *Log) keep() (string, error) {
	// The index is sure of which files changed only once refreshed: where
	// it is not, as in a repository copied whole, git takes there to be
	// changes to keep, finds none, and fails. What refreshing says of
	// files that did change is of no matter here.
	l.repo.Git("update-index", "-q", "--refresh")
	hash, err := l.repo.Git("stash", "create")
	if err != nil || hash == "" {
		return "", err
	}
	_, err = l.repo.Git("update-ref", l.saved()+hash, hash)
	return hash, err
}

// unreset undoes a hard reset that kept changes: the branch goes back,
// then the changes. When others were made since, which they could
// collide with, they become a stash instead, and the error is ErrStashed
// though the step is undone.
func (l *Log) unreset(step *Step) (undone bool, err error) {
	if err := l.move(step.After, step.Before, false); err != nil {
		return false, err
	}
	r := l.repo
	if dirty, _ := r.Git("status", "--porcelain", "--untracked-files=no"); dirty == "" {
		if _, err := r.Git("stash", "apply", "-q", "--index", step.Saved); err == nil {
			return true, nil
		}
		// Halfway, it may have left files as they were not.
		r.Git("reset", "-q", "--hard", "--no-recurse-submodules")
	}
	if _, err := r.Git("stash", "store", "-m", "Catree: before the reset to "+step.Label, step.Saved); err != nil {
		return true, err
	}
	return true, ErrStashed
}

// rereset does again a hard reset that kept changes, keeping those there
// are now. Refused, as by a file git does not know that the commit would
// overwrite, it puts them back: by then they are thrown away.
func (l *Log) rereset(step *Step) (saved string, err error) {
	now, err := Take(l.repo)
	if err != nil {
		return "", err
	}
	if outside(now, step.Before, step.After) {
		return "", ErrChangedOutside
	}
	if saved, err = l.keep(); err != nil {
		return "", err
	}
	if _, err := l.repo.Git("reset", "-q", "--hard", "--no-recurse-submodules"); err != nil {
		return "", err
	}
	if err := l.move(step.Before, step.After, false); err != nil {
		return "", errors.Join(err, l.unkeep(saved, step.Label))
	}
	return saved, nil
}

// unkeep puts back the changes keep made a commit of, on the commit they
// were made on. Where they cannot be put back, they become a stash, and
// the error is ErrStashed.
func (l *Log) unkeep(saved, label string) error {
	if saved == "" {
		return nil
	}
	r := l.repo
	if _, err := r.Git("stash", "apply", "-q", "--index", saved); err == nil {
		return nil
	}
	// Halfway, it may have left files as they were not.
	r.Git("reset", "-q", "--hard", "--no-recurse-submodules")
	if _, err := r.Git("stash", "store", "-m", "Catree: before the reset to "+label, saved); err != nil {
		return err
	}
	return ErrStashed
}

// sweepSaved deletes the refs of the changes that no step needs any more.
func (l *Log) sweepSaved() {
	mine := l.saved()
	out, _ := l.repo.Git("for-each-ref", "--format=%(refname) %(committerdate:unix)", savedRefs)
	there := map[string]bool{}
	for line := range strings.SplitSeq(out, "\n") {
		ref, when, _ := strings.Cut(line, " ")
		if ref == "" {
			continue
		}
		if strings.HasPrefix(ref, mine) {
			there[ref] = true
			continue
		}
		// Of another work tree, or of them all as a version before kept
		// them: none is needed once older than any step is kept.
		if at, err := strconv.ParseInt(when, 10, 64); err == nil && time.Since(time.Unix(at, 0)) > maxAge {
			l.repo.Git("update-ref", "-d", ref)
		}
	}
	used := map[string]bool{}
	for _, step := range l.Steps {
		if step.Saved == "" {
			continue
		}
		used[mine+step.Saved] = true
		// Kept by a version before with those of every work tree: here
		// too from now on.
		if !there[mine+step.Saved] {
			l.repo.Git("update-ref", mine+step.Saved, step.Saved)
		}
	}
	for ref := range there {
		if !used[ref] {
			l.repo.Git("update-ref", "-d", ref)
		}
	}
}
