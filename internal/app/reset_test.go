package app

import (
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
}
