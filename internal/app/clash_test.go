package app

import (
	"testing"

	"github.com/vulcanshen/catree/locales"
)

// A conflict resolved with the side of the branch checked out, line by
// line and for the whole file.
func TestAConflictIsResolvedWithOnesOwnSide(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictUseOurs())
	click(t, tt, locales.ConflictSave())
	if a.resolve != nil || a.commitErr != "" {
		t.Fatalf("still resolving; error %q", a.commitErr)
	}
	if got := read(t, s, "README.md"); got != "# Sample, and more\n" {
		t.Errorf("README.md holds %q", got)
	}
	wantTexts(t, tt, locales.ProgressResolved())

	s, _ = clashing(t)
	a, tt = open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	menuOf(t, tt, "README.md", locales.MenuTakeOurs())
	if got := read(t, s, "README.md"); got != "# Sample, and more\n" || s.Git("diff", "--name-only", "--diff-filter=U") != "" || a.notice != "" {
		t.Errorf("README.md holds %q; in conflict %q; notice %q", got, s.Git("diff", "--name-only", "--diff-filter=U"), a.notice)
	}
}

// A merge given up once something of it was resolved asks first, and is
// given up when that is confirmed.
func TestAMergeWithSomethingResolvedIsAbortedOnceConfirmed(t *testing.T) {
	s, old := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	click(t, tt, locales.AbortMerge())
	if !a.aborting || a.doing.Kind != "merge" {
		t.Fatalf("asking %v, doing %+v", a.aborting, a.doing)
	}
	click(t, tt, locales.AbortAskConfirm())
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" || a.doing.Kind != "" {
		t.Errorf("main at %s, want %s; status %q; doing %+v", got, old, s.Git("status", "--porcelain"), a.doing)
	}
}

// A cherry-pick and a revert stopped at conflicts are given up, and a
// revert resolved is concluded.
func TestACherryPickAndARevertStoppedAreAbortedOrConcluded(t *testing.T) {
	s, old := clashing(t)
	a, tt := open(t, s)
	a.setAll(true)
	tt.Frame()
	menu(t, tt, "Say something else", locales.MenuCherryPick())
	click(t, tt, locales.AbortCherryPick())
	if got := s.Git("rev-parse", "main"); got != old || s.Git("status", "--porcelain") != "" || a.doing.Kind != "" {
		t.Errorf("after the cherry-pick given up: main at %s; status %q; doing %+v", got, s.Git("status", "--porcelain"), a.doing)
	}

	s, _ = clashing(t)
	top := s.Commit("Say still more", "README.md", "# Sample, and still more\n")
	a, tt = open(t, s)
	menu(t, tt, "Say more", locales.MenuRevert())
	if a.doing.Kind != "revert" {
		t.Fatalf("notice %q, doing %+v", a.notice, a.doing)
	}
	wantTexts(t, tt, locales.ProgressRevert(), locales.ProgressConflicts(1))
	click(t, tt, locales.AbortRevert())
	if got := s.Git("rev-parse", "main"); got != top || s.Git("status", "--porcelain") != "" || a.doing.Kind != "" {
		t.Fatalf("after the revert given up: main at %s; status %q; doing %+v", got, s.Git("status", "--porcelain"), a.doing)
	}

	menu(t, tt, "Say more", locales.MenuRevert())
	menuOf(t, tt, "README.md", locales.MenuTakeTheirs())
	click(t, tt, locales.ProgressCommit())
	if got := s.Git("log", "-1", "--format=%P", "main"); got != top || a.doing.Kind != "" || a.notice != "" {
		t.Errorf("after the revert concluded: the parent is %s, want %s; doing %+v; notice %q", got, top, a.doing, a.notice)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("status %q", got)
	}
}
