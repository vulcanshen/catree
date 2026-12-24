package oplog_test

import (
	"os"
	"path/filepath"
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

// A file git does not know is not thrown away by a reset to a commit
// that has one of its name: nothing would bring it back.
func TestAHardResetOverAFileNotKnown(t *testing.T) {
	s := gittest.Sample(t)
	had := s.Commit("With it", "cfg", "tracked\n")
	s.Git("rm", "-q", "cfg")
	s.Git("commit", "-q", "-m", "Without it")
	f := open(t, s)
	s.Write("cfg", "PRECIOUS\n")
	head := s.Git("rev-parse", "HEAD")
	if err := f.log.HardReset("with", had); err == nil {
		t.Error("the reset says nothing")
	}
	if got := s.Git("rev-parse", "HEAD"); got != head {
		t.Errorf("the branch moved to %s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "cfg")); string(data) != "PRECIOUS\n" {
		t.Errorf("the file has %q", data)
	}
}
