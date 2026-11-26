package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// drag presses the pointer where text shows and moves it by so much, in
// steps, before letting go.
func drag(t *testing.T, tt *ui.Tester, text string, dx, dy float32) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("nothing shows %q among %q", text, tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	tt.Frame()
	const steps = 8
	for i := 1; i <= steps; i++ {
		tt.Move(x+dx*float32(i)/steps, y+dy*float32(i)/steps)
		tt.Frame()
	}
	tt.Release(x+dx, y+dy)
	tt.Frame()
	tt.Frame()
}

func TestDragATabAlongTheBar(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	for _, r := range []*gittest.Repo{one, two} {
		if err := s.Open(r.Dir); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	tt.Frame()
	first := filepath.Base(one.Dir)
	r, _ := tt.Find(first)

	// Past the middle of the second, the first takes its place; it is
	// still the one shown.
	shown := s.tabs[s.active]
	drag(t, tt, first, r.W+60, 0)
	if tabs, active := s.Tabs(); tabs[1].Dir() != s.tabs[1].Dir() || filepath.Base(tabs[1].Dir()) != first {
		t.Fatalf("after the drag the tabs are %s, %s", tabs[0].Dir(), tabs[1].Dir())
	} else if tabs[active] != shown && filepath.Base(tabs[active].Dir()) != first {
		t.Errorf("tab %d is shown", active)
	}
	// And back, the name under the pointer all the way: it never leaps
	// when the two change places.
	at, _ := tt.Find(first)
	x, y := at.X+at.W/2, at.Y+at.H/2
	tt.Press(x, y)
	tt.Frame()
	for dx := float32(4); dx <= r.W+60; dx += 4 {
		tt.Move(x-dx, y)
		tt.Frame()
		now, _ := tt.Find(first)
		if off := now.X + now.W/2 - (x - dx); off > 6 || off < -6 {
			t.Fatalf("dragged by %v, the name is %v from the pointer", dx, off)
		}
	}
	tt.Release(x-(r.W+60), y)
	tt.Frame()
	tt.Frame()
	if tabs, _ := s.Tabs(); filepath.Base(tabs[0].Dir()) != first {
		t.Errorf("after the drag back the first tab is %s", tabs[0].Dir())
	}
}

func TestATabPressedIsTheOneShown(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	s.Open(one.Dir)
	s.Open(two.Dir)
	tt.Frame()
	tt.Frame()
	first := filepath.Base(one.Dir)
	r, _ := tt.Find(first)
	// Its button to close it, pressed, does not show it.
	x, ok := tt.Find(locales.TabClose(first))
	if !ok {
		t.Fatal("the first tab has no button to close it")
	}
	tt.Press(x.X+x.W/2, x.Y+x.H/2)
	tt.Frame()
	tt.Frame()
	if _, active := s.Tabs(); active != 1 {
		t.Fatalf("pressing the button to close the first tab shows tab %d", active)
	}
	tt.Move(x.X+x.W/2, x.Y-200)
	tt.Release(x.X+x.W/2, x.Y-200)
	tt.Frame()
	// Its name, pressed and not yet let go, does.
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
	if _, active := s.Tabs(); active != 0 {
		t.Errorf("with the first tab pressed, tab %d is shown", active)
	}
	tt.Release(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
}

func TestDragACommitOfARework(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	s.Commit("Three", "three.txt", "3\n")
	a, tt := open(t, s)
	choose(t, tt, "One", locales.MenuRework())
	tt.Frame()
	d := &a.reworking
	// The grip of the first row, down past the second.
	drag(t, tt, locales.ReworkDrag(), 0, 40)
	if d.rows[0].Subject != "Two" || d.rows[1].Subject != "Three" {
		t.Fatalf("after the drag the rows are %q, %q, %q", d.rows[0].Subject, d.rows[1].Subject, d.rows[2].Subject)
	}
}

func TestResolveAConflictByTyping(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	r := a.resolve
	if !r.typing[0] || !strings.Contains(r.typed[0], "# Sample, and more") || !strings.Contains(r.typed[0], "# Other") {
		t.Fatalf("typing %v, from %q", r.typing[0], r.typed[0])
	}
	wantTexts(t, tt, locales.ConflictTyped(), locales.ConflictProgress(1, 1))
	r.typed[0] = "# Sample and other"
	tt.Frame()
	click(t, tt, locales.ConflictSave())
	tt.Frame()
	if got := read(t, s, "README.md"); got != "# Sample and other\n" {
		t.Errorf("the file has %q", got)
	}
	if got := s.Git("diff", "--name-only", "--diff-filter=U"); got != "" {
		t.Errorf("still in conflict: %q", got)
	}
}

func TestTheHistoryOfAFileWithChangesNotCommitted(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	choose(t, tt, "NOTES.txt", locales.MenuFileHistory())
	tt.Frame()
	h := a.history
	if h == nil || len(h.revs) != 3 || h.revs[0].Hash != "" {
		t.Fatalf("the history is %+v", h)
	}
	// It comes first, with what it changes; the commits are counted alone.
	wantTexts(t, tt, locales.BlameUncommitted(), locales.HistoryCount(2), locales.DiffWorkFile(), "Rename the notes")
	if a.diff == nil {
		t.Fatal("no diff of what is not committed")
	}
	if added, deleted := a.diff.Stats(); added != 1 || deleted != 0 {
		t.Errorf("it adds %d and deletes %d lines", added, deleted)
	}
	click(t, tt, "Rename the notes")
	tt.Frame()
	if a.open == nil || a.open.after != locales.DiffAtCommit(h.revs[1].Hash[:7]) {
		t.Errorf("the commit shows %+v", a.open)
	}
}
