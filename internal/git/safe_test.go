package git_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
	if err := r.ForcePush(); err != nil {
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
