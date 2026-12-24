package git_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/bundled"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// A push over what the remote has is of the branch checked out alone,
// whatever the configuration would have a push take along.
func TestAForcedPushIsOfTheBranchAlone(t *testing.T) {
	s := gittest.New(t)
	bare := filepath.Join(t.TempDir(), "b.git")
	if err := exec.Command(bundled.Git(), "init", "-q", "--bare", bare).Run(); err != nil {
		t.Fatal(err)
	}
	s.Commit("Start", "a.txt", "a\n")
	s.Git("remote", "add", "origin", bare)
	s.Git("push", "-q", "-u", "origin", "main")
	s.Git("checkout", "-q", "-b", "topic")
	s.Commit("Topic", "t.txt", "t\n")
	s.Git("push", "-q", "-u", "origin", "topic")
	// Somebody adds to main, which is known here, and main here is behind.
	s.Git("checkout", "-q", "main")
	theirs := s.Commit("Theirs", "c.txt", "c\n")
	s.Git("push", "-q")
	s.Git("reset", "-q", "--hard", "HEAD~1")
	s.Git("checkout", "-q", "topic")
	s.Git("commit", "-q", "--amend", "-m", "Topic, again")
	s.Git("config", "push.default", "matching")
	r := open(t, s.Dir)
	if err := r.ForcePush(""); err != nil {
		t.Fatal(err)
	}
	there := s.Git("ls-remote", "origin")
	if !strings.Contains(there, theirs+"\trefs/heads/main") {
		t.Errorf("main of the remote lost what was theirs:\n%s", there)
	}
	if !strings.Contains(there, s.Git("rev-parse", "HEAD")+"\trefs/heads/topic") {
		t.Errorf("the branch was not pushed:\n%s", there)
	}
}

// A side that cannot be written is not a side that deleted the file.
func TestASideThatCannotBeTakenDeletesNothing(t *testing.T) {
	s, _, _ := conflicting(t)
	r := open(t, s.Dir)
	if err := r.Merge("main"); err != git.ErrConflicts {
		t.Fatalf("the merge says %v", err)
	}
	// A filter that fails, as one that cannot fetch what it stands for.
	s.Write(".git/info/attributes", "file.txt filter=x\n")
	s.Git("config", "filter.x.smudge", "false")
	s.Git("config", "filter.x.clean", "cat")
	s.Git("config", "filter.x.required", "true")
	if err := r.TakeSide("file.txt", true); err == nil {
		t.Error("taking the side says nothing")
	}
	if got := s.Git("status", "--porcelain"); !strings.Contains(got, "UU file.txt") {
		t.Errorf("the file is no longer in conflict: %q", got)
	}
}

// A commit reworded that came to nothing leaves the one before it with
// the message it had.
func TestRewordingACommitThatComesToNothing(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	was := s.Git("log", "-1", "--format=%s", base)
	one := s.Commit("One", "file.txt", "1\n")
	two := s.Commit("Two", "file.txt", "1\n2\n")
	r := open(t, s.Dir)
	todos := []git.Todo{{Action: git.Drop, Hash: one}, {Action: git.Reword, Hash: two, Message: "Two, said again"}}
	if err := r.Rework(base, todos); err != git.ErrConflicts {
		t.Fatalf("the rework says %v", err)
	}
	if err := r.TakeSide("file.txt", false); err != nil {
		t.Fatal(err)
	}
	if err := r.ContinueRebase(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("log", "-1", "--format=%s"); got != was {
		t.Errorf("the commit before says %q, and said %q", got, was)
	}
}

// What git is asked for a message is the message, whatever it is set to
// show of who signed.
func TestNoSignatureShownWithWhatIsRead(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("config", "log.showSignature", "true")
	r := open(t, s.Dir)
	if got, _ := r.Git("config", "--get", "log.showSignature"); got != "false" {
		t.Errorf("signatures are shown: %q", got)
	}
}

// All taken out of the index, the files in conflict stay so: they are
// not staged, and taken out they would be resolved to nothing.
func TestUnstageAllLeavesTheFilesInConflict(t *testing.T) {
	s, _, _ := conflicting(t)
	r := open(t, s.Dir)
	if err := r.Merge("main"); err != git.ErrConflicts {
		t.Fatalf("the merge says %v", err)
	}
	s.Write("two.txt", "changed\n")
	s.Git("add", "two.txt")
	if err := r.UnstageAll(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("status", "--porcelain"); got != "UU file.txt\n M two.txt" {
		t.Errorf("after all was unstaged: %q", got)
	}
}

// A branch that follows one of another name is not forced over that
// one: what the other has is not this branch's to replace.
func TestAForcedPushIsNotOverABranchOfAnotherName(t *testing.T) {
	s := gittest.New(t)
	bare := filepath.Join(t.TempDir(), "b.git")
	if err := exec.Command(bundled.Git(), "init", "-q", "--bare", bare).Run(); err != nil {
		t.Fatal(err)
	}
	s.Commit("Start", "a.txt", "a\n")
	s.Git("remote", "add", "origin", bare)
	s.Git("push", "-q", "-u", "origin", "main")
	theirs := s.Commit("Theirs", "c.txt", "c\n")
	s.Git("push", "-q")
	s.Git("checkout", "-q", "-b", "feature", "HEAD~1")
	s.Git("branch", "-q", "--set-upstream-to=origin/main")
	s.Commit("Mine", "m.txt", "m\n")
	r := open(t, s.Dir)
	r.ForcePush("")
	if there := s.Git("ls-remote", "origin", "refs/heads/main"); !strings.Contains(there, theirs) {
		t.Errorf("main of the remote is now %q", there)
	}
	// Nor when a push is set to go to what the branch follows, and the
	// one refused was to a branch of its own name: that one is forced.
	s.Git("push", "-q", "origin", "HEAD~1:refs/heads/feature")
	s.Git("fetch", "-q")
	s.Git("config", "push.default", "upstream")
	if err := r.ForcePush("feature"); err != nil {
		t.Fatal(err)
	}
	there := s.Git("ls-remote", "origin")
	if !strings.Contains(there, theirs+"\trefs/heads/main") || !strings.Contains(there, s.Git("rev-parse", "HEAD")+"\trefs/heads/feature") {
		t.Errorf("forced to its own name, the remote has:\n%s", there)
	}
}

// Nor is half of a file that the other side renamed left staged: its
// old name deleted, and the new one not known.
func TestUnstageAllWithAFileTheOtherSideRenamed(t *testing.T) {
	s, _, _ := conflicting(t)
	s.Git("checkout", "-q", "main")
	s.Git("mv", "other.txt", "renamed.txt")
	s.Git("commit", "-q", "-m", "Renamed")
	s.Git("checkout", "-q", "topic")
	r := open(t, s.Dir)
	if err := r.Merge("main"); err != git.ErrConflicts {
		t.Fatalf("the merge says %v", err)
	}
	if err := r.UnstageAll(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("diff", "--cached", "--name-only", "--no-renames", "--diff-filter=u"); got != "" {
		t.Errorf("still staged: %q", got)
	}
}
