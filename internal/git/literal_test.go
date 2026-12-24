package git_test

import (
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
