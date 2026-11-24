package git_test

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

func TestBranches(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	branches := func() string { return strings.ReplaceAll(s.Git("branch", "--format=%(refname:short)"), "\n", " ") }
	current := func() string { return s.Git("rev-parse", "--abbrev-ref", "HEAD") }

	if err := r.Checkout("feature"); err != nil || current() != "feature" {
		t.Fatalf("checkout: %v, on %s", err, current())
	}
	if err := r.CreateBranch("topic", "v1", false); err != nil || current() != "feature" || s.Git("rev-parse", "topic") != s.Git("rev-parse", "v1") {
		t.Fatalf("create: %v, on %s", err, current())
	}
	if err := r.CreateBranch("work", "main", true); err != nil || current() != "work" {
		t.Fatalf("create and check out: %v, on %s", err, current())
	}
	if err := r.RenameBranch("topic", "topic/renamed"); err != nil || branches() != "feature main topic/renamed work" {
		t.Fatalf("rename: %v, %s", err, branches())
	}
	// Not merged anywhere, and deleted all the same.
	s.Git("checkout", "-q", "topic/renamed")
	s.Commit("Only here", "only.txt", "x\n")
	r.Checkout("main")
	if err := r.DeleteBranch("topic/renamed"); err != nil || branches() != "feature main work" {
		t.Fatalf("delete: %v, %s", err, branches())
	}
	if err := r.DeleteBranch("main"); err == nil {
		t.Error("deleted the branch checked out")
	}

	if err := r.CheckoutCommit(s.Git("rev-parse", "v1")); err != nil || current() != "HEAD" {
		t.Fatalf("checkout of a commit: %v, on %s", err, current())
	}
}

func TestCheckoutKeepsChangesOrRefuses(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	// A change to a file both branches have alike goes along.
	s.Write("README.md", "# Changed\n")
	if err := r.Checkout("feature"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "M README.md" {
		t.Errorf("status %q", got)
	}
	// One to a file they differ in stops the checkout, and says so.
	r.Checkout("main")
	s.Git("checkout", "-q", "--", "README.md")
	s.Write("parser.go", "package changed\n")
	err := r.CheckoutCommit(s.Git("rev-parse", "v1")) // which has no parser.go
	if err == nil || !strings.Contains(err.Error(), "parser.go") {
		t.Errorf("error %v", err)
	}
	if s.Git("rev-parse", "--abbrev-ref", "HEAD") != "main" {
		t.Error("the checkout went through")
	}
}

func TestOnlyOn(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	count := func(branch string) int {
		t.Helper()
		n, err := r.OnlyOn(branch)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("feature"); n != 0 {
		t.Errorf("feature, merged into main, has %d commits of its own", n)
	}
	s.Git("checkout", "-q", "-b", "topic", "v1")
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	if n := count("topic"); n != 0 {
		t.Errorf("topic, checked out, has %d commits no one else has: HEAD has them", n)
	}
	s.Git("checkout", "-q", "main")
	if n := count("topic"); n != 2 {
		t.Errorf("topic has %d commits of its own, want 2", n)
	}
	// A tag, or HEAD detached there, keeps them on the graph.
	s.Git("tag", "keep", "topic~1")
	if n := count("topic"); n != 1 {
		t.Errorf("with a tag on the first, topic has %d of its own, want 1", n)
	}
	s.Git("checkout", "-q", "--detach", "topic")
	if n := count("topic"); n != 0 {
		t.Errorf("with HEAD detached on it, topic has %d of its own", n)
	}
}

func TestValidBranchName(t *testing.T) {
	r := open(t, gittest.Sample(t).Dir)
	for name, want := range map[string]bool{
		"topic": true, "fix/login": true, "42-fix-login": true,
		"": false, "with space": false, "-dash": false, "a..b": false, "end.lock": false,
	} {
		if got := r.ValidBranchName(name); got != want {
			t.Errorf("%q: valid %v, want %v", name, got, want)
		}
	}
}
