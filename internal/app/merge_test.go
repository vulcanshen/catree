package app

import (
	"testing"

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

func TestAMergeWithConflictsIsGivenUp(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "clash", "v1")
	s.Commit("Say something else", "README.md", "# Other\n")
	s.Git("checkout", "-q", "main")
	old := s.Commit("Say more", "README.md", "# Sample, and more\n")
	a, tt := open(t, s)

	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	if a.notice != locales.MergeConflicts() {
		t.Errorf("notice %q", a.notice)
	}
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" {
		t.Errorf("main at %s, want %s; status %q", got, old, s.Git("status", "--porcelain"))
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
