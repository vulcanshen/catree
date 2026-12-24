package git_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// What a request to merge changes is told from where it left its base as
// the remote has it now: the base as it was fetched last may be behind
// that, and what others merged since would be told as its own.
func TestPullFilesAreSinceTheBaseOfTheRemote(t *testing.T) {
	s := gittest.WithRemote(t)
	remote := s.Git("remote", "get-url", "origin")
	// A repository that knows the remote as it is now, and one that was
	// never told of it.
	behind, never := gittest.New(t), gittest.New(t)
	behind.Git("remote", "add", "origin", remote)
	behind.Git("fetch", "-q", "origin")
	never.Git("remote", "add", "origin", remote)

	// Someone else's commit on main, then a request that leaves from it.
	s.Commit("Someone else's", "theirs.txt", "theirs\n")
	left := s.Git("rev-parse", "HEAD")
	s.Git("push", "-q", "origin", "main")
	s.Git("checkout", "-q", "-b", "request")
	head := s.Commit("The request", "mine.txt", "mine\n")
	s.Git("push", "-q", "origin", "request:refs/pull/1/head")
	// Here its commit is known, and main of the remote as it was before.
	s.Git("update-ref", "refs/remotes/origin/main", left+"^")

	for name, dir := range map[string]string{"with the commit": s.Dir, "behind": behind.Dir, "never fetched": never.Dir} {
		from, files, err := open(t, dir).PullFiles("refs/pull/1/head", head, "main")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if from != left || len(files) != 1 || files[0] != (git.FileChange{Status: 'A', Path: "mine.txt"}) {
			t.Errorf("%s: since %s, not %s, it changes %+v", name, from, left, files)
		}
	}
}

func TestWhetherAFetchBringsBranches(t *testing.T) {
	for spec, want := range map[string]bool{
		"+refs/heads/*:refs/remotes/origin/*": false,
		"+refs/heads/*:refs/heads/*":          true,
		"+refs/*:refs/*":                      true,
		"refs/heads/main:refs/heads/main":     true,
		"+refs/tags/*:refs/tags/*":            false,
		"refs/heads/main":                     false,
	} {
		s := gittest.Sample(t)
		r, err := git.Open(s.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if r.FetchBringsBranches() {
			t.Error("with no remote, it is said to")
		}
		s.Git("config", "remote.origin.url", "elsewhere")
		s.Git("config", "remote.origin.fetch", spec)
		if got := r.FetchBringsBranches(); got != want {
			t.Errorf("%s: %v, want %v", spec, got, want)
		}
	}
}
