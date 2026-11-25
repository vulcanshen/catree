package git_test

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

func TestRework(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	one := s.Commit("One", "one.txt", "1\n")
	two := s.Commit("Two\n\nIts body.", "two.txt", "2\n")
	three := s.Commit("Three", "three.txt", "3\n")
	four := s.Commit("Four", "four.txt", "4\n")
	s.Write("loose.txt", "not committed\n")
	r := open(t, s.Dir)

	// Four goes first, Three is joined to Two, whose message changes,
	// and One is left out.
	err := r.Rework(base, []git.Todo{
		{Action: git.Keep, Hash: four},
		{Action: git.Drop, Hash: one},
		{Action: git.Reword, Hash: two, Message: "Two, again\n\nIts body."},
		{Action: git.Fixup, Hash: three},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Git("log", "--format=%s", base+"..HEAD"); got != "Two, again\nFour" {
		t.Errorf("the commits are %q", got)
	}
	if got := s.Git("log", "-1", "--format=%b"); got != "Its body." {
		t.Errorf("the body is %q", got)
	}
	if got := strings.Fields(s.Git("ls-tree", "--name-only", "HEAD")); len(got) == 0 ||
		strings.Contains(strings.Join(got, " "), "one.txt") || !strings.Contains(strings.Join(got, " "), "three.txt") {
		t.Errorf("the files are %q", got)
	}
	// What was not committed is still there.
	if got := s.Git("status", "--porcelain"); got != "?? loose.txt" {
		t.Errorf("status %q", got)
	}
	if r.Body(s.Git("rev-parse", "HEAD")) != "Its body." {
		t.Errorf("Body gives %q", r.Body("HEAD"))
	}

	// Both messages of commits made one.
	head := s.Git("rev-parse", "HEAD")
	if err := r.Rework(base, []git.Todo{{Action: git.Keep, Hash: s.Git("rev-parse", "HEAD^")}, {Action: git.Squash, Hash: head}}); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("log", "-1", "--format=%B"); !strings.Contains(got, "Four") || !strings.Contains(got, "Two, again") {
		t.Errorf("the message of the two is %q", got)
	}
	if got := s.Git("rev-list", "--count", base+"..HEAD"); got != "1" {
		t.Errorf("%s commits left", got)
	}
}

func TestReworkStopsAtConflicts(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	one := s.Commit("One", "file.txt", "1\n")
	two := s.Commit("Two", "file.txt", "1\n2\n")
	r := open(t, s.Dir)
	// Two without One has nothing to change.
	if err := r.Rework(base, []git.Todo{{Action: git.Drop, Hash: one}, {Action: git.Keep, Hash: two}}); err != git.ErrConflicts {
		t.Fatalf("the rework says %v", err)
	}
	if r.Progress().Kind != "rebase" {
		t.Errorf("under way: %+v", r.Progress())
	}
	if err := r.Abort(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != two {
		t.Errorf("after giving it up HEAD is %s", got)
	}
}
