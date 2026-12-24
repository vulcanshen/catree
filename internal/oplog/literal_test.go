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

// Nor is a file git does not know thrown away where the commit has a
// file for its directory, or a directory for the file.
func TestAHardResetOverAFileNotKnownInTheWay(t *testing.T) {
	s := gittest.Sample(t)
	had := s.Commit("With them", "d", "a file\n")
	s.Git("rm", "-q", "d")
	s.Git("commit", "-q", "-m", "Without")
	f := open(t, s)
	s.Write("d/precious", "PRECIOUS\n")
	if err := f.log.HardReset("with", had); err == nil {
		t.Error("the reset over a directory with a file not known says nothing")
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "d", "precious")); string(data) != "PRECIOUS\n" {
		t.Errorf("the file has %q", data)
	}
	os.RemoveAll(filepath.Join(s.Dir, "d"))

	had = s.Commit("With a directory", "e/f", "in it\n")
	s.Git("rm", "-q", "-r", "e")
	s.Git("commit", "-q", "-m", "Without")
	s.Write("e", "PRECIOUS\n")
	if err := f.log.HardReset("with", had); err == nil {
		t.Error("the reset over a file not known where a directory comes says nothing")
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "e")); string(data) != "PRECIOUS\n" {
		t.Errorf("the file has %q", data)
	}
	os.Remove(filepath.Join(s.Dir, "e"))

	// A file known under a name written otherwise is the same file,
	// where the disk tells no capital from a small letter.
	s.Commit("Named", "Guide.md", "one\n")
	now := s.Git("rev-parse", "HEAD")
	s.Git("mv", "Guide.md", "tmp.md")
	s.Git("mv", "tmp.md", "GUIDE.md")
	s.Git("commit", "-q", "-m", "Capitals")
	if err := f.log.HardReset("named", now); err != nil {
		t.Errorf("the reset to a name written otherwise: %v", err)
	}
}

// What is in the directory of a repository within, which the commit has
// as such, is not in the way: a reset leaves it as it is.
func TestAHardResetToACommitWithARepositoryWithin(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	s.Git("update-index", "--add", "--cacheinfo", "160000,"+base+",sub")
	s.Git("commit", "-q", "-m", "A repository within")
	with := s.Git("rev-parse", "HEAD")
	s.Git("reset", "-q", "--hard", base)
	s.Write("sub/f", "left there\n")
	f := open(t, s)
	if err := f.log.HardReset("with", with); err != nil {
		t.Errorf("the reset: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "sub", "f")); string(data) != "left there\n" {
		t.Errorf("the file there has %q", data)
	}
}

// A discard git refuses, as while another git runs, throws nothing
// away, and is not a step to undo: one that could not be undone would
// hold those before it.
func TestADiscardRefusedThrowsNothingAway(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "changed\n")
	s.Write("new.txt", "new\n")
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err := f.log.Discard("discard", []string{"new.txt", "README.md"})
	os.Remove(lock)
	if err == nil {
		t.Fatal("discarded while the index was held")
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "new.txt")); string(data) != "new\n" {
		t.Errorf("the file git does not know has %q", data)
	}
	if step := f.log.Last(); step != nil {
		t.Errorf("a step is left to undo: %+v", step)
	}
	if err := f.log.Discard("discard", []string{"new.txt", "README.md"}); err != nil || s.Git("status", "--porcelain") != "" {
		t.Errorf("discarded again: %v, %q", err, s.Git("status", "--porcelain"))
	}
}
