package oplog

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// savedRefs name the commits that keep what hard resets threw away, so
// that git does not clean them up while a step needs them.
const savedRefs = "refs/catree/saved/"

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
	if _, err := l.repo.Git("reset", "-q", "--hard", hash, "--"); err != nil {
		return err
	}
	after, err := Take(l.repo)
	if err != nil {
		return err
	}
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
	there, err := names("ls-tree", "-r", "--name-only", "-z", hash)
	if err != nil {
		return nil, err
	}
	var lost []string
	for name := range there {
		if known[name] {
			continue
		}
		if at, err := os.Lstat(l.abs(name)); err == nil && !at.IsDir() {
			lost = append(lost, name)
		}
	}
	slices.Sort(lost)
	return lost, nil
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
	_, err = l.repo.Git("update-ref", savedRefs+hash, hash)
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
		r.Git("reset", "-q", "--hard")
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
	if !now.Equal(step.Before) {
		return "", ErrChangedOutside
	}
	if saved, err = l.keep(); err != nil {
		return "", err
	}
	if _, err := l.repo.Git("reset", "-q", "--hard"); err != nil {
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
	r.Git("reset", "-q", "--hard")
	if _, err := r.Git("stash", "store", "-m", "Catree: before the reset to "+label, saved); err != nil {
		return err
	}
	return ErrStashed
}

// sweepSaved deletes the refs of the changes that no step needs any more.
func (l *Log) sweepSaved() {
	out, err := l.repo.Git("for-each-ref", "--format=%(refname)", savedRefs)
	if err != nil || out == "" {
		return
	}
	used := map[string]bool{}
	for _, step := range l.Steps {
		used[savedRefs+step.Saved] = true
	}
	for _, ref := range strings.Split(out, "\n") {
		if !used[ref] {
			l.repo.Git("update-ref", "-d", ref)
		}
	}
}
