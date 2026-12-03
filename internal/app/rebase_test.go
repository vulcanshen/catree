package app

import (
	"slices"
	"testing"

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

	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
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
