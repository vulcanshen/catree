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

func TestACherryPickWithConflictsIsGivenUp(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "clash", "v1")
	s.Commit("Say something else", "README.md", "# Other\n")
	s.Git("checkout", "-q", "main")
	old := s.Commit("Say more", "README.md", "# Sample, and more\n")
	a, tt := open(t, s)

	menu(t, tt, "Say something else", locales.MenuCherryPick())
	if a.notice != locales.PickConflicts() {
		t.Errorf("notice %q", a.notice)
	}
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" {
		t.Errorf("main at %s, want %s; status %q", got, old, s.Git("status", "--porcelain"))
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
