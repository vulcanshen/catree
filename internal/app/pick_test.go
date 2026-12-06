package app

import (
	"slices"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestCherryPickAndRevert(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "topic", "v1")
	s.Commit("Work on a topic", "topic.txt", "t\n")
	s.Git("checkout", "-q", "main")
	old := s.Git("rev-parse", "main")
	a, tt := open(t, s)
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	tt.Frame()

	menu(t, tt, "Work on a topic", locales.MenuCherryPick())
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("log", "-1", "--format=%s %P", "main"); got != "Work on a topic "+old {
		t.Fatalf("main is %q", got)
	}
	if got := s.Git("show", "main:topic.txt"); got != "t" {
		t.Errorf("topic.txt on main holds %q", got)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != old {
		t.Fatalf("after undo: main at %s, want %s", got, old)
	}

	menu(t, tt, "Rename the notes", locales.MenuRevert())
	if a.notice != "" {
		t.Fatal(a.notice)
	}
	if got := s.Git("ls-tree", "--name-only", "main"); got != "README.md\nnotes.txt\nparser.go" {
		t.Errorf("after the revert main has %q", got)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "revert" || last.Label != "Rename the notes" {
		t.Errorf("the step recorded: %+v", last)
	}
}

func TestACherryPickStopsAtConflicts(t *testing.T) {
	s, old := clashing(t)
	a, tt := open(t, s)
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	tt.Frame()

	menu(t, tt, "Say something else", locales.MenuCherryPick())
	if a.notice != "" || a.doing.Kind != "cherry-pick" {
		t.Fatalf("notice %q, doing %+v", a.notice, a.doing)
	}
	wantTexts(t, tt, locales.ProgressCherryPick(), locales.ProgressConflicts(1))
	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	click(t, tt, locales.ProgressCommit())
	if got := s.Git("log", "-1", "--format=%s %P", "main"); got != "Say something else "+old {
		t.Errorf("main is %q", got)
	}
	if a.doing.Kind != "" {
		t.Errorf("doing %+v", a.doing)
	}
}

// The commit checked out has the item still, which cannot be chosen:
// there is nothing of it to pick onto itself.
func TestNoCherryPickOfTheCommitCheckedOut(t *testing.T) {
	s := gittest.Sample(t)
	old := s.Git("rev-parse", "main")
	a, tt := open(t, s)
	if err := tt.RightClick("Merge feature"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), locales.MenuCherryPick()) {
		t.Fatalf("the menu has %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.MenuCherryPick()); err == nil {
		tt.Frame()
	}
	if got := s.Git("rev-parse", "main"); got != old || a.ops.Last() != nil {
		t.Errorf("main at %s after choosing it", got)
	}
}

// The row of the uncommitted changes come or gone, the commit chosen is
// the one marked still, and the one a range is chosen from.
func TestTheCommitMarkedStaysAsTheChangesComeAndGo(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	a.choose(2)
	want := a.commits[2].Hash
	check := func(when string) {
		t.Helper()
		if cm := a.commitAt(a.chosen); cm == nil || cm.Hash != want {
			t.Fatalf("%s: %+v is chosen", when, cm)
		}
		if a.first != want || !a.picks.Has(want) || a.picks.Len() != 1 {
			t.Errorf("%s: %s is chosen, a range is from %s, marked %v of %d", when, want, a.first, a.picks.Has(want), a.picks.Len())
		}
	}
	check("before")
	s.Write("README.md", "# Changed\n")
	a.Refresh()
	tt.Frame()
	if !a.wip {
		t.Fatal("a file changed, no row of changes")
	}
	check("changes come")
	s.Git("checkout", "-q", "--", "README.md")
	a.Refresh()
	tt.Frame()
	if a.wip {
		t.Fatal("the file back as it was, the row of changes is there still")
	}
	check("changes gone")
}
