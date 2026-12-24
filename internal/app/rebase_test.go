package app

import (
	"github.com/vulcanshen/catree/internal/oplog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestRebaseOntoABranch(t *testing.T) {
	s := gittest.Sample(t)
	main := s.Git("rev-parse", "main")
	s.Git("checkout", "-q", "-b", "topic", "v1")
	s.Commit("Work on a topic", "topic.txt", "t\n")
	old := s.Commit("More of the topic", "topic.txt", "t\nu\n")
	a, tt := open(t, s)

	menu(t, tt, "main", locales.MenuRebase("topic", "main"))
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("log", "--format=%s", "-3", "topic"); got != "More of the topic\nWork on a topic\nMerge feature" {
		t.Fatalf("topic is now %q", got)
	}
	if got := s.Git("rev-parse", "topic~2"); got != main || current(s) != "topic" {
		t.Errorf("topic~2 is %s, want %s; on %s", got, main, current(s))
	}
	if last := a.ops.Last(); last == nil || last.Kind != "rebase" || last.Label != "topic → main" {
		t.Fatalf("the step recorded: %+v", last)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "topic"); got != old {
		t.Errorf("after undo: topic at %s, want %s", got, old)
	}
}

func TestARebaseStopsAtConflictsAndGoesOn(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	old := s.Commit("And another", "other.txt", "o\n")
	a, tt := open(t, s)

	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	if a.notice != "" || a.doing.Kind != "rebase" || a.conflicts() != 1 {
		t.Fatalf("notice %q, doing %+v, %d conflicts", a.notice, a.doing, a.conflicts())
	}
	wantTexts(t, tt, locales.ProgressRebase(), locales.ProgressRebaseConflicts(1), locales.RebaseContinue())
	if slices.Contains(tt.Texts(), locales.CommitButton()) || a.ops.Last() != nil {
		t.Error("a commit button, or a step, in the middle of a rebase")
	}

	menuOf(t, tt, "README.md", locales.MenuTakeYours())
	click(t, tt, locales.RebaseContinue())
	if a.notice != "" || a.doing.Kind != "" || current(s) != "clash" {
		t.Fatalf("notice %q, doing %+v, on %s", a.notice, a.doing, current(s))
	}
	if got := s.Git("log", "--format=%s", "-3", "clash"); got != "And another\nSay something else\nSay more" {
		t.Errorf("clash is now %q", got)
	}
	// One step for the whole of it.
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "clash"); got != old || a.ops.Last() != nil {
		t.Errorf("after undo: clash at %s, want %s", got, old)
	}
}

// The keys that commit do what the button in the place of the one that
// commits does: in a rebase they go on with it, each commit keeping its
// message, and make no commit of what was being written.
func TestTheKeysThatCommitGoOnWithARebase(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	s.Commit("And another", "other.txt", "o\n")
	a, tt := open(t, s)
	a.message = "A draft"

	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	menuOf(t, tt, "README.md", locales.MenuTakeYours())
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if a.notice != "" || a.commitErr != "" || a.doing.Kind != "" || current(s) != "clash" {
		t.Fatalf("notice %q, error %q, doing %+v, on %s", a.notice, a.commitErr, a.doing, current(s))
	}
	if got := s.Git("log", "--format=%s", "-3", "clash"); got != "And another\nSay something else\nSay more" {
		t.Errorf("clash is now %q", got)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "rebase" {
		t.Errorf("the step recorded: %+v", last)
	}
}

// Typed in the terminal, the keys that commit are the shell's.
func TestTheKeysThatCommitAreTheTerminals(t *testing.T) {
	s := gittest.Sample(t)
	old := s.Git("rev-parse", "main")
	s.Write("README.md", "# Changed\n")
	s.Git("add", "-A")
	a, tt := open(t, s)
	a.message = "Change it"
	a.choose(0)
	tt.Frame()
	if !a.canCommit() {
		t.Fatal(a.cannotCommit())
	}
	a.terminal.focused = true
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if got := s.Git("rev-parse", "main"); got != old {
		t.Error("committed from the terminal")
	}
	a.terminal.focused = false
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if got := s.Git("rev-parse", "main"); got == old {
		t.Error("the keys that commit do not")
	}
}

func TestARebaseIsAborted(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	old := s.Git("rev-parse", "clash")
	a, tt := open(t, s)
	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	click(t, tt, locales.AbortRebase())
	if got := s.Git("rev-parse", "clash"); got != old || current(s) != "clash" || a.doing.Kind != "" {
		t.Errorf("clash at %s, want %s; on %s; doing %+v", got, old, current(s), a.doing)
	}
	_ = gittest.New
}

// A rebase stopped halfway says whose commits it moves and onto what,
// how far it is and what is left, and calls the sides of its conflicts
// by what they are: git has them the other way round from a merge.
func TestARebaseStoppedSaysWhereItIsAndWhoseTheSidesAre(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	s.Commit("And another", "other.txt", "o\n")
	a, tt := open(t, s)

	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	d := a.doing
	if d.Branch != "clash" || d.Onto != "main" || d.Step != 1 || d.Steps != 2 || len(d.Rest) != 1 || d.Rest[0].Subject != "And another" {
		t.Fatalf("doing %+v", d)
	}
	tt.Frame()
	if a.resolve == nil {
		t.Fatal("the file in conflict does not show")
	}
	theirs := short(s.Git("rev-parse", "REBASE_HEAD")) + " (Say something else)"
	wantTexts(t, tt, locales.ConflictBase("main"), locales.ConflictUseBase(), locales.ConflictYours(theirs), locales.ConflictUseYours(), locales.ConflictUseBothBase())
	for _, text := range []string{locales.ConflictOurs(), locales.ConflictUseOurs(), locales.ConflictUseTheirs(), locales.ConflictUseBoth()} {
		if tt.HasText(text) {
			t.Errorf("%q shows in a rebase", text)
		}
	}
	if ours, told := a.sidesTold(a.resolve.blocks[0]); ours != "the branch rebased onto, main" || told != "the commit being moved, "+theirs {
		t.Errorf("a model is told of %q and %q", ours, told)
	}

	click(t, tt, locales.DoingBack())
	tt.Frame()
	wantTexts(t, tt, locales.DoingRebase("clash", "main"), locales.DoingStep(1, 2), "Say something else", locales.DoingRest(1), "And another")

	// The left side is main, whatever the branch rebased has.
	menuOf(t, tt, "README.md", locales.MenuTakeBase())
	if got := s.Git("show", ":README.md"); got != "# Sample, and more" {
		t.Errorf("README.md holds %q", got)
	}
}

// A rebase that could not go on is under way still, and the step it is
// recorded as when it ends is kept: gone on with again, it can be undone.
func TestARebaseThatCouldNotGoOnIsRecordedWhenItEnds(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	a, tt := open(t, s)
	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	menuOf(t, tt, "README.md", locales.MenuTakeYours())

	// Git goes on with nothing while something else holds the index.
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.continueRebase()
	tt.Frame()
	if os.Remove(lock) != nil {
		t.Fatal("the lock is gone")
	}
	a.reload("")
	tt.Frame()
	if a.doing.Kind == "" || a.rebasing == nil {
		t.Fatalf("doing %+v, the step kept %+v, notice %q", a.doing, a.rebasing, a.notice)
	}
	a.continueRebase()
	tt.Frame()
	if a.doing.Kind != "" {
		t.Fatalf("doing %+v still, notice %q", a.doing, a.notice)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "rebase" {
		t.Errorf("the step recorded: %+v", last)
	}
}

// A rebase is a step of the branch it rebased, and of no other: what was
// done elsewhere while it was stopped at conflicts, a commit on another
// branch, a branch or a tag made, is not its to undo.
func TestARebaseUndoneLeavesWhatWasDoneElsewhereMeanwhile(t *testing.T) {
	s, _ := clashing(t)
	s.Git("checkout", "-q", "clash")
	old := s.Git("rev-parse", "clash")
	a, tt := open(t, s)

	menu(t, tt, "main", locales.MenuRebase("clash", "main"))
	if a.doing.Kind != "rebase" {
		t.Fatalf("doing %+v, notice %q", a.doing, a.notice)
	}
	// Elsewhere, as in a terminal, while it is stopped.
	s.Git("branch", "-f", "feature", "main")
	s.Git("branch", "made", "main")
	s.Git("tag", "marked", "main")
	moved := s.Git("rev-parse", "feature")

	menuOf(t, tt, "README.md", locales.MenuTakeYours())
	click(t, tt, locales.RebaseContinue())
	if a.doing.Kind != "" {
		t.Fatalf("doing %+v still, notice %q", a.doing, a.notice)
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "clash"); got != old {
		t.Errorf("undone, the branch rebased is at %s, not %s", got, old)
	}
	if got := s.Git("rev-parse", "feature"); got != moved {
		t.Errorf("the branch moved elsewhere went back to %s", got)
	}
	if got := s.Git("branch", "--list", "made"); !strings.Contains(got, "made") {
		t.Error("the branch made elsewhere is gone")
	}
	if got := s.Git("tag", "--list", "marked"); got != "marked" {
		t.Error("the tag made elsewhere is gone")
	}
	if err := a.ops.Redo(); err != nil {
		t.Errorf("done again: %v", err)
	}
}

// With git set to move the branches on the way as it rebases, they are
// of the step too: undone, they go back with the branch rebased.
func TestARebaseThatMovesTheBranchesOnTheWayIsUndoneWhole(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("config", "rebase.updateRefs", "true")
	base := s.Git("rev-parse", "HEAD")
	s.Git("checkout", "-q", "-b", "part1", "v1")
	s.Commit("Part one", "part1.txt", "1\n")
	one := s.Git("rev-parse", "HEAD")
	s.Git("checkout", "-q", "-b", "part2")
	s.Commit("Part two", "part2.txt", "2\n")
	two := s.Git("rev-parse", "HEAD")
	a, tt := open(t, s)
	a.rebase(base)
	tt.Frame()
	if a.notice != "" || s.Git("rev-parse", "part1") == one {
		t.Fatalf("notice %q, part1 at %s", a.notice, s.Git("rev-parse", "part1"))
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "part2"); got != two {
		t.Errorf("undone, the branch rebased is at %s", got)
	}
	if got := s.Git("rev-parse", "part1"); got != one {
		t.Errorf("undone, the branch on the way is at %s, not %s", got, one)
	}
}

// Of the branches that moved while a rebase ran, those it moved are the
// ones on the way of the branch rebased: one made meanwhile, or one that
// was moved elsewhere, is not.
func TestTheBranchesARebaseMoved(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	s.Git("checkout", "-q", "-b", "part1", "v1")
	s.Commit("Part one", "part1.txt", "1\n")
	s.Git("checkout", "-q", "-b", "part2")
	s.Commit("Part two", "part2.txt", "2\n")
	a, _ := open(t, s)
	before, _ := oplog.Take(a.repo)
	s.Git("config", "rebase.updateRefs", "true")
	s.Git("rebase", "-q", base)
	s.Git("branch", "made-meanwhile", "v1")
	s.Git("tag", "brought")
	s.Git("update-ref", "refs/heads/feature", base)
	after, _ := oplog.Take(a.repo)
	got := a.rebased(before, after)
	slices.Sort(got)
	if want := []string{"refs/heads/part1", "refs/heads/part2"}; !slices.Equal(got, want) {
		t.Errorf("moved by it: %q, want %q", got, want)
	}
}
