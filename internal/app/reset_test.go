package app

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The sample with two commits more on main, each adding a file.
func twoMore(t *testing.T) (s *gittest.Repo, base, top string) {
	s = gittest.Sample(t)
	base = s.Git("rev-parse", "main")
	s.Commit("Add a", "a.txt", "a\n")
	return s, base, s.Commit("Add b", "b.txt", "b\n")
}

func TestResetSoftMixedAndHard(t *testing.T) {
	for _, c := range []struct {
		item, status string
	}{
		{locales.MenuResetSoft(), "A  a.txt\nA  b.txt"},
		{locales.MenuResetMixed(), "?? a.txt\n?? b.txt"},
		{locales.MenuResetHard(), ""},
	} {
		s, base, top := twoMore(t)
		a, tt := open(t, s)
		if err := tt.RightClick("Merge feature"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.MenuReset("main"), c.item); err != nil {
			t.Fatalf("%s: %v; the menu has %q", c.item, err, tt.Menu())
		}
		tt.Frame()
		if got := s.Git("rev-parse", "main"); got != base || a.notice != "" {
			t.Fatalf("%s: main at %s, want %s; notice %q", c.item, got, base, a.notice)
		}
		if got := s.Git("status", "--porcelain"); got != c.status {
			t.Errorf("%s: status %q, want %q", c.item, got, c.status)
		}
		// Undone, all is as before the reset.
		click(t, tt, locales.UndoButton())
		if got := s.Git("rev-parse", "main"); got != top || s.Git("status", "--porcelain") != "" {
			t.Errorf("%s, undone: main at %s, want %s; status %q", c.item, got, top, s.Git("status", "--porcelain"))
		}
		// And done again, as after it.
		click(t, tt, locales.RedoButton())
		if got := s.Git("status", "--porcelain"); got != c.status || s.Git("rev-parse", "main") != base {
			t.Errorf("%s, redone: status %q, want %q", c.item, got, c.status)
		}
	}
}

func TestAHardResetOverChangesAsksFirst(t *testing.T) {
	s, base, top := twoMore(t)
	s.Write("README.md", "# Not committed\n")
	s.Write("NOTES.txt", "Staged\n")
	s.Git("add", "NOTES.txt")
	a, tt := open(t, s)
	if err := tt.RightClick("Merge feature"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuReset("main"), locales.MenuResetHard()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.resetting.open || s.Git("rev-parse", "main") != top {
		t.Fatal("reset without asking")
	}
	click(t, tt, locales.ResetAskConfirm())
	if got := s.Git("rev-parse", "main"); got != base || s.Git("status", "--porcelain") != "" {
		t.Errorf("main at %s, want %s; status %q", got, base, s.Git("status", "--porcelain"))
	}
	// The commit that keeps the changes is no part of the graph.
	for _, text := range tt.Texts() {
		if strings.Contains(text, "WIP on") || strings.Contains(text, "index on") {
			t.Errorf("the graph shows %q", text)
		}
	}

	// Undone, the changes are back with the branch, staged as they were.
	const status = "M  NOTES.txt\n M README.md"
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != top || a.notice != "" {
		t.Fatalf("undone: main at %s, want %s; notice %q", got, top, a.notice)
	}
	if got := s.Git("status", "--porcelain"); got != status || !strings.Contains(s.Git("diff"), "+# Not committed") {
		t.Errorf("undone: status %q, diff %q", got, s.Git("diff"))
	}
	// Done again they are thrown away again, and undone, back again.
	click(t, tt, locales.RedoButton())
	if got := s.Git("rev-parse", "main"); got != base || s.Git("status", "--porcelain") != "" {
		t.Errorf("redone: main at %s; status %q", got, s.Git("status", "--porcelain"))
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("status", "--porcelain"); got != status || s.Git("rev-parse", "main") != top {
		t.Errorf("undone again: status %q", got)
	}
	if got := s.Git("stash", "list"); got != "" {
		t.Errorf("stashes: %q", got)
	}
}

// Changes made after the reset are in the way of those it threw away,
// which undo then keeps as a stash, and says so.
func TestUndoAHardResetOverNewChanges(t *testing.T) {
	s, _, top := twoMore(t)
	s.Write("README.md", "# Not committed\n")
	a, tt := open(t, s)
	if err := tt.RightClick("Merge feature"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuReset("main"), locales.MenuResetHard()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, locales.ResetAskConfirm())
	s.Write("NOTES.txt", "Written since\n")
	a.Refresh()
	tt.Frame()
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "main"); got != top || a.notice != locales.UndoStashed() {
		t.Fatalf("undone: main at %s, want %s; notice %q", got, top, a.notice)
	}
	if got := s.Git("status", "--porcelain"); got != "M NOTES.txt" { // not staged: Git trims what it returns
		t.Errorf("status %q", got)
	}
	if got := s.Git("stash", "list"); !strings.Contains(got, "Catree") {
		t.Errorf("stashes: %q", got)
	}
	if got := s.Git("show", "stash@{0}:README.md"); got != "# Not committed" {
		t.Errorf("the stash has %q", got)
	}
}
