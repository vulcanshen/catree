package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestCheckoutARemoteBranch(t *testing.T) {
	s := gittest.WithRemote(t)
	a, tt := open(t, s)
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	tt.Frame()
	wantTexts(t, tt, locales.SidebarRemotes(), "origin/main", "origin/feature", "origin/topic/remote-only", "Only on the remote")

	// No local branch yet: one is made, tracking the remote's.
	menu(t, tt, "origin/topic/remote-only", locales.MenuCheckout("origin/topic/remote-only"))
	if current(s) != "topic/remote-only" || a.notice != "" {
		t.Fatalf("on %s, notice %q", current(s), a.notice)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/topic/remote-only" {
		t.Errorf("upstream %s", got)
	}
	click(t, tt, locales.UndoButton())
	if current(s) != "main" || branches(s) != "feature main" {
		t.Errorf("after undo: on %s, branches %q", current(s), branches(s))
	}
	if got, _ := a.repo.Git("config", "--get-regexp", `^branch\.topic`); got != "" {
		t.Errorf("configuration left after undo: %q", got)
	}

	// A double click does the same; with a local branch, it is that one.
	click(t, tt, "origin/feature")
	click(t, tt, "origin/feature")
	if current(s) != "feature" {
		t.Errorf("on %s after a double click", current(s))
	}
}

func TestCreateAndDeleteTags(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)

	menu(t, tt, "Start", locales.MenuCreateTag())
	wantTexts(t, tt, locales.TagCreateTitle())
	tt.Type("v1") // taken
	click(t, tt, locales.BranchCreate())
	wantTexts(t, tt, locales.TagNameTaken())
	a.dialog.name = "bad name"
	click(t, tt, locales.BranchCreate())
	wantTexts(t, tt, locales.TagNameInvalid())
	a.dialog.name = "v0"
	click(t, tt, locales.BranchCreate())
	if s.Git("tag") != "v0\nv1" || s.Git("cat-file", "-t", "v0") != "commit" {
		t.Fatalf("tags %q", s.Git("tag"))
	}
	// The commit tagged stays selected, and shows its tag.
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Start" {
		t.Errorf("row %d chosen", a.chosen)
	}
	wantTexts(t, tt, "v0")

	// With a message, an annotated one.
	menu(t, tt, "Merge feature", locales.MenuCreateTag())
	tt.Type("v2")
	a.dialog.message = "The second release"
	click(t, tt, locales.BranchCreate())
	if s.Git("cat-file", "-t", "v2") != "tag" {
		t.Error("v2 is not annotated")
	}

	// Deleted from the sidebar, and brought back, annotated still.
	menu(t, tt, "v2", locales.MenuDelete("v2"))
	if s.Git("tag") != "v0\nv1" {
		t.Fatalf("tags %q after deleting", s.Git("tag"))
	}
	click(t, tt, locales.UndoButton())
	if s.Git("tag") != "v0\nv1\nv2" || s.Git("cat-file", "-t", "v2") != "tag" {
		t.Errorf("tags %q after undo", s.Git("tag"))
	}
}

func TestCopySHA(t *testing.T) {
	s := gittest.Sample(t)
	_, tt := open(t, s)
	menu(t, tt, "Describe the project", locales.MenuCopySHA())
	if got, want := tt.Clipboard(), s.Git("rev-parse", "v1"); got != want {
		t.Errorf("the clipboard has %q, want %q", got, want)
	}
}
