package oplog_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

// One file discarded is that file alone, whatever its name would stand
// for as a pattern.
func TestDiscardAFileNamedLikeAPattern(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("p/[id].txt", "one\n")
	s.Write("p/d.txt", "one\n")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "two files")
	f := open(t, s)
	s.Write("p/[id].txt", "two\n")
	s.Write("p/d.txt", "two\n")
	if err := f.log.Discard("discard", []string{"p/[id].txt"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "M p/d.txt" {
		t.Errorf("after the discard of one: %q", got)
	}
}
