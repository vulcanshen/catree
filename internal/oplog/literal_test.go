package oplog_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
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

// A discard git gives up halfway threw away what it reached: it is a
// step still, with the copies it took, and undone it puts back what was
// thrown away, beside what was never reached.
func TestADiscardGivenUpHalfwayIsUndone(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a directory nothing can be written in")
	}
	s := gittest.Sample(t)
	s.Write("held/a.txt", "one\n")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "a file held")
	f := open(t, s)
	s.Write("README.md", "changed\n")
	s.Write("held/a.txt", "two\n")
	held := filepath.Join(s.Dir, "held")
	os.Chmod(held, 0o555)
	err := f.log.Discard("discard", []string{"README.md", "held/a.txt"})
	os.Chmod(held, 0o755)
	if err == nil {
		t.Fatal("discarded where nothing can be written")
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) == "changed\n" {
		t.Skip("git threw nothing away")
	}
	if f.log.Last() == nil {
		t.Fatal("what was thrown away is no step to undo")
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"README.md": "changed\n", "held/a.txt": "two\n"} {
		if data, _ := os.ReadFile(filepath.Join(s.Dir, name)); string(data) != want {
			t.Errorf("%s has %q", name, data)
		}
	}
}

// A discard refused leaves what was undone to be done again.
func TestADiscardRefusedLeavesWhatWasUndone(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "first\n")
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	s.Write("new.txt", "new\n")
	s.Git("add", "new.txt")
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	os.WriteFile(lock, nil, 0o644)
	err := f.log.Discard("discard", []string{"new.txt"})
	os.Remove(lock)
	if err == nil {
		t.Skip("discarded while the index was held")
	}
	s.Git("rm", "-q", "--cached", "new.txt")
	os.Remove(filepath.Join(s.Dir, "new.txt"))
	if f.log.Next() == nil {
		t.Fatal("nothing left to do again")
	}
	if err := f.log.Redo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("done again, it leaves %q", got)
	}
}

// A discard done again that git gives up halfway is done, as the first
// time: undone, it puts back what it threw away.
func TestADiscardDoneAgainHalfwayIsUndone(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a directory nothing can be written in")
	}
	s := gittest.Sample(t)
	s.Write("held/a.txt", "one\n")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "a file held")
	f := open(t, s)
	s.Write("README.md", "changed\n")
	s.Write("held/a.txt", "two\n")
	if err := f.log.Discard("discard", []string{"README.md", "held/a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	held := filepath.Join(s.Dir, "held")
	os.Chmod(held, 0o555)
	err := f.log.Redo()
	os.Chmod(held, 0o755)
	if err == nil {
		t.Fatal("done again where nothing can be written")
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) == "changed\n" {
		t.Skip("git threw nothing away")
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"README.md": "changed\n", "held/a.txt": "two\n"} {
		if data, _ := os.ReadFile(filepath.Join(s.Dir, name)); string(data) != want {
			t.Errorf("%s has %q", name, data)
		}
	}
}

// A file git took away before it failed to write it, or gone since, is
// put back by the undo of its discard: there is nothing there to lose.
func TestADiscardIsUndoneOverAFileGone(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "changed\n")
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(s.Dir, "README.md"))
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) != "changed\n" {
		t.Errorf("it has %q", data)
	}
}

// A link put where a file was discarded is something there, wherever it
// leads: the discard is not undone over it.
func TestADiscardIsNotUndoneOverALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a right there")
	}
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "changed\n")
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, "README.md")
	os.Remove(path)
	if err := os.Symlink("nowhere", path); err != nil {
		t.Skip(err)
	}
	if err := f.log.Undo(); err == nil {
		t.Error("undone over a link")
	}
	if to, err := os.Readlink(path); err != nil || to != "nowhere" {
		t.Errorf("the link is %q, %v", to, err)
	}
}

// So with a file git did not know: a link put where it was is not
// taken away for it to come back.
func TestADiscardOfAFileUnknownIsNotUndoneOverALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a right there")
	}
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("new.txt", "new\n")
	if err := f.log.Discard("discard", []string{"new.txt"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, "new.txt")
	if err := os.Symlink("nowhere", path); err != nil {
		t.Skip(err)
	}
	if err := f.log.Undo(); err == nil {
		t.Error("undone over a link")
	}
	if to, err := os.Readlink(path); err != nil || to != "nowhere" {
		t.Errorf("the link is %q, %v", to, err)
	}
}

// A part of a file that cannot be thrown away, as of one that cannot be
// written, is no step, and leaves what was undone to be done again.
func TestAPartNotThrownAwayIsNoStep(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a file nothing can be written in")
	}
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "first\n")
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, "README.md")
	os.Chmod(path, 0o444)
	err := f.log.DiscardText("discard", "README.md", "a part\n")
	os.Chmod(path, 0o644)
	if err == nil {
		t.Skip("written in a file that cannot be")
	}
	if f.log.Last() != nil || f.log.Next() == nil {
		t.Fatalf("last %+v, next %+v", f.log.Last(), f.log.Next())
	}
	if err := f.log.Redo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("done again, it leaves %q", got)
	}
}

// A copy left short by a disk that was full is not taken for the copy:
// it is written again, or the undo would put back the short one.
func TestACopyLeftShortIsWrittenAgain(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "the whole of my work\n")
	sum := sha256.Sum256([]byte("the whole of my work\n"))
	dir := filepath.Join(s.Dir, ".catree", "backup")
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, hex.EncodeToString(sum[:])), []byte("the wh"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) != "the whole of my work\n" {
		t.Errorf("put back, it has %q", data)
	}
}

// A copy as long as it should be that holds something else is not the
// copy either.
func TestACopyThatHoldsSomethingElseIsWrittenAgain(t *testing.T) {
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "the whole of my work\n")
	sum := sha256.Sum256([]byte("the whole of my work\n"))
	dir := filepath.Join(s.Dir, ".catree", "backup")
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, hex.EncodeToString(sum[:])), make([]byte, len("the whole of my work\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Discard("discard", []string{"README.md"}); err != nil {
		t.Fatal(err)
	}
	if err := f.log.Undo(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(data) != "the whole of my work\n" {
		t.Errorf("put back, it has %q", data)
	}
}

// The part of a file that is kept is written in the file itself: what
// else has the file under another name sees it too.
func TestAPartIsKeptInTheFileItself(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a right there")
	}
	s := gittest.Sample(t)
	f := open(t, s)
	s.Write("README.md", "one\ntwo\n")
	other := filepath.Join(t.TempDir(), "other")
	if err := os.Link(filepath.Join(s.Dir, "README.md"), other); err != nil {
		t.Skip(err)
	}
	if err := f.log.DiscardText("discard", "README.md", "one\n"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(other); string(data) != "one\n" {
		t.Errorf("under its other name it has %q", data)
	}
}
