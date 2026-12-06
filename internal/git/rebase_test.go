package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// conflicting makes a branch, topic, of two commits whose first changes
// the line main changed after it left: moved onto main, it stops there.
// It returns the two commits of topic.
func conflicting(t *testing.T) (s *gittest.Repo, first, second string) {
	t.Helper()
	s = gittest.New(t)
	s.Commit("Start", "file.txt", "one\n")
	s.Commit("Other", "other.txt", "other\n")
	s.Git("checkout", "-q", "-b", "topic")
	first = s.Commit("Topic", "file.txt", "topic\n")
	second = s.Commit("Topic two", "two.txt", "2\n")
	s.Git("checkout", "-q", "main")
	s.Commit("Main", "file.txt", "main\n")
	s.Git("checkout", "-q", "topic")
	return s, first, second
}

func read(t *testing.T, s *gittest.Repo, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A rebase stopped halfway is not given up by one begun over it: the
// second begins nothing, and the first goes on from where it was, with
// what it was given to read.
func TestARebaseUnderWayIsNotBegunAgain(t *testing.T) {
	s, first, second := conflicting(t)
	r := open(t, s.Dir)
	todos := []git.Todo{{Action: git.Keep, Hash: first}, {Action: git.Reword, Hash: second, Message: "Two, again"}}
	if err := r.Rework("main", todos); err != git.ErrConflicts {
		t.Fatalf("the rework says %v", err)
	}
	s.Write("file.txt", "both\n")
	s.Git("add", "file.txt")
	for name, again := range map[string]func() error{
		"Rebase":     func() error { return r.Rebase("main") },
		"PullRebase": r.PullRebase,
		"Rework":     func() error { return r.Rework("main", []git.Todo{{Action: git.Keep, Hash: first}}) },
	} {
		if err := again(); !errors.Is(err, git.ErrUnderWay) {
			t.Errorf("%s over a rebase under way says %v", name, err)
		}
		if kind := r.Progress().Kind; kind != "rebase" {
			t.Fatalf("after %s, under way: %q", name, kind)
		}
		if got := s.Git("diff", "--cached", "--name-only"); got != "file.txt" {
			t.Fatalf("after %s, what was resolved is %q", name, got)
		}
	}
	if err := r.ContinueRebase(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("log", "--format=%s", "main..HEAD"); got != "Two, again\nTopic" {
		t.Errorf("the commits are %q", got)
	}
	if got := read(t, s, "file.txt"); got != "both\n" {
		t.Errorf("the file is %q", got)
	}
}

// An editor the user's environment names is not opened by a rebase: with
// no terminal it fails, or is waited for for good.
func TestARebaseOpensNoEditorOfTheEnvironment(t *testing.T) {
	t.Setenv("GIT_EDITOR", "false")
	s, first, second := conflicting(t)
	r := open(t, s.Dir)
	if err := r.Rebase("main"); err != git.ErrConflicts {
		t.Fatalf("the rebase says %v", err)
	}
	s.Write("file.txt", "both\n")
	s.Git("add", "file.txt")
	if err := r.ContinueRebase(); err != nil {
		t.Errorf("going on says %v", err)
	}
	if got := s.Git("log", "--format=%s", "main..HEAD"); got != "Topic two\nTopic" {
		t.Errorf("the commits are %q", got)
	}
	if got := read(t, s, "file.txt"); got != "both\n" {
		t.Errorf("the file is %q", got)
	}

	// Nor by the message of two commits made one.
	s.Git("checkout", "-q", "-B", "joined", second)
	if err := r.Rework(first+"^", []git.Todo{{Action: git.Keep, Hash: first}, {Action: git.Squash, Hash: second}}); err != nil {
		t.Fatalf("the rework says %v", err)
	}
	if got := s.Git("rev-list", "--count", first+"^..HEAD"); got != "1" {
		t.Errorf("%s commits left", got)
	}
}
