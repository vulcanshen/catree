package app

import (
	"slices"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// laneOf returns the lane of the commit with a subject.
func laneOf(t *testing.T, a *App, subject string) int32 {
	t.Helper()
	for i, c := range a.commits {
		if c.Subject == subject {
			return a.graph.Lane(i + a.offset())
		}
	}
	t.Fatalf("no commit %q", subject)
	return -1
}

func wantLanes(t *testing.T, a *App, what string, lanes map[string]int32) {
	t.Helper()
	for subject, want := range lanes {
		if got := laneOf(t, a, subject); got != want {
			t.Errorf("%s: %q is in lane %d, want %d", what, subject, got, want)
		}
	}
}

func TestTheLineOnTheLeft(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	wantTexts(t, tt, locales.GraphCurrent(), locales.GraphAll())

	// Current, with nothing chosen: the branch checked out, main.
	mainFirst := map[string]int32{
		"Merge feature": 0, "Rename the notes": 0, "Describe the project": 0, "Start": 0,
		"Add the parser": 1,
	}
	wantLanes(t, a, "with main checked out", mainFirst)

	// A branch chosen in the sidebar has the first lane, down through
	// the commits it shares with main; main is beside it.
	click(t, tt, "feature")
	wantLanes(t, a, "with feature chosen", map[string]int32{
		"Add the parser": 0, "Describe the project": 0, "Start": 0,
		"Merge feature": 1, "Rename the notes": 1,
	})
	// Its commit is selected still, in its new lane.
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Add the parser" {
		t.Errorf("row %d chosen", a.chosen)
	}

	// All: main, whatever is chosen.
	click(t, tt, locales.GraphAll())
	wantLanes(t, a, "all", mainFirst)
	click(t, tt, "v1") // a tag chosen changes nothing there
	wantLanes(t, a, "all, with a tag chosen", mainFirst)

	// Back to Current: the tag last chosen, whose line is main's from
	// its commit down.
	click(t, tt, locales.GraphCurrent())
	wantLanes(t, a, "with the tag chosen", map[string]int32{"Describe the project": 0, "Start": 0})
}

func TestUncommittedChangesAreOnTheLineOfHEAD(t *testing.T) {
	s := dirty(t)
	a, _ := open(t, s)
	if a.graph.Lane(0) != 0 || laneOf(t, a, "Merge feature") != 0 || laneOf(t, a, "Start") != 0 {
		t.Errorf("the changes are in lane %d, HEAD in lane %d", a.graph.Lane(0), laneOf(t, a, "Merge feature"))
	}
}

// Checked out elsewhere, the graph follows: the line of the new HEAD.
func TestTheLineFollowsACheckout(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	onLabel(t, tt, "Add the parser", locales.MenuCheckout("feature"))
	if err := tt.ChooseMenuItem(locales.MenuCheckout("feature")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	wantLanes(t, a, "after checking feature out", map[string]int32{
		"Add the parser": 0, "Describe the project": 0, "Merge feature": 1,
	})
}

// The graph leaves out the line of a ref when asked to, in the menu of
// the ref, or shows it without the others; the sidebar says which, and
// undoes it, and the bar over the graph has them all shown again.
func TestRefsHiddenAndShownAlone(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "aside", "feature")
	s.Commit("Go aside", "aside.txt", "a")
	s.Git("checkout", "-q", "main")
	a, tt := open(t, s)
	has := func(subject string) bool {
		for _, cm := range a.commits {
			if cm.Subject == subject {
				return true
			}
		}
		return false
	}
	if !has("Go aside") || tt.HasText(locales.GraphShowAll()) {
		t.Fatal("every branch shows at first, and nothing says otherwise")
	}
	menu(t, tt, "aside", locales.MenuHide())
	tt.Frame()
	if has("Go aside") || !has("Add the parser") || !a.hidden["refs/heads/aside"] {
		t.Errorf("hidden: its own commits alone are left out: %v", a.hidden)
	}
	wantTexts(t, tt, locales.GraphHidden(1), locales.GraphShowAll(), locales.SideHidden())
	// Its menu shows it again, as the word beside it does.
	tt.RightClick("aside")
	if items := tt.Menu(); !slices.Contains(items, locales.MenuUnhide()) || slices.Contains(items, locales.MenuHide()) {
		t.Errorf("the menu of one hidden: %q", items)
	}
	tt.CloseMenu()
	tt.Frame()
	click(t, tt, locales.SideHidden())
	tt.Frame()
	if !has("Go aside") || len(a.hidden) != 0 || tt.HasText(locales.GraphShowAll()) {
		t.Errorf("shown again: %v", a.hidden)
	}

	// Alone, with the branch checked out: the others are left out, their
	// labels too.
	menu(t, tt, "aside", locales.MenuSolo())
	tt.Frame()
	if !has("Go aside") || !has("Merge feature") || !a.solo["refs/heads/aside"] {
		t.Errorf("alone, with HEAD: %v", a.solo)
	}
	for _, refs := range a.refsAt {
		for _, ref := range refs {
			if ref.Name != "aside" && !ref.Head {
				t.Errorf("the label of %s shows", ref.Name)
			}
		}
	}
	wantTexts(t, tt, locales.GraphSolo(1), locales.SideSolo())
	click(t, tt, locales.GraphShowAll())
	tt.Frame()
	if len(a.solo) != 0 || len(a.refsAt) < 3 || tt.HasText(locales.SideSolo()) {
		t.Errorf("all shown again: %v", a.solo)
	}
}

// What the graph hides, and what it shows alone, is remembered from one
// time the repository is open to the next; a branch deleted since is
// forgotten, and the graph shows what is left.
func TestHiddenRefsAreKept(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "aside", "feature")
	s.Commit("Go aside", "aside.txt", "a")
	s.Git("checkout", "-q", "main")
	a, tt := open(t, s)
	has := func(a *App, subject string) bool {
		for _, cm := range a.commits {
			if cm.Subject == subject {
				return true
			}
		}
		return false
	}
	menu(t, tt, "aside", locales.MenuHide())
	tt.Frame()

	again := New(a.repo)
	again.Load()
	if !again.hidden["refs/heads/aside"] || has(again, "Go aside") || !has(again, "Merge feature") {
		t.Fatalf("opened again: hidden %v", again.hidden)
	}
	again.showEvery()
	again = New(a.repo)
	again.Load()
	if len(again.hidden) != 0 || !has(again, "Go aside") {
		t.Errorf("after showing all: hidden %v", again.hidden)
	}

	// Shown alone, then deleted elsewhere: the graph has the others again.
	for _, ref := range again.refs {
		if ref.Name == "aside" {
			again.alone(ref, true)
		}
	}
	if !again.solo["refs/heads/aside"] {
		t.Fatalf("alone: %v", again.solo)
	}
	s.Git("branch", "-q", "-D", "aside")
	again = New(a.repo)
	again.Load()
	if again.err != nil || len(again.solo) != 0 || !has(again, "Add the parser") || len(again.refsAt) < 3 {
		t.Errorf("its branch gone: %v, alone %v", again.err, again.solo)
	}
	if now := New(a.repo); len(now.solo) != 0 {
		t.Errorf("still kept: %v", now.solo)
	}
}
