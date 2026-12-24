package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

// A file is named by its name, whatever is in it: "[id].txt" is not also
// "d.txt", as a pattern would have it.
func TestAFileNamedLikeAPattern(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("p/[id].txt", "one\n")
	s.Write("p/d.txt", "one\n")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "two files")
	r := open(t, s.Dir)

	s.Write("p/[id].txt", "two\n")
	s.Write("p/d.txt", "two\n")
	if err := r.Stage("p/[id].txt"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "M  \"p/[id].txt\"\n M p/d.txt" && got != "M  p/[id].txt\n M p/d.txt" {
		t.Fatalf("staged one: %q", got)
	}
	s.Git("add", "-A")
	if err := r.Unstage("p/[id].txt"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("diff", "--cached", "--name-only"); got != "p/d.txt" {
		t.Errorf("unstaged one, and staged is left %q", got)
	}
	if found, err := r.Touching("[ID]"); err != nil || len(found) != 1 {
		t.Errorf("the commits that touched it: %v, %v", found, err)
	}
}

// What a hook asks git is asked as the hook wrote it: a pattern there is
// a pattern still.
func TestAHookAsksGitWithItsOwnPatterns(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	hook := filepath.Join(s.Dir, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngit diff --cached --name-only -- '*.txt' >.git/hook-saw\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.Write("new.txt", "new\n")
	r.Stage("new.txt")
	if err := r.Commit("Add new"); err != nil {
		t.Fatal(err)
	}
	if saw := read(t, s, ".git/hook-saw"); strings.TrimSpace(saw) != "new.txt" {
		t.Errorf("the hook was told of %q", saw)
	}
}

// The commits that changed a file are those of that file, whatever its
// name would stand for as a pattern.
func TestTheHistoryOfAFileNamedLikeAPattern(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("The one", "p/[id].txt", "one\n")
	s.Commit("Another", "p/d.txt", "one\n")
	r := open(t, s.Dir)
	revs, err := r.FileLog("", "p/[id].txt")
	if err != nil || len(revs) != 1 {
		t.Errorf("%d commits changed it, %v", len(revs), err)
	}
}
