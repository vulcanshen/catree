package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// From the history of a file, a commit is shown in the graph.
func TestACommitOfAHistoryIsShownInTheGraph(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a fourth", "NOTES.txt", "one\ntwo\nthree\nfour\n")
	a, tt := open(t, s)
	click(t, tt, "Add a fourth")
	choose(t, tt, "NOTES.txt", locales.MenuFileHistory())
	if a.history == nil {
		t.Fatal("no history")
	}
	menu(t, tt, "Describe the project", locales.MenuShowInGraph())
	if c := a.commitAt(a.chosen); a.history != nil || c == nil || c.Subject != "Describe the project" {
		t.Errorf("the history is %v, the commit chosen %+v", a.history != nil, c)
	}
	wantTexts(t, tt, "Merge feature")
}

// An identity kept is taken off the list.
func TestAnIdentityIsRemoved(t *testing.T) {
	ownConfig(t, "")
	a, tt := open(t, dirty(t))
	a.OpenSettings()
	a.settingsTab = settingsIdentity
	tt.Frame()
	click(t, tt, locales.IdentityName())
	tt.Type("Ada")
	click(t, tt, locales.IdentityEmail())
	tt.Type("ada@example.com")
	tt.Frame()
	click(t, tt, locales.IdentityAddButton())
	if len(a.Settings.Identities) != 1 {
		t.Fatalf("it kept %+v", a.Settings.Identities)
	}
	click(t, tt, locales.IdentityRemove())
	if len(a.Settings.Identities) != 0 {
		t.Errorf("it keeps %+v still", a.Settings.Identities)
	}
}

// What went wrong, too long for its room, is shown whole once pressed.
func TestWhatWentWrongIsShownWhole(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.notice = "It failed: " + strings.Repeat("and then something else went wrong, ", 30)
	tt.Frame()
	click(t, tt, a.notice)
	if !a.noticeWhole {
		t.Fatal("pressed, it does not show whole")
	}
	wantTexts(t, tt, locales.NoticeTitle())
}

// The next tab and the one before are shown, around the ends.
func TestTheNextTabAndTheOneBefore(t *testing.T) {
	one, two, three := gittest.Sample(t), gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	s.Open(one.Dir)
	s.Open(two.Dir)
	s.Open(three.Dir)
	tt.Frame()
	for _, c := range []struct{ by, want int }{{1, 0}, {1, 1}, {-1, 0}, {-1, 2}} {
		s.Next(c.by)
		tt.Frame()
		if _, active := s.Tabs(); active != c.want {
			t.Fatalf("by %d: the tab shown is %d, want %d", c.by, active, c.want)
		}
	}
}

// A worktree is opened in a tab, and a submodule left at another commit
// is brought to the one recorded.
func TestAWorktreeIsOpenedAndASubmoduleUpdated(t *testing.T) {
	s := gittest.Sample(t)
	side := filepath.Join(t.TempDir(), "aside")
	s.Git("worktree", "add", "-b", "wt", side)
	other := gittest.Sample(t)
	s.Git("-c", "protocol.file.allow=always", "submodule", "add", other.Dir, "vendor/lib")
	s.Git("commit", "-q", "-m", "Add a library")
	recorded := s.Git("-C", "vendor/lib", "rev-parse", "HEAD")
	s.Git("-C", "vendor/lib", "checkout", "-q", "HEAD~1")
	a, tt := open(t, s)
	var opened []string
	a.OpenDir = func(dir string) { opened = append(opened, filepath.Base(dir)) }
	tt.Frame()

	menu(t, tt, "aside", locales.MenuOpenInTab())
	if len(opened) != 1 || opened[0] != "aside" {
		t.Errorf("opened %q", opened)
	}
	wantTexts(t, tt, locales.SubmoduleElsewhere())
	menu(t, tt, "vendor/lib", locales.MenuUpdateSubmodule())
	tt.Frame()
	if got := s.Git("-C", "vendor/lib", "rev-parse", "HEAD"); got != recorded || a.notice != "" {
		t.Errorf("the library is at %s, want %s; notice %q", got, recorded, a.notice)
	}
}
