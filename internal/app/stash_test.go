package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"

	"github.com/vulcanshen/catree/locales"
)

const dirtyStatus = "M NOTES.txt\n?? new.txt"

func TestStashAndPop(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.StashButton())
	click(t, tt, locales.StashDo())
	if got := s.Git("status", "--porcelain"); got != "" || a.wip || a.notice != "" {
		t.Fatalf("after the stash: status %q, notice %q", got, a.notice)
	}
	wantTexts(t, tt, locales.SidebarStashes(), "stash@{0}")

	click(t, tt, locales.PopButton())
	if got := s.Git("status", "--porcelain"); got != dirtyStatus || !a.wip || a.notice != "" {
		t.Fatalf("after the pop: status %q, notice %q", got, a.notice)
	}
	if tt.HasText("stash@{0}") || s.Git("stash", "list") != "" {
		t.Error("the stash is still there")
	}
}

func TestApplyAndDropAStash(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.StashButton())
	click(t, tt, locales.StashDo())

	menu(t, tt, "stash@{0}", locales.MenuStashApply())
	if got := s.Git("status", "--porcelain"); got != dirtyStatus || s.Git("stash", "list") == "" {
		t.Fatalf("after applying: status %q, stashes %q; notice %q", got, s.Git("stash", "list"), a.notice)
	}

	// Deleting asks first: nothing brings a stash back.
	menu(t, tt, "stash@{0}", locales.MenuStashDrop())
	if !a.dropping.open || s.Git("stash", "list") == "" {
		t.Fatal("deleted without asking")
	}
	click(t, tt, locales.DeleteAskConfirm())
	if s.Git("stash", "list") != "" || tt.HasText("stash@{0}") {
		t.Error("the stash is still there")
	}
}

// A stash that conflicts with what was committed since is applied with
// the conflicts to resolve, and kept.
func TestPopAStashThatConflicts(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("README.md", "# Stashed\n")
	a, tt := open(t, s)
	click(t, tt, locales.StashButton())
	click(t, tt, locales.StashDo())
	s.Commit("Say more", "README.md", "# Sample, and more\n")
	a.Refresh()
	tt.Frame()

	click(t, tt, locales.PopButton())
	if a.notice != "" || a.conflicts() != 1 || s.Git("stash", "list") == "" {
		t.Fatalf("notice %q, %d conflicts, stashes %q", a.notice, a.conflicts(), s.Git("stash", "list"))
	}
	wantTexts(t, tt, locales.ProgressLoose(), locales.ProgressLooseConflicts(1))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictUseTheirs())
	click(t, tt, locales.ConflictSave())
	if got, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(got) != "# Stashed\n" {
		t.Errorf("README.md holds %q", got)
	}
	if tt.HasText(locales.ProgressLoose()) {
		t.Error("still says there are conflicts")
	}
}
