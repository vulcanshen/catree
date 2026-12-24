package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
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

// With commits on both sides, a pull asks how to bring them together,
// and merges the upstream in when told to.
func TestPullMergesWhenBothSidesHaveCommits(t *testing.T) {
	s := gittest.WithRemote(t)
	theirs := ahead(t, s)
	mine := s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)
	click(t, tt, locales.PullButton())
	tt.Frame()
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	wantTexts(t, tt, locales.PullAskTitle("main"), locales.PullAskBody(), "Fix it elsewhere")
	if got := s.Git("rev-parse", "main"); got != mine || a.ops.Last() != nil {
		t.Fatalf("before the answer: main at %s, step %+v", got, a.ops.Last())
	}
	click(t, tt, locales.PullAskMerge())
	tt.Frame()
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

// Or rebases the branch onto it: its commits come after the remote's.
func TestPullRebasesWhenBothSidesHaveCommits(t *testing.T) {
	s := gittest.WithRemote(t)
	theirs := ahead(t, s)
	mine := s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)
	click(t, tt, locales.PullButton())
	tt.Frame()
	click(t, tt, locales.PullAskRebase())
	tt.Frame()
	if a.notice != "" || a.diverged {
		t.Fatalf("notice %q, still asking %v", a.notice, a.diverged)
	}
	if got := s.Git("rev-parse", "main^"); got != theirs {
		t.Errorf("the parent of main is %s, want the remote's %s", got, theirs)
	}
	if got := s.Git("log", "-1", "--format=%s %p", "main"); !strings.HasPrefix(got, "Mine ") || strings.Count(got, " ") != 1 {
		t.Errorf("main is %q", got)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != mine {
		t.Errorf("after undo: main at %s, want %s", got, mine)
	}

	// Taken back, the two sides are apart again, and the pull asks again.
	click(t, tt, locales.PullButton())
	tt.Frame()
	if !a.diverged {
		t.Fatal("not asked the second time")
	}
	a.diverged = false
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

func TestForcePushAfterAnAmend(t *testing.T) {
	s := gittest.WithRemote(t)
	s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)
	click(t, tt, locales.PushButton())
	if !a.pushed() {
		t.Fatal("the commit pushed is not said to be")
	}

	// Amending it is warned of.
	s.Write("more.txt", "more\n")
	a.Refresh()
	tt.Frame()
	a.amend = true
	click(t, tt, locales.WipTitle())
	tt.Frame()
	wantTexts(t, tt, locales.AmendPushed())
	a.amend = false

	// Changed, the remote refuses it: the push over it is asked for.
	s.Git("commit", "-q", "--amend", "-m", "Mine, again")
	amended := s.Git("rev-parse", "HEAD")
	a.Refresh()
	tt.Frame()
	if a.pushed() {
		t.Error("the commit amended is said to be pushed")
	}
	click(t, tt, locales.PushButton())
	tt.Frame()
	if !a.forcing || a.notice != "" {
		t.Fatalf("after the push refused: asking %v, notice %q", a.forcing, a.notice)
	}
	wantTexts(t, tt, locales.ForceAskTitle("main"), locales.ForceAskBehind(1))
	click(t, tt, locales.ForceAskConfirm())
	tt.Frame()
	if got := s.Git("ls-remote", "origin", "refs/heads/main"); got[:40] != amended || a.notice != "" {
		t.Errorf("the remote has %q, want %s; notice %q", got, amended, a.notice)
	}
}

// What talks to a remote says how far git is while it does, and no more
// once it is done.
func TestAFetchSaysHowFarItIs(t *testing.T) {
	s := gittest.WithRemote(t)
	ahead(t, s)
	a, tt := open(t, s)
	// Nothing is under way: what git says is not shown.
	a.repo.Told("Receiving objects:  10% (1/10)")
	tt.Frame()
	if a.progress != "" {
		t.Errorf("idle, it shows %q", a.progress)
	}
	a.working = locales.Fetching()
	a.repo.Told("Receiving objects:  50% (5/10)")
	tt.Frame()
	wantTexts(t, tt, locales.Fetching(), "Receiving objects:  50% (5/10)")
	a.working, a.progress = "", ""

	click(t, tt, locales.FetchButton())
	tt.Frame()
	if a.working != "" || a.progress != "" || a.notice != "" {
		t.Errorf("done: working %q, progress %q, notice %q", a.working, a.progress, a.notice)
	}
	wantTexts(t, tt, "Fix it elsewhere")
}

func TestPullAndPushABranchNotCheckedOut(t *testing.T) {
	s := gittest.WithRemote(t)
	s.Git("push", "-q", "-u", "origin", "feature")
	tip := s.Git("rev-parse", "feature")
	s.Git("update-ref", "refs/heads/feature", "feature~1")
	a, tt := open(t, s)

	// Pulled, it is where the remote has it; main stays checked out.
	choose(t, tt, "feature", locales.MenuPull("feature"))
	if got := s.Git("rev-parse", "feature"); got != tip || a.notice != "" {
		t.Fatalf("feature at %s, want %s; notice %q", got, tip, a.notice)
	}
	if got := s.Git("symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Errorf("checked out %s", got)
	}

	// Pushed, the remote has what it has.
	s.Git("checkout", "-q", "feature")
	made := s.Commit("On feature", "f.txt", "f")
	s.Git("checkout", "-q", "main")
	a.Load()
	tt.Frame()
	choose(t, tt, "feature", locales.MenuPush("feature"))
	if got := s.Git("ls-remote", "origin", "refs/heads/feature"); got[:40] != made || a.notice != "" {
		t.Errorf("the remote has %q, want %s; notice %q", got, made, a.notice)
	}

	// With commits on both sides neither goes through, and each says why.
	s.Git("update-ref", "refs/heads/feature", s.Git("commit-tree", "-m", "Other", "-p", tip, tip+"^{tree}"))
	a.Load()
	tt.Frame()
	choose(t, tt, "feature", locales.MenuPull("feature"))
	if a.notice != locales.SyncBranchDiverged() {
		t.Errorf("pull: notice %q", a.notice)
	}
	choose(t, tt, "feature", locales.MenuPush("feature"))
	if a.notice != locales.SyncBranchRejected() {
		t.Errorf("push: notice %q", a.notice)
	}
}

// A branch that follows one of another name is not pushed by git before
// it is told where: the name of the remote's branch is asked, its own
// offered, and it follows from then on the one it went to.
func TestPushOfABranchThatFollowsAnotherName(t *testing.T) {
	for _, to := range []string{"mine", "theirs", "third"} {
		s := gittest.WithRemote(t)
		s.Git("push", "-q", "origin", "main:refs/heads/theirs")
		s.Git("fetch", "-q")
		s.Git("checkout", "-q", "-b", "mine", "--track", "origin/theirs")
		made := s.Commit("Mine", "mine.txt", "m\n")
		a, tt := open(t, s)

		click(t, tt, locales.PushButton())
		tt.Frame()
		if a.notice != "" {
			t.Fatal(a.notice)
		}
		wantTexts(t, tt, locales.PushAskTitle("mine"), locales.PushAskBody("mine", "origin/theirs", "origin"))
		if a.pushAsk.name != "mine" {
			t.Fatalf("the name offered is %q", a.pushAsk.name)
		}
		if got := s.Git("ls-remote", "origin"); strings.Contains(got, made) {
			t.Fatalf("pushed before the answer: %q", got)
		}
		a.pushAsk.name = to
		tt.Frame()
		click(t, tt, locales.PushAskConfirm("origin"))
		tt.Frame()
		if a.notice != "" || a.pushAsk.open {
			t.Fatalf("notice %q, still asking %v", a.notice, a.pushAsk.open)
		}
		if got := s.Git("ls-remote", "origin", "refs/heads/"+to); !strings.HasPrefix(got, made) {
			t.Errorf("the remote's %s has %q, want %s", to, got, made)
		}
		if got := s.Git("rev-parse", "--abbrev-ref", "mine@{upstream}"); got != "origin/"+to {
			t.Errorf("mine follows %q, want origin/%s", got, to)
		}
		// Following one of its own name, it is pushed without a question.
		if to == "mine" {
			next := s.Commit("More", "more.txt", "m\n")
			a.Refresh()
			tt.Frame()
			click(t, tt, locales.PushButton())
			tt.Frame()
			if got := s.Git("ls-remote", "origin", "refs/heads/mine"); !strings.HasPrefix(got, next) || a.pushAsk.open {
				t.Errorf("the remote's mine has %q, want %s; asking %v", got, next, a.pushAsk.open)
			}
		}
	}
}

// A fetch that fails is told where it is seen until one succeeds: on the
// button that fetches, which says why and is pressed to try again, and
// beside the remote it did not reach, whose branches may be old.
func TestAFetchThatFailsIsTold(t *testing.T) {
	s := gittest.WithRemote(t)
	url := s.Git("remote", "get-url", "origin")
	a, tt := open(t, s)
	if a.fetchFailed || a.unfetched("origin") {
		t.Fatal("told before any fetch")
	}
	s.Git("remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	click(t, tt, locales.FetchButton())
	tt.Frame()
	if !a.fetchFailed || a.fetchErr == "" || !a.unfetched("origin") {
		t.Fatalf("failed %v, why %q", a.fetchFailed, a.fetchErr)
	}
	wantTexts(t, tt, locales.TabFetchFailed(a.fetchErr)) // beside the remote

	// Among several, git names those it could not reach.
	a.fetchEnded(errors.New("git fetch: error: could not fetch other"))
	if a.unfetched("origin") || !a.unfetched("other") {
		t.Errorf("failed for %q", a.fetchOf)
	}

	s.Git("remote", "set-url", "origin", url)
	click(t, tt, locales.FetchButton())
	tt.Frame()
	if a.fetchFailed || tt.HasText(locales.TabFetchFailed(a.fetchErr)) {
		t.Errorf("still told: failed %v", a.fetchFailed)
	}
}

// Asked for while something else runs, a fetch, a pull or a push is not
// begun, and the toolbar does not say it is: what runs does not take
// back what it did not say, and it would be said for good.
func TestNothingIsSaidOfWhatIsNotBegun(t *testing.T) {
	s := gittest.WithRemote(t)
	s.Git("branch", "-q", "-u", "origin/main", "main")
	a, tt := open(t, s)
	feature := a.refs[slices.IndexFunc(a.refs, func(ref git.Ref) bool { return ref.Name == "feature" })]
	for name, ask := range map[string]func(){
		"fetch": a.fetch, "pull": a.pull, "merging what is pulled": a.pullMerge, "push": a.push, "push over": a.forcePush,
		"pull of a branch": func() { a.pullBranch(feature) }, "push of a branch": func() { a.pushBranch(feature) },
	} {
		a.busy, a.fetchFailed = true, true
		ask()
		a.busy = false // as what ran leaves it
		tt.Frame()
		if a.working != "" || a.workingOn != "" {
			t.Errorf("a %s not begun says %q, of %q", name, a.working, a.workingOn)
		}
		if !a.fetchFailed {
			t.Errorf("a %s not begun takes back that the last fetch failed", name)
		}
		a.working, a.workingOn = "", ""
	}
}

// A push refused to a branch of the remote that is not the one followed
// asks to push over it with what that branch has, not with what the one
// followed has: the commits of somebody else there are said, and not
// taken for commits of this branch made anew.
func TestPushingOverAnotherBranchSaysWhatItHas(t *testing.T) {
	s := gittest.WithRemote(t)
	// A branch of that name is on the remote already, with a commit of
	// somebody else, fetched.
	s.Git("checkout", "-q", "-b", "theirs", "v1")
	s.Commit("Somebody else's", "theirs.txt", "t\n")
	s.Git("push", "-q", "origin", "theirs:mine")
	s.Git("checkout", "-q", "main")
	s.Git("branch", "-q", "-D", "theirs")
	s.Git("fetch", "-q", "origin")
	s.Git("checkout", "-q", "-b", "mine", "--track", "origin/main")
	s.Commit("Mine", "mine.txt", "m\n")
	a, tt := open(t, s)
	a.pushAsk = pushAsk{true, "mine", "origin", "origin/main", "mine"}
	tt.Frame()
	click(t, tt, locales.PushAskConfirm("origin"))
	tt.Frame()
	if !a.forcing {
		t.Fatalf("not asked to push over it: notice %q", a.notice)
	}
	wantTexts(t, tt, locales.ForceAskBehind(1))
}
