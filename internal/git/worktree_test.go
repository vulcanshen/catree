package git_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

func statusOf(t *testing.T, r *git.Repo) []git.StatusEntry {
	t.Helper()
	st, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStatus(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	if st := statusOf(t, r); len(st) != 0 {
		t.Fatalf("a clean tree has %+v", st)
	}

	s.Write("README.md", "# Changed\n")      // modified, not staged
	s.Write("dir/new file.txt", "new\n")     // untracked, in a new directory
	s.Write("parser.go", "package parser\n") // modified, staged, then modified again
	s.Git("add", "parser.go")
	s.Write("parser.go", "package parser // again\n")
	s.Git("mv", "NOTES.txt", "notes.md") // renamed, staged
	want := []git.StatusEntry{
		{Path: "README.md", Unstaged: 'M'},
		{Path: "notes.md", OldPath: "NOTES.txt", Staged: 'R'},
		{Path: "parser.go", Staged: 'M', Unstaged: 'M'},
		{Path: "dir/new file.txt", Unstaged: '?'},
	}
	if st := statusOf(t, r); !slices.Equal(st, want) {
		t.Errorf("status\n%+v\nwant\n%+v", st, want)
	}
}

func TestStageUnstageCommit(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	s.Write("README.md", "# Changed\n")
	s.Write("new.txt", "new\n")
	if err := os.Remove(filepath.Join(s.Dir, "parser.go")); err != nil {
		t.Fatal(err)
	}

	if err := r.Stage("new.txt", "parser.go"); err != nil {
		t.Fatal(err)
	}
	want := []git.StatusEntry{
		{Path: "README.md", Unstaged: 'M'},
		{Path: "new.txt", Staged: 'A'},
		{Path: "parser.go", Staged: 'D'},
	}
	if st := statusOf(t, r); !slices.Equal(st, want) {
		t.Fatalf("after staging\n%+v\nwant\n%+v", st, want)
	}

	if err := r.Unstage("parser.go"); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, r); st[2] != (git.StatusEntry{Path: "parser.go", Unstaged: 'D'}) {
		t.Errorf("after unstaging: %+v", st)
	}

	head := r.Head()
	if err := r.Commit("Add new\n\nWith a body."); err != nil {
		t.Fatal(err)
	}
	if r.Head() == head || s.Git("log", "-1", "--format=%B") != "Add new\n\nWith a body." {
		t.Errorf("commit: %s", s.Git("log", "-1", "--format=%B"))
	}
	if got := s.Git("show", "--name-only", "--format=", "HEAD"); got != "new.txt" {
		t.Errorf("the commit has %q, want new.txt alone", got)
	}

	if err := r.StageAll(); err != nil {
		t.Fatal(err)
	}
	if err := r.UnstageAll(); err != nil {
		t.Fatal(err)
	}
	for _, e := range statusOf(t, r) {
		if e.Staged != 0 {
			t.Errorf("%+v is staged after UnstageAll", e)
		}
	}
}

func TestUnstageBeforeTheFirstCommit(t *testing.T) {
	s := gittest.New(t)
	r := open(t, s.Dir)
	if r.Head() != "" {
		t.Fatal("an empty repository has a HEAD")
	}
	s.Write("a.txt", "a\n")
	if err := r.Stage("a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := r.Unstage("a.txt"); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, r); !slices.Equal(st, []git.StatusEntry{{Path: "a.txt", Unstaged: '?'}}) {
		t.Errorf("status %+v", st)
	}
}

func TestCommitSaysWhatAHookPrinted(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	hook := filepath.Join(s.Dir, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'lint: trailing space'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.Write("new.txt", "new\n")
	r.Stage("new.txt")
	head := r.Head()
	err := r.Commit("Add new")
	if err == nil || !strings.Contains(err.Error(), "lint: trailing space") {
		t.Errorf("error %v", err)
	}
	if r.Head() != head {
		t.Error("the commit was made")
	}
}

func TestWorkAndIndexFiles(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	s.Write("README.md", "staged\n")
	s.Git("add", "README.md")
	s.Write("README.md", "working\n")
	if text, _, err := r.IndexFile("README.md"); err != nil || text != "staged\n" {
		t.Errorf("index: %q, %v", text, err)
	}
	if text, _, err := r.WorkFile("README.md"); err != nil || text != "working\n" {
		t.Errorf("work tree: %q, %v", text, err)
	}
}

// A linked worktree has its branches and its index outside its directory,
// with the repository it was added to; a repository of its own has none.
func TestWhatGitKeepsOutside(t *testing.T) {
	s := gittest.Sample(t)
	if out := open(t, s.Dir).Outside(); len(out) != 0 {
		t.Errorf("a repository of its own keeps %q outside", out)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	s.Git("worktree", "add", "-q", "-b", "elsewhere", linked, "v1")
	out := open(t, linked).Outside()
	real := func(dir string) string {
		got, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if len(out) != 1 || real(out[0]) != real(filepath.Join(s.Dir, ".git")) {
		t.Errorf("a linked worktree keeps %q outside, not %s", out, filepath.Join(s.Dir, ".git"))
	}
}

// The directories a repository is checked out in, and the repositories
// it keeps in its own, are told; a directory added is taken away, unless
// it has changes not committed.
func TestWorktreesAndSubmodules(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	if got := r.Worktrees(); len(got) != 1 || !got[0].Main || got[0].Branch != "main" || got[0].Head == "" {
		t.Fatalf("alone: %+v", got)
	}
	if got := r.Submodules(); len(got) != 0 {
		t.Fatalf("it keeps %+v", got)
	}
	side := filepath.Join(t.TempDir(), "side")
	s.Git("worktree", "add", "-b", "side", side)
	got := r.Worktrees()
	if len(got) != 2 || got[1].Main || got[1].Branch != "side" || filepath.Base(got[1].Path) != "side" {
		t.Fatalf("with one added: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(side, "kept.txt"), []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveWorktree(got[1].Path); err == nil || !strings.Contains(err.Error(), "modified or untracked") {
		t.Fatalf("with changes not committed, it was taken away: %v", err)
	}
	if err := os.Rename(filepath.Join(side, "kept.txt"), filepath.Join(t.TempDir(), "kept.txt")); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveWorktree(got[1].Path); err != nil {
		t.Fatal(err)
	}
	if got := r.Worktrees(); len(got) != 1 {
		t.Errorf("taken away: %+v", got)
	}

	other := gittest.Sample(t)
	s.Git("-c", "protocol.file.allow=always", "submodule", "add", other.Dir, "vendor/lib")
	subs := r.Submodules()
	if len(subs) != 1 || subs[0].Path != "vendor/lib" || subs[0].State != ' ' || len(subs[0].Hash) < 7 {
		t.Fatalf("kept: %+v", subs)
	}
	if err := r.UpdateSubmodule("vendor/lib"); err != nil {
		t.Error(err)
	}
}

// Whether a merge would go through is told without making it.
func TestWouldConflict(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	s.Git("branch", "theirs")
	s.Write("README.md", "# Ours\n")
	s.Git("commit", "-am", "Ours")
	if got := r.WouldConflict("main", "theirs"); len(got) != 0 {
		t.Errorf("nothing of theirs is new: %q", got)
	}
	s.Git("checkout", "-q", "theirs")
	s.Write("NOTES.txt", "theirs\n")
	s.Git("commit", "-am", "Theirs, elsewhere")
	if got := r.WouldConflict("main", "theirs"); len(got) != 0 {
		t.Errorf("in another file: %q", got)
	}
	s.Write("README.md", "# Theirs\n")
	s.Git("commit", "-am", "Theirs, in the same line")
	s.Git("checkout", "-q", "main")
	before := s.Git("status", "--short")
	if got := r.WouldConflict("main", "theirs"); !slices.Equal(got, []string{"README.md"}) {
		t.Errorf("in the same line: %q", got)
	}
	if after := s.Git("status", "--short"); after != before {
		t.Errorf("asking changed the working directory: %q", after)
	}
	if got := r.WouldConflict("main", "no-such-branch"); got != nil {
		t.Errorf("of a branch there is not: %q", got)
	}
}

// A text is staged as a file's content whether the index has the file
// or not, and the work tree is left alone.
func TestStageText(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	s.Write("README.md", "# Sample\n\nmore\n\nand more\n")
	if err := r.StageText("README.md", "# Sample\n\nmore\n"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("show", ":README.md"); got != "# Sample\n\nmore" {
		t.Errorf("staged of a file that is there: %q", got)
	}
	s.Write("new.txt", "new\nand more\n")
	if err := r.StageText("new.txt", "new\n"); err != nil {
		t.Fatalf("of a file the index has not: %v", err)
	}
	if got := s.Git("ls-files", "-s", "new.txt"); !strings.HasPrefix(got, "100644 ") || s.Git("show", ":new.txt") != "new" {
		t.Errorf("staged of a new file: %q", got)
	}
	if got := s.Git("status", "--porcelain"); got != "MM README.md\nAM new.txt" {
		t.Errorf("status %q", got)
	}
}
