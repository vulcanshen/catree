package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestMergeABranch(t *testing.T) {
	s := gittest.Sample(t)
	old := s.Git("rev-parse", "main")
	s.Git("checkout", "-q", "-b", "topic", "v1")
	topic := s.Commit("Work on a topic", "topic.txt", "t\n")
	s.Git("checkout", "-q", "main")
	a, tt := open(t, s)

	menu(t, tt, "topic", locales.MenuMerge("topic", "main"))
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("rev-parse", "main^1", "main^2"); got != old+"\n"+topic {
		t.Fatalf("the parents of main are %q", got)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "merge" || last.Label != "topic" {
		t.Fatalf("the step recorded: %+v", last)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != old {
		t.Errorf("after undo: main at %s, want %s", got, old)
	}
}

// clashing is the sample with a branch, clash, that changes README.md as
// main does: merging it stops at a conflict.
func clashing(t *testing.T) (s *gittest.Repo, main string) {
	s = gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "clash", "v1")
	s.Commit("Say something else", "README.md", "# Other\n")
	s.Git("checkout", "-q", "main")
	return s, s.Commit("Say more", "README.md", "# Sample, and more\n")
}

func TestAMergeStopsAtConflictsAndIsConcluded(t *testing.T) {
	s, old := clashing(t)
	a, tt := open(t, s)

	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	if a.notice != "" || a.doing.Kind != "merge" || !a.onWIP() {
		t.Fatalf("notice %q, doing %+v, on the changes %v", a.notice, a.doing, a.onWIP())
	}
	wantTexts(t, tt, locales.ProgressMerge(), locales.ProgressConflicts(1), "README.md")
	// Git's message is offered, and nothing commits with a conflict left.
	if a.message == "" || a.canCommit() {
		t.Fatalf("message %q, can commit %v", a.message, a.canCommit())
	}

	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	wantTexts(t, tt, locales.ProgressResolved())
	click(t, tt, locales.ProgressCommit())
	if got := s.Git("rev-parse", "main^1"); got != old || a.doing.Kind != "" || a.notice != "" {
		t.Fatalf("first parent %s, want %s; doing %+v; notice %q", got, old, a.doing, a.notice)
	}
	if got := s.Git("show", "main:README.md"); got != "# Other" {
		t.Errorf("README.md holds %q", got)
	}
	if tt.HasText(locales.ProgressMerge()) || a.wip {
		t.Error("the merge still shows")
	}

	// Undone, it is as before the merge, which can be done again.
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" || a.wip {
		t.Fatalf("after undo: main at %s, want %s; status %q", got, old, s.Git("status", "--porcelain"))
	}
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	if a.notice != "" || a.doing.Kind != "merge" {
		t.Errorf("merging again: notice %q, doing %+v", a.notice, a.doing)
	}
}

func TestAMergeIsAborted(t *testing.T) {
	s, old := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, locales.AbortMerge())
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" {
		t.Errorf("main at %s, want %s; status %q", got, old, s.Git("status", "--porcelain"))
	}
	if a.doing.Kind != "" || a.wip || a.message != "" {
		t.Errorf("doing %+v, wip %v, message %q", a.doing, a.wip, a.message)
	}
}

// Changes in the way stop a merge before it begins, in plain words.
func TestAMergeRefusedByLocalChanges(t *testing.T) {
	s, _ := clashing(t)
	s.Write("README.md", "# Mine, not committed\n")
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	if a.notice != locales.LocalChangesInTheWay("README.md") || a.doing.Kind != "" {
		t.Errorf("notice %q, doing %+v", a.notice, a.doing)
	}
}

// The branch checked out has nothing to merge into itself.
func TestNoMergeOfTheBranchCheckedOut(t *testing.T) {
	_, tt := open(t, gittest.Sample(t))
	if err := tt.RightClick("main"); err != nil {
		t.Fatal(err)
	}
	for _, item := range tt.Menu() {
		if item == locales.MenuMerge("main", "main") {
			t.Errorf("the menu of main has %q", item)
		}
	}
}

// A merge whose conflicts are resolved waits for its commit: a pull, which
// would be a merge over it, leaves it and what was resolved as they are.
func TestAPullLeavesAMergeThatWaitsForItsCommit(t *testing.T) {
	s := gittest.WithRemote(t)
	ahead(t, s)
	s.Git("fetch", "-q")
	s.Git("checkout", "-q", "-b", "clash", "main")
	s.Commit("Say something else", "README.md", "# Other\n")
	s.Git("checkout", "-q", "main")
	s.Commit("Say more", "README.md", "# Sample, and more\n")
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	wantTexts(t, tt, locales.ProgressResolved())
	staged := s.Git("diff", "--cached", "--stat")

	// The button is off, and says why.
	if got := a.held(); got != locales.OffUnderWay("merge") {
		t.Fatalf("held by %q", got)
	}
	// Asked all the same, each way a pull merges: nothing is given up.
	for _, pull := range []func(){a.pull, a.pullMerge} {
		pull()
		tt.Frame()
		if a.notice != locales.OffUnderWay("merge") || a.doing.Kind != "merge" {
			t.Fatalf("notice %q, doing %+v", a.notice, a.doing)
		}
		if got := s.Git("diff", "--cached", "--stat"); got != staged || s.Git("rev-parse", "-q", "--verify", "MERGE_HEAD") == "" {
			t.Fatalf("staged %q, want %q", got, staged)
		}
	}
	click(t, tt, locales.ProgressCommit())
	if got := s.Git("show", "main:README.md"); got != "# Other" || a.doing.Kind != "" {
		t.Errorf("README.md holds %q, doing %+v", got, a.doing)
	}
}

// A merge stopped halfway is of the repository, not of what the app
// remembers: opened again, it is still told, in the toolbar too, whatever
// was fetched since, and nothing that changes what is checked out begins
// before it is concluded or given up.
func TestAMergeUnderWayIsKeptAndHolds(t *testing.T) {
	s, old := clashing(t)
	s.Git("branch", "other", "v1")
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	wantTexts(t, tt, locales.ResolveButton())
	if tt.HasText(locales.ProgressCommit()) {
		t.Error("offered a commit with a conflict left")
	}

	// Opened again.
	a, tt = open(t, s)
	if a.doing.Kind != "merge" {
		t.Fatalf("opened again: doing %+v", a.doing)
	}
	wantTexts(t, tt, locales.ResolveButton())
	// The file in conflict shows by itself, in place of the graph, with
	// the files beside it and the branches out of the way.
	tt.Frame()
	if a.resolve == nil || a.resolve.path != "README.md" || !a.leftHidden() || !a.onWIP() || a.clashRow != 0 {
		t.Fatalf("resolving %+v, sidebar hidden %v, on the changes %v, row %d", a.resolve, a.leftHidden(), a.onWIP(), a.clashRow)
	}
	wantTexts(t, tt, locales.StagingClashing(1), locales.ConflictSave())
	// Left, it is gone back to with the button of the toolbar, from
	// another screen too.
	click(t, tt, locales.DoingBack())
	tt.Frame()
	// Left, what is told of the merge shows, not the commits: what it
	// brings, and its files, the one in conflict told so.
	wantTexts(t, tt, locales.DoingMerge("clash", "main"), locales.DoingCommits(1), "Say something else", locales.DoingFileClash())
	if tt.HasText("Say more") {
		t.Error("the commits show while the merge is stopped")
	}
	click(t, tt, locales.ReflogButton())
	tt.Frame()
	if a.resolve != nil || a.screen != screenReflog {
		t.Fatalf("left: resolving %+v, screen %q", a.resolve, a.screen)
	}
	click(t, tt, locales.ResolveButton())
	tt.Frame()
	if a.resolve == nil || a.resolve.path != "README.md" || a.screen != "" || !a.onWIP() {
		t.Fatalf("gone back: resolving %+v, screen %q", a.resolve, a.screen)
	}

	// Nothing else begins.
	for name, do := range map[string]func(){
		"checkout":    func() { a.checkout("other") },
		"cherry-pick": func() { a.cherryPick(a.commits[len(a.commits)-1]) },
		"pull":        a.pull,
		"pop":         func() { a.popStash("stash@{0}") },
	} {
		a.notice = ""
		do()
		tt.Frame()
		if a.notice != locales.OffUnderWay("merge") || a.busy {
			t.Errorf("%s: notice %q, busy %v", name, a.notice, a.busy)
		}
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "main" || s.Git("rev-parse", "-q", "--verify", "MERGE_HEAD") == "" {
		t.Fatalf("on %s", got)
	}

	// A fetch is not one of them, and leaves it.
	a.notice = ""
	a.fetch()
	tt.Frame()
	if a.doing.Kind != "merge" {
		t.Fatalf("after a fetch: doing %+v, notice %q", a.doing, a.notice)
	}

	// Resolved, it says so, and the commit that concludes it is offered
	// where it is told.
	a.choose(0)
	a.showDetail()
	tt.Frame()
	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	wantTexts(t, tt, locales.ProgressResolved(), locales.ProgressCommit())
	// Nor do the commits show now: the merge is not concluded yet.
	wantTexts(t, tt, locales.DoingMerge("clash", "main"), locales.DoingFileResolved())
	if tt.HasText("Say more") || tt.HasText(locales.DoingFileClash()) {
		t.Error("resolved, the commits show, or a file is told in conflict")
	}

	// Given up now, it asks first: what was resolved would be lost.
	click(t, tt, locales.AbortMerge())
	tt.Frame()
	wantTexts(t, tt, locales.AbortAskBody())
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	if a.doing.Kind != "merge" || s.Git("rev-parse", "-q", "--verify", "MERGE_HEAD") == "" {
		t.Fatal("canceled, the merge is gone")
	}
	click(t, tt, locales.ProgressCommit())
	tt.Frame()
	wantTexts(t, tt, "Say more") // concluded, the commits again
	if got := s.Git("rev-parse", "main^1"); got != old || a.doing.Kind != "" || tt.HasText(locales.ProgressMerge()) || tt.HasText(locales.ResolveButton()) {
		t.Errorf("first parent %s, want %s; doing %+v", got, old, a.doing)
	}
}

// A cherry-pick or a revert stopped halfway says which commit it stopped
// at under a heading of its own: the one is being applied, the other
// undone.
func TestTheCommitStoppedAtIsSaidAppliedOrReverted(t *testing.T) {
	s, more := clashing(t)
	s.Commit("Say still more", "README.md", "# Sample, and still more\n")
	a, tt := open(t, s)

	a.revert(git.Commit{Hash: more, Subject: "Say more"})
	tt.Frame()
	if a.doing.Kind != "revert" {
		t.Fatalf("notice %q, doing %+v", a.notice, a.doing)
	}
	tt.Frame()
	click(t, tt, locales.DoingBack())
	tt.Frame()
	wantTexts(t, tt, locales.DoingRevert(short(more), "main"), locales.DoingReverted(), "Say more")
	if tt.HasText(locales.DoingCommit()) {
		t.Error("the commit reverted is said to be applied")
	}
	if err := a.repo.Abort(); err != nil {
		t.Fatal(err)
	}

	a, tt = open(t, s)
	clash := s.Git("rev-parse", "clash")
	a.cherryPick(git.Commit{Hash: clash, Subject: "Say something else"})
	tt.Frame()
	if a.doing.Kind != "cherry-pick" {
		t.Fatalf("notice %q, doing %+v", a.notice, a.doing)
	}
	tt.Frame()
	click(t, tt, locales.DoingBack())
	tt.Frame()
	wantTexts(t, tt, locales.DoingPick(short(clash), "main"), locales.DoingCommit(), "Say something else")
	if tt.HasText(locales.DoingReverted()) {
		t.Error("the commit picked is said to be reverted")
	}
}
