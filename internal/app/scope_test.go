package app

import (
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
