package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// ahead leaves a commit on the remote's main that the repository has
// not fetched, and returns its hash.
func ahead(t *testing.T, s *gittest.Repo) string {
	t.Helper()
	old := s.Git("rev-parse", "main")
	s.Git("branch", "-q", "-u", "origin/main", "main")
	hash := s.Commit("Fix it elsewhere", "elsewhere.txt", "e\n")
	s.Git("push", "-q", "origin", "main")
	s.Git("reset", "-q", "--hard", old)
	s.Git("update-ref", "refs/remotes/origin/main", old)
	return hash
}

func TestFetchThenPull(t *testing.T) {
	s := gittest.WithRemote(t)
	old := s.Git("rev-parse", "main")
	made := ahead(t, s)
	a, tt := open(t, s)
	if tt.HasText("Fix it elsewhere") {
		t.Fatal("the commit shows before it is fetched")
	}

	click(t, tt, locales.FetchButton())
	wantTexts(t, tt, "Fix it elsewhere")
	if got := s.Git("rev-parse", "main"); got != old || a.notice != "" || a.ops.Last() != nil {
		t.Fatalf("after the fetch: main at %s, notice %q, step %+v", got, a.notice, a.ops.Last())
	}

	wantTexts(t, tt, "↓1") // main, in the sidebar
	click(t, tt, locales.PullButton())
	if tt.HasText("↓1") {
		t.Error("still behind after the pull")
	}
	if got := s.Git("rev-parse", "main"); got != made || a.notice != "" {
		t.Fatalf("after the pull: main at %s, want %s; notice %q", got, made, a.notice)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "pull" || last.Label != "main" {
		t.Fatalf("the step recorded: %+v", last)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != old {
		t.Errorf("after undo: main at %s, want %s", got, old)
	}
}

// With commits on both sides, a pull merges the upstream in.
func TestPullMergesWhenBothSidesHaveCommits(t *testing.T) {
	s := gittest.WithRemote(t)
	theirs := ahead(t, s)
	mine := s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)
	click(t, tt, locales.PullButton())
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("rev-parse", "main^1", "main^2"); got != mine+"\n"+theirs {
		t.Errorf("the parents of main are %q", got)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != mine {
		t.Errorf("after undo: main at %s, want %s", got, mine)
	}
}

func TestPush(t *testing.T) {
	s := gittest.WithRemote(t)
	made := s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)

	// main has no upstream yet: it goes to origin, which becomes it.
	click(t, tt, locales.PushButton())
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("ls-remote", "origin", "refs/heads/main"); got[:40] != made {
		t.Errorf("the remote has %q, want %s", got, made)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "main@{upstream}"); got != "origin/main" {
		t.Errorf("upstream %q", got)
	}
	if a.ops.Last() != nil {
		t.Errorf("a push is a step: %+v", a.ops.Last())
	}

	// With one, a push sends what is new.
	next := s.Commit("More", "more.txt", "m\n")
	a.Refresh()
	tt.Frame()
	click(t, tt, locales.PushButton())
	if got := s.Git("ls-remote", "origin", "refs/heads/main"); got[:40] != next || a.notice != "" {
		t.Errorf("the remote has %q, want %s; notice %q", got, next, a.notice)
	}
}

func TestPushWithoutARemote(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	click(t, tt, locales.PushButton())
	if a.notice != locales.SyncNoRemote() {
		t.Errorf("notice %q", a.notice)
	}
	wantTexts(t, tt, locales.SyncNoRemote())
}

func TestPullWithoutAnUpstream(t *testing.T) {
	a, tt := open(t, gittest.WithRemote(t))
	click(t, tt, locales.PullButton())
	if a.notice != locales.SyncNoUpstream() {
		t.Errorf("notice %q", a.notice)
	}
}
