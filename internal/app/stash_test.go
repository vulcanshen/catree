package app

import (
	"testing"

	"github.com/vulcanshen/catree/locales"
)

const dirtyStatus = "M NOTES.txt\n?? new.txt"

func TestStashAndPop(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.StashButton())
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
