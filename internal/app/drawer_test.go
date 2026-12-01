package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The right panel goes away where the screen has nothing to show in it,
// as the commits compared, which then have all the room; it is back with
// the graph. On its way it keeps its width, and is cut by the edge.
func TestTheRightPanelLeavesTheComparison(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	click(t, tt, "Start")
	tt.Frame()
	wantTexts(t, tt, locales.DetailDate())
	graph, _ := tt.Find("Merge feature")
	width := a.widths["right"]
	if width <= 0 {
		t.Fatal("the width of the right panel is not known")
	}

	a.compareAdd(s.Git("rev-parse", "HEAD"))
	a.compareAdd(s.Git("rev-parse", "HEAD~1"))
	a.show(screenCompare)
	tt.Frame()
	// Halfway: it shows still, narrower, what it holds as wide as it was.
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(locales.DetailDate()) {
		t.Error("halfway, the right panel is gone already")
	}
	if a.widths["right"] != width {
		t.Errorf("halfway, it is laid out %v wide, after %v", a.widths["right"], width)
	}
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if tt.HasText(locales.DetailDate()) {
		t.Error("the right panel shows beside the commits compared")
	}
	wantTexts(t, tt, locales.CompareTitle())

	// A file of the comparison looked at, it stays away.
	// The graph again: it is back, where it was.
	a.show(screenCompare)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.DetailDate())
	if back, _ := tt.Find("Merge feature"); back != graph {
		t.Errorf("the graph is at %+v, after %+v", back, graph)
	}
	if a.widths["right"] != width {
		t.Errorf("back, it is %v wide, after %v", a.widths["right"], width)
	}

	// It is of the screen that shows: the reflog says to choose an entry,
	// whatever the graph has chosen, and shows the commit of the one
	// chosen; the requests say to choose one, and not that commit; and
	// the graph shows again the commit chosen in it.
	a.show(screenReflog)
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.RightReflog())
	if tt.HasText(locales.DetailDate()) {
		t.Error("the reflog shows the commit chosen in the graph")
	}
	a.lookAt(s.Git("rev-parse", "HEAD~1"))
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.DetailDate(), "Rename the notes")
	a.show(screenPulls)
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.RightPull(a.pullKind()))
	if tt.HasText(locales.DetailDate()) {
		t.Error("the requests show the commit chosen in the reflog")
	}
	a.show(screenPulls)
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.DetailDate())
	if tt.HasText(locales.RightPull(a.pullKind())) {
		t.Error("the graph says to choose a request")
	}

	// Asked for less motion, it is gone at once.
	quiet := ui.NewTesterWith(a.View, 1400, 860, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true, TextScale: 1}})
	quiet.Frame()
	a.show(screenCompare)
	quiet.Frame()
	quiet.Frame()
	if quiet.HasText(locales.DetailDate()) {
		t.Error("asked for less motion, the right panel takes its time")
	}
}
