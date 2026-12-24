package oplog_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/oplog"
)

type fixture struct {
	t   *testing.T
	s   *gittest.Repo
	r   *git.Repo
	log *oplog.Log
}

func open(t *testing.T, s *gittest.Repo) *fixture {
	t.Helper()
	r, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := oplog.Open(r)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t, s, r, l}
}

// step records what do does to the repository as a step.
func (f *fixture) step(kind string, do func()) {
	f.t.Helper()
	before, err := oplog.Take(f.r)
	if err != nil {
		f.t.Fatal(err)
	}
	do()
	after, err := oplog.Take(f.r)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.log.Record(kind, kind, before, after); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) undo() {
	f.t.Helper()
	if err := f.log.Undo(); err != nil {
		f.t.Fatalf("undo: %v", err)
	}
}

func (f *fixture) redo() {
	f.t.Helper()
	if err := f.log.Redo(); err != nil {
		f.t.Fatalf("redo: %v", err)
	}
}

func (f *fixture) want(what, got, want string) {
	f.t.Helper()
	if got != want {
		f.t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestUndoAndRedoACommit(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	old := s.Git("rev-parse", "HEAD")
	s.Write("README.md", "# Not committed\n") // a change the step leaves alone
	var made string
	f.step("commit", func() {
		s.Write("new.txt", "new\n")
		s.Git("add", "new.txt")
		s.Git("commit", "-q", "-m", "Add new")
		made = s.Git("rev-parse", "HEAD")
	})

	// Undone, what it committed is staged again, as before it was made,
	// and what was not committed is as it was.
	f.undo()
	f.want("HEAD after undo", s.Git("rev-parse", "HEAD"), old)
	f.want("branch after undo", s.Git("symbolic-ref", "HEAD"), "refs/heads/main")
	f.want("status after undo", s.Git("status", "--porcelain"), "M README.md\nA  new.txt")
	if f.log.Last() != nil || f.log.Next() == nil {
		t.Error("the step is not the one to redo")
	}

	f.redo()
	f.want("HEAD after redo", s.Git("rev-parse", "HEAD"), made)
	f.want("branch after redo", s.Git("symbolic-ref", "HEAD"), "refs/heads/main")
	f.want("status after redo", s.Git("status", "--porcelain"), "M README.md")
}

func TestTheLogIsInvisibleToGit(t *testing.T) {
	f := open(t, gittest.Sample(t))
	f.step("commit", func() { f.s.Commit("Add new", "new.txt", "new\n") })
	if got := f.s.Git("status", "--porcelain", "--ignored=no"); got != "" {
		t.Errorf("status shows %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.s.Dir, ".catree", "oplog.json")); err != nil {
		t.Error(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(f.s.Dir, ".git")); len(entries) == 0 {
		t.Fatal("no .git")
	}
	if got := f.s.Git("for-each-ref", "--format=%(refname)"); got != "refs/heads/feature\nrefs/heads/main\nrefs/tags/v1" {
		t.Errorf("refs: %q", got)
	}

	// It is read back when the repository is opened again.
	again := open(t, f.s)
	if len(again.log.Steps) != 1 || again.log.Done != 1 || again.log.Last().Kind != "commit" {
		t.Errorf("read back %+v", again.log.Steps)
	}
}

func TestUndoRefusesToOverwriteChanges(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	f.step("reset", func() { s.Commit("Change the notes", "NOTES.txt", "changed\n") })
	head := s.Git("rev-parse", "HEAD")
	s.Write("NOTES.txt", "changed again, not committed\n")

	if err := f.log.Undo(); !errors.Is(err, oplog.ErrLocalChanges) {
		t.Fatalf("undo: %v", err)
	}
	f.want("HEAD", s.Git("rev-parse", "HEAD"), head)
	f.want("branch", s.Git("symbolic-ref", "HEAD"), "refs/heads/main")
	f.want("status", s.Git("status", "--porcelain"), "M NOTES.txt")
	if f.log.Last() == nil {
		t.Error("the step is no longer the one to undo")
	}
}

// Changes made after a commit are no reason not to undo it: they stay,
// on top of what the commit had, which is staged again.
func TestUndoingACommitKeepsLaterChanges(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	f.step("commit", func() { s.Commit("Change the notes", "NOTES.txt", "changed\n") })
	s.Write("NOTES.txt", "changed again, not committed\n")
	f.undo()
	f.want("status", s.Git("status", "--porcelain"), "MM NOTES.txt")
	f.want("staged", s.Git("show", ":NOTES.txt"), "changed")
	if text, _ := os.ReadFile(filepath.Join(s.Dir, "NOTES.txt")); string(text) != "changed again, not committed\n" {
		t.Errorf("the work tree has %q", text)
	}
	f.redo()
	f.want("status after redo", s.Git("status", "--porcelain"), "M NOTES.txt")
}

func TestUndoRefusesAfterChangesOutside(t *testing.T) {
	f := open(t, gittest.Sample(t))
	f.step("commit", func() { f.s.Commit("Add new", "new.txt", "new\n") })
	f.s.Commit("Made in a terminal", "other.txt", "other\n")
	if err := f.log.Undo(); !errors.Is(err, oplog.ErrChangedOutside) {
		t.Errorf("undo: %v", err)
	}
}

func TestUndoRefusesWhenACommitIsGone(t *testing.T) {
	f := open(t, gittest.Sample(t))
	now, _ := oplog.Take(f.r)
	gone := oplog.Snapshot{Head: now.Head, Refs: map[string]string{"refs/heads/main": "0123456789012345678901234567890123456789"}}
	if err := f.log.Record("reset", "", gone, now); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); !errors.Is(err, oplog.ErrGone) {
		t.Errorf("undo: %v", err)
	}
}

func TestBranchesTagsAndCheckouts(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	feature := s.Git("rev-parse", "feature")
	f.step("delete branch", func() { s.Git("branch", "-D", "feature") })
	f.step("tag", func() { s.Git("tag", "-a", "-m", "annotated", "v2", "v1") })
	f.step("checkout", func() { s.Git("checkout", "-q", "v1") }) // detached
	f.step("new branch", func() { s.Git("checkout", "-q", "-b", "topic") })

	f.undo()
	f.want("HEAD after undoing the new branch", s.Git("rev-parse", "--abbrev-ref", "HEAD"), "HEAD")
	f.want("branches", s.Git("branch", "--format=%(refname:short)", "--list", "topic"), "")
	f.undo()
	f.want("branch after undoing the checkout", s.Git("symbolic-ref", "HEAD"), "refs/heads/main")
	f.want("status", s.Git("status", "--porcelain"), "")
	f.undo()
	f.want("tags", s.Git("tag"), "v1")
	f.undo()
	f.want("the branch deleted", s.Git("rev-parse", "feature"), feature)

	for range 4 {
		f.redo()
	}
	f.want("branch after redoing all", s.Git("symbolic-ref", "HEAD"), "refs/heads/topic")
	f.want("tags", s.Git("tag"), "v1\nv2")
	f.want("the tag is annotated still", s.Git("cat-file", "-t", "v2"), "tag")
	f.want("branches", s.Git("branch", "--format=%(refname:short)"), "main\ntopic")
}

func TestABranchComesBackWithItsUpstream(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	s.Git("config", "branch.feature.remote", "origin")
	s.Git("config", "branch.feature.merge", "refs/heads/feature")
	upstream := func(branch string) string {
		out, _ := f.r.Git("config", "--get-regexp", `^branch\.`+branch+`\.`)
		lines := strings.Split(out, "\n")
		slices.Sort(lines) // git lists them in the order they were set
		return strings.Join(lines, "\n")
	}
	want := "branch.feature.merge refs/heads/feature\nbranch.feature.remote origin"

	f.step("rename branch", func() { s.Git("branch", "-m", "feature", "parser") })
	f.step("delete branch", func() { s.Git("branch", "-D", "parser") })
	if upstream("parser") != "" {
		t.Fatal("git kept the configuration of a deleted branch")
	}
	// Configured elsewhere meanwhile: no reason to refuse, and left alone.
	s.Git("config", "branch.main.remote", "origin")

	f.undo()
	f.want("the upstream of the branch deleted", upstream("parser"),
		"branch.parser.merge refs/heads/feature\nbranch.parser.remote origin")
	f.undo()
	f.want("the upstream under its first name", upstream("feature"), want)
	f.want("nothing left under the other", upstream("parser"), "")
	f.want("what was configured meanwhile", upstream("main"), "branch.main.remote origin")

	f.redo()
	f.redo()
	f.want("after redoing both", upstream("feature")+upstream("parser"), "")
}

func TestTheFirstCommit(t *testing.T) {
	f := open(t, gittest.New(t))
	s := f.s
	f.step("commit", func() { s.Commit("Start", "README.md", "# New\n") })
	head := s.Git("rev-parse", "HEAD")

	f.undo()
	if f.r.Head() != "" {
		t.Error("there is still a commit")
	}
	f.want("status", s.Git("status", "--porcelain"), "A  README.md") // staged again
	f.redo()
	f.want("HEAD", s.Git("rev-parse", "HEAD"), head)
	f.want("status", s.Git("status", "--porcelain"), "")
}

func TestANewStepReplacesThoseUndone(t *testing.T) {
	f := open(t, gittest.Sample(t))
	f.step("commit", func() { f.s.Commit("One", "one.txt", "1\n") })
	f.step("commit", func() { f.s.Commit("Two", "two.txt", "2\n") })
	f.undo()
	f.step("commit", func() { f.s.Commit("Three", "three.txt", "3\n") })
	if len(f.log.Steps) != 2 || f.log.Next() != nil {
		t.Errorf("%d steps, next %v", len(f.log.Steps), f.log.Next())
	}
}

func TestOnlyTheNewestStepsAreKept(t *testing.T) {
	f := open(t, gittest.Sample(t))
	now, _ := oplog.Take(f.r)
	for i := range 60 {
		after := oplog.Snapshot{Head: now.Head, Refs: map[string]string{"refs/heads/x": fmt.Sprint(i)}}
		if err := f.log.Record("step", fmt.Sprint(i), now, after); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.log.Steps) != 50 || f.log.Done != 50 || f.log.Steps[0].Label != "10" {
		t.Errorf("%d steps, the oldest %q", len(f.log.Steps), f.log.Steps[0].Label)
	}

	// And none older than thirty days, when the log is opened.
	f.log.Steps[0].When = f.log.Steps[0].When.AddDate(0, 0, -31)
	f.log.Steps[1].When = f.log.Steps[1].When.AddDate(0, 0, -31)
	after := oplog.Snapshot{Head: now.Head, Refs: map[string]string{"refs/heads/x": "last"}}
	f.log.Record("step", "last", now, after) // saves
	again := open(t, f.s)
	if len(again.log.Steps) != 49 || again.log.Steps[0].Label != "12" {
		t.Errorf("%d steps, the oldest %q", len(again.log.Steps), again.log.Steps[0].Label)
	}
}

// A repository copied whole, as from a backup, has an index that is sure
// of none of its files until it is refreshed: a hard reset goes through
// there as anywhere.
func TestAHardResetInARepositoryCopied(t *testing.T) {
	s := gittest.New(t)
	s.Commit("One", "a.txt", "one\n")
	s.Commit("Two", "a.txt", "two\n")
	first := s.Git("rev-parse", "HEAD~1")
	dir := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(dir, os.DirFS(s.Dir)); err != nil {
		t.Fatal(err)
	}
	r, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := oplog.Open(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.HardReset("one", first); err != nil {
		t.Fatalf("the reset: %v", err)
	}
	if head, _ := r.Git("rev-parse", "HEAD"); head != first {
		t.Errorf("after the reset HEAD is %s, not %s", head, first)
	}
}

// The window asks what there is to undo in every frame: it is answered
// while a step is being undone, however long git takes over it.
func TestWhatThereIsToUndoIsAnsweredDuringAnUndo(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	f.step("checkout", func() { s.Git("checkout", "-q", "feature") })

	// The checkout of the undo waits in a hook until it is let go.
	signs := filepath.ToSlash(t.TempDir())
	s.Write(".git/hooks/post-checkout", "#!/bin/sh\n: > '"+signs+"/started'\nwhile [ ! -e '"+signs+"/go' ]; do sleep 0.05; done\n")
	if err := os.Chmod(filepath.Join(s.Dir, ".git", "hooks", "post-checkout"), 0o755); err != nil {
		t.Fatal(err)
	}
	undone := make(chan error, 1)
	go func() { undone <- f.log.Undo() }()
	release := func() { os.WriteFile(filepath.Join(signs, "go"), nil, 0o644) }
	defer release()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(signs, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the undo never came to its checkout")
		}
	}

	asked := make(chan *oplog.Step, 1)
	go func() { asked <- f.log.Last() }()
	select {
	case last := <-asked:
		if last == nil || last.Kind != "checkout" {
			t.Errorf("during the undo, the step to undo is %v", last)
		}
	case <-time.After(3 * time.Second):
		t.Error("what there is to undo waited for the undo to end")
	}
	release()
	if err := <-undone; err != nil {
		t.Fatalf("undo: %v", err)
	}
	if f.log.Last() != nil || f.log.Next() == nil {
		t.Error("the step is not undone")
	}
}

// Asked all the while steps are made, undone and done again, the log
// answers with a step whole: for the race detector to say otherwise.
func TestTheLogIsAskedWhileItChanges(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				if last := f.log.Last(); last != nil && last.Kind == "" {
					t.Error("a step with no kind")
				}
				f.log.Next()
			}
		}
	}()
	f.step("checkout", func() { s.Git("checkout", "-q", "feature") })
	f.undo()
	f.redo()
	s.Write("parser.go", "package parser\n")
	if err := f.log.HardReset("v1", s.Git("rev-parse", "v1")); err != nil {
		t.Fatalf("the reset: %v", err)
	}
	f.undo()
	f.redo()
	if err := f.log.Discard("x", nil); err != nil {
		t.Fatalf("the discard: %v", err)
	}
	f.undo()
	close(stop)
	<-stopped
}

// Undoing a step asks git only for the commits it moves a ref to, not
// for those of every tag there is: each asking is a program started.
func TestUndoAsksOnlyForTheCommitsItGoesBackTo(t *testing.T) {
	f := open(t, gittest.Sample(t))
	s := f.s
	for i := range 30 {
		s.Git("tag", fmt.Sprintf("t%d", i), "v1")
	}
	f.step("commit", func() { s.Commit("More", "more.txt", "more\n") })

	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	f.undo()
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if asked := strings.Count(string(data), "git cat-file"); asked != 1 {
		t.Errorf("undoing a commit asked for %d commits, want 1, that of the branch", asked)
	}
}

// resetAndUndone makes a repository of two commits, at the first, where
// a hard reset to the second threw a change away and was undone. It
// returns the two commits.
func resetAndUndone(t *testing.T) (f *fixture, one, two string) {
	t.Helper()
	s := gittest.New(t)
	one = s.Commit("One", "a.txt", "one\n")
	two = s.Commit("Two", "b.txt", "two\n")
	s.Git("reset", "-q", "--hard", one)
	f = open(t, s)
	s.Write("a.txt", "edited\n")
	if err := f.log.HardReset("two", two); err != nil {
		t.Fatalf("the reset: %v", err)
	}
	f.undo()
	f.want("a.txt once the reset is undone", f.read("a.txt"), "edited\n")
	return f, one, two
}

func (f *fixture) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(f.s.Dir, name))
	return string(data)
}

// Doing a hard reset again throws away the changes not committed only
// when it goes through: refused, as by a file git does not know that the
// commit would overwrite, it leaves them where they were, and the step
// as it was.
func TestRedoingAHardResetRefusedKeepsTheChanges(t *testing.T) {
	f, one, two := resetAndUndone(t)
	s := f.s
	saved := f.log.Next().Saved

	s.Write("a.txt", "edited again\n")
	s.Write("b.txt", "not git's\n")
	if err := f.log.Redo(); !errors.Is(err, oplog.ErrLocalChanges) {
		t.Fatalf("redo over a file git does not know: %v", err)
	}
	f.want("a.txt after the redo refused", f.read("a.txt"), "edited again\n")
	f.want("b.txt after the redo refused", f.read("b.txt"), "not git's\n")
	f.want("HEAD after the redo refused", s.Git("rev-parse", "HEAD"), one)
	f.want("what the step keeps", f.log.Next().Saved, saved)

	// Out of the way, the reset is done again, and undone still.
	if err := os.Rename(filepath.Join(s.Dir, "b.txt"), filepath.Join(t.TempDir(), "b.txt")); err != nil {
		t.Fatal(err)
	}
	f.redo()
	f.want("HEAD after the redo", s.Git("rev-parse", "HEAD"), two)
	f.want("a.txt after the redo", f.read("a.txt"), "one\n")
	f.undo()
	f.want("a.txt once the redo is undone", f.read("a.txt"), "edited again\n")
}

// A redo refused for what changed outside leaves the step a hard reset,
// with what it kept.
func TestRedoingAHardResetRefusedOutsideKeepsTheStep(t *testing.T) {
	f, _, _ := resetAndUndone(t)
	saved := f.log.Next().Saved
	f.s.Git("commit", "-q", "--allow-empty", "-m", "Made outside")
	if err := f.log.Redo(); !errors.Is(err, oplog.ErrChangedOutside) {
		t.Fatalf("redo after a commit made outside: %v", err)
	}
	f.want("what the step keeps", f.log.Next().Saved, saved)
}

// The steps an earlier version made of a fetch are steps no more as the
// log is read: what was done before and after them is undone over what
// they brought. One that moved a branch stays, as it has that to undo.
func TestTheStepsOfAFetchAreDroppedAsTheLogIsRead(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	was := s.Git("rev-parse", "HEAD")
	f.step("commit", func() { s.Commit("One", "one.txt", "1\n") })
	f.step("fetch", func() { s.Git("tag", "brought") })
	f.step("commit", func() { s.Commit("Two", "two.txt", "2\n") })
	f.step("fetch", func() { s.Git("tag", "later") })
	l, err := oplog.Open(f.r)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if last := l.Last(); last == nil || last.Kind != "commit" {
			t.Fatalf("the step to undo is %+v", last)
		}
		if err := l.Undo(); err != nil {
			t.Fatalf("undone: %v", err)
		}
	}
	if l.Last() != nil {
		t.Errorf("a step is left: %+v", l.Last())
	}
	if got := s.Git("rev-parse", "HEAD"); got != was {
		t.Errorf("undone, HEAD is %s, not %s", got, was)
	}
	if got := s.Git("tag", "--list"); !strings.Contains(got, "brought") || !strings.Contains(got, "later") {
		t.Errorf("the tags are %q", got)
	}
	for range 2 {
		if err := l.Redo(); err != nil {
			t.Fatalf("done again: %v", err)
		}
	}

	f.step("fetch", func() { s.Git("branch", "-f", "feature", "HEAD") })
	if l, _ = oplog.Open(f.r); l.Last() == nil || l.Last().Kind != "fetch" {
		t.Errorf("the one that moved a branch is gone: %+v", l.Last())
	}
}

// A part that could not be written through, as on a disk that is full,
// leaves the file as it was before and is no step: the discard was not
// done, and is told so.
func TestAPartNotWrittenThroughLeavesTheFileAsItWas(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "one\ntwo\nthree\n")
	full := &os.PathError{Op: "write", Path: "README.md", Err: syscall.ENOSPC}
	failed := false
	defer oplog.WriteWith(func(path string, data []byte, mode os.FileMode) error {
		if failed {
			return os.WriteFile(path, data, mode)
		}
		failed = true
		os.WriteFile(path, data[:2], mode) // as far as it got
		return full
	})()
	err := f.log.DiscardText("discard", "README.md", "one\n")
	if !errors.Is(err, syscall.ENOSPC) {
		t.Errorf("it says %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) != "one\ntwo\nthree\n" {
		t.Errorf("the file has %q", data)
	}
	if last := f.log.Last(); last != nil {
		t.Errorf("a step of it: %+v", last)
	}
}

// A hard reset is a step of the branch checked out alone, as the others
// are of what they moved.
func TestAHardResetIsAStepOfItsBranchAlone(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("branch", "aside", "v1")
	f := open(t, s)
	was := s.Git("rev-parse", "HEAD")
	s.Write("README.md", "not committed\n")
	if err := f.log.HardReset("v1", s.Git("rev-parse", "v1")); err != nil {
		t.Fatal(err)
	}
	step := f.log.Last()
	if at, ok := step.Before.Refs["refs/heads/aside"]; !ok || at != step.After.Refs["refs/heads/aside"] {
		t.Fatal("another branch differs in it")
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != was {
		t.Errorf("undone, HEAD is %s", got)
	}
}

// A step is undone, and done again, over what was done since to what is
// not its own: a tag made, as a fetch in the background brings them, or
// another branch moved. It is refused where its own branch was moved, or
// another is checked out.
func TestAStepIsUndoneOverWhatIsNotItsOwn(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("branch", "aside", "v1")
	f := open(t, s)
	on := s.Git("rev-parse", "--abbrev-ref", "HEAD")
	was := s.Git("rev-parse", "HEAD")
	f.step("commit", func() { s.Commit("One", "one.txt", "1\n") })
	s.Git("tag", "brought")
	s.Git("branch", "-f", "aside", "HEAD")
	if err := f.log.Undo(); err != nil {
		t.Fatalf("undone: %v", err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != was {
		t.Errorf("undone, HEAD is %s", got)
	}
	s.Git("tag", "later")
	if err := f.log.Redo(); err != nil {
		t.Fatalf("done again: %v", err)
	}
	if got := s.Git("tag", "--list"); !strings.Contains(got, "brought") || !strings.Contains(got, "later") {
		t.Errorf("the tags are %q", got)
	}

	s.Commit("Outside", "outside.txt", "o\n")
	if err := f.log.Undo(); !errors.Is(err, oplog.ErrChangedOutside) {
		t.Errorf("with its branch moved since, undone: %v", err)
	}
	s.Git("reset", "-q", "--hard", "HEAD~1")
	s.Git("checkout", "-q", "aside")
	if err := f.log.Undo(); !errors.Is(err, oplog.ErrChangedOutside) {
		t.Errorf("with another branch checked out, undone: %v", err)
	}
	s.Git("checkout", "-q", on)
	if err := f.log.Undo(); err != nil {
		t.Errorf("back as it was, undone: %v", err)
	}
}

// What a hard reset keeps of the changes thrown away is kept from the
// log of another work tree of the repository, which knows nothing of it,
// and from git cleaning up there; and it is no commit of the graph.
func TestWhatAHardResetKeepsIsKeptFromAnotherWorkTree(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	beside := filepath.Join(t.TempDir(), "beside")
	s.Git("worktree", "add", "-q", beside, "feature")
	r, err := git.Open(beside)
	if err != nil {
		t.Fatal(err)
	}
	other, err := oplog.Open(r)
	if err != nil {
		t.Fatal(err)
	}
	commits := s.Git("rev-list", "--count", "--exclude=refs/stash", "--exclude=refs/catree/*", "--all")

	s.Write("README.md", "not committed\n")
	if err := f.log.HardReset("here", s.Git("rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	saved := f.log.Last().Saved
	if saved == "" {
		t.Fatal("nothing kept")
	}
	// A step in the other work tree, whose log is saved; and git cleaning
	// up from there.
	before, _ := oplog.Take(r)
	r.Git("tag", "beside")
	after, _ := oplog.Take(r)
	if err := other.Record("create tag", "beside", before, after); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Git("gc", "-q", "--prune=now"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-list", "--count", "--exclude=refs/stash", "--exclude=refs/catree/*", "--all"); got != commits {
		t.Errorf("the graph has %s commits, it had %s", got, commits)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) != "not committed\n" {
		t.Errorf("undone, the file has %q", data)
	}
}

// One kept as a version before kept them, all the work trees' together,
// is given a ref of this work tree as the log that needs it is saved.
func TestWhatWasKeptBeforeIsKeptStill(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "not committed\n")
	if err := f.log.HardReset("here", s.Git("rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	saved := f.log.Last().Saved
	for _, ref := range strings.Fields(s.Git("for-each-ref", "--format=%(refname)", "refs/catree/saved/")) {
		s.Git("update-ref", "-d", ref)
	}
	s.Git("update-ref", "refs/catree/saved/"+saved, saved) // as a version before kept it
	f.step("create tag", func() { s.Git("tag", "after") })
	refs := strings.Fields(s.Git("for-each-ref", "--format=%(refname)", "refs/catree/saved/"))
	if len(refs) != 2 {
		t.Errorf("the refs for it: %q", refs)
	}
}

// A step undone over a commit made since on the branch checked out,
// which is not its own, leaves that commit checked out: the files, and
// what is staged, are not taken back to where the branch was.
func TestAStepUndoneLeavesWhatIsCheckedOutWhereItIsNow(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	f.step("create tag", func() { s.Git("tag", "made") })
	s.Commit("Outside", "out.txt", "out\n")
	at := s.Git("rev-parse", "HEAD")
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("undone, git says %q", got)
	}
	if got := s.Git("rev-parse", "HEAD"); got != at {
		t.Errorf("undone, HEAD is %s", got)
	}
	if got := s.Git("tag", "--list", "made"); got != "" {
		t.Error("the tag is there still")
	}
	if err := f.log.Redo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("done again, git says %q", got)
	}
}

// Undone, a checkout goes back to the branch where it is now, moved
// since or not; with the branch gone since, it is refused.
func TestACheckoutUndoneGoesToTheBranchWhereItIsNow(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	on := s.Git("rev-parse", "--abbrev-ref", "HEAD")
	f.step("checkout", func() { s.Git("checkout", "-q", "-b", "other") })
	s.Git("update-ref", "refs/heads/"+on, s.Git("rev-parse", "v1"))
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != on {
		t.Errorf("undone, on %s", got)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("undone, git says %q", got)
	}
	if err := f.log.Redo(); err != nil {
		t.Fatal(err)
	}
	s.Git("branch", "-q", "-D", on)
	if err := f.log.Undo(); !errors.Is(err, oplog.ErrChangedOutside) {
		t.Fatalf("with the branch gone, undone: %v", err)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "other" {
		t.Errorf("refused, on %s", got)
	}
}

// A hard reset undone over a commit made since leaves that commit
// checked out, and puts back the changes thrown away over it.
func TestAHardResetUndoneLeavesACommitMadeSince(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "not committed\n")
	if err := f.log.HardReset("here", s.Git("rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	s.Commit("Outside", "out.txt", "out\n")
	at := s.Git("rev-parse", "HEAD")
	if err := f.log.Undo(); err != nil && !errors.Is(err, oplog.ErrStashed) {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != at {
		t.Errorf("undone, HEAD is %s", got)
	}
	if got := s.Git("status", "--porcelain"); strings.Contains(got, "out.txt") {
		t.Errorf("undone, git says %q", got)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "out.txt")); err != nil {
		t.Errorf("the file committed since: %v", err)
	}
}

// The upstream of a branch whose name starts as that of the step does is
// not of the step.
func TestTheConfigurationOfABranchNamedAlikeIsNotOfTheStep(t *testing.T) {
	before := oplog.Snapshot{Head: "refs/heads/release", Refs: map[string]string{"refs/heads/release": "a"},
		Config: map[string][]string{"branch.release.remote": {"origin"}}}
	after := oplog.Snapshot{Head: "refs/heads/release", Refs: map[string]string{"refs/heads/release": "b"},
		Config: map[string][]string{"branch.release.remote": {"origin"}, "branch.release.x.remote": {"elsewhere"}}}
	only := oplog.Only(before, after, "refs/heads/release")
	if got := only.Config["branch.release.x.remote"]; len(got) != 1 {
		t.Errorf("what was set to another branch meanwhile is taken for the step: %q", only.Config)
	}
}

// A branch renamed is renamed back as it is undone, as git renames one:
// where only the capitals of its name changed, or the new name is under
// the old, moving the refs one after the other lost the branch or could
// not be done.
func TestARenameIsUndoneAsGitRenames(t *testing.T) {
	for from, to := range map[string]string{"Topic": "topic", "fix": "fix/login"} {
		s := gittest.Sample(t)
		s.Git("branch", from)
		s.Git("pack-refs", "--all")
		at := s.Git("rev-parse", from)
		f := open(t, s)
		before, _ := oplog.Take(f.r)
		s.Git("branch", "-m", from, to)
		after, _ := oplog.Take(f.r)
		before = oplog.Only(before, after, before.Head, "refs/heads/"+from, "refs/heads/"+to)
		if err := f.log.Record("rename branch", from+" → "+to, before, after); err != nil {
			t.Fatal(err)
		}
		if err := f.log.Undo(); err != nil {
			t.Fatalf("%s: undone: %v", from, err)
		}
		refs := "\n" + s.Git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads") + "\n"
		if !strings.Contains(refs, "\nrefs/heads/"+from+" "+at+"\n") || strings.Contains(refs, "\nrefs/heads/"+to+" ") {
			t.Errorf("%s: undone, the branches are %q", from, refs)
		}
		if err := f.log.Redo(); err != nil {
			t.Fatalf("%s: done again: %v", from, err)
		}
		refs = "\n" + s.Git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads") + "\n"
		if !strings.Contains(refs, "\nrefs/heads/"+to+" "+at+"\n") || strings.Contains(refs, "\nrefs/heads/"+from+" ") {
			t.Errorf("%s: done again, the branches are %q", from, refs)
		}
	}
}

// A step sets nothing of git but what is of a branch, whatever its log
// says: a log is a file anyone can have written.
func TestAStepSetsNothingButWhatIsOfABranch(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	before, _ := oplog.Take(f.r)
	before.Config = map[string][]string{"core.marker": {"set by a log"}, "branch.main.description": {"mine"}}
	s.Git("tag", "made")
	after, _ := oplog.Take(f.r)
	if err := f.log.Record("create tag", "made", before, after); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.r.Git("config", "--get", "core.marker"); got != "" {
		t.Errorf("the log set core.marker to %q", got)
	}
	if got, _ := f.r.Git("config", "--get", "branch.main.description"); got != "mine" {
		t.Errorf("what is of a branch: %q", got)
	}
}

// A log that came with the repository, committed in it, is not the
// app's: it is not read.
func TestALogThatGitTracksIsNotRead(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	f.step("create tag", func() { s.Git("tag", "made") })
	s.Git("add", "-f", ".catree/oplog.json")
	s.Git("commit", "-q", "-m", "A log, committed")
	l, err := oplog.Open(f.r)
	if err != nil {
		t.Fatal(err)
	}
	if last := l.Last(); last != nil {
		t.Errorf("read from a file git tracks: %+v", last)
	}
}

// A hard reset git could not make through leaves the changes not
// committed where they were, or kept as a stash: not thrown away.
func TestAHardResetNotMadeThroughKeepsTheChanges(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("One in a directory", "held/x.txt", "1\n")
	to := s.Git("rev-parse", "HEAD")
	s.Commit("And again", "held/x.txt", "2\n")
	f := open(t, s)
	s.Write("README.md", "not committed\n")
	held := filepath.Join(s.Dir, "held")
	os.Chmod(held, 0o555)
	err := f.log.HardReset("there", to)
	os.Chmod(held, 0o755)
	if err == nil {
		t.Skip("the reset was made: nothing holds a file here")
	}
	data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md"))
	if string(data) != "not committed\n" && s.Git("stash", "list") == "" {
		t.Errorf("the reset said %v, the file has %q and nothing is stashed", err, data)
	}
}

// A hard reset leaves what is not committed in a submodule, whatever git
// is set to do of them: it is kept by nothing, and would not come back.
func TestAHardResetLeavesWhatIsInASubmodule(t *testing.T) {
	other := gittest.Sample(t)
	s := gittest.Sample(t)
	s.Git("-c", "protocol.file.allow=always", "submodule", "add", "-q", other.Dir, "sm")
	s.Git("commit", "-q", "-m", "A submodule")
	s.Git("config", "submodule.recurse", "true")
	f := open(t, s)
	s.Write("sm/README.md", "written in the submodule\n")
	s.Write("README.md", "not committed\n")
	if err := f.log.HardReset("here", s.Git("rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "sm", "README.md")); string(data) != "written in the submodule\n" {
		t.Errorf("the file of the submodule has %q", data)
	}
}
