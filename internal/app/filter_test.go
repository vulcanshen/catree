package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The search of the graph leaves out what it did not find when asked to,
// where it otherwise makes it stand back: the commits found show alone,
// one chosen among them is the commit it is, and with the search over,
// or the toggle off, the graph is whole again with that commit chosen.
func TestTheSearchLeavesOutWhatItDidNotFind(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("parser")
	tt.Frame()
	tt.Frame()
	hits := a.found()
	if len(hits) == 0 || len(hits) >= len(a.commits) {
		t.Fatalf("found %d of %d", len(hits), len(a.commits))
	}
	wantTexts(t, tt, "Start", "Add the parser", locales.SearchFilter())
	if a.filtering() {
		t.Fatal("it leaves out before it is asked to")
	}
	click(t, tt, locales.SearchFilter())
	tt.Frame()
	tt.Frame()
	if !a.filtering() || tt.HasText("Start") {
		t.Fatalf("filtering %v, and what was not found shows: %v", a.filtering(), tt.HasText("Start"))
	}
	wantTexts(t, tt, "Add the parser")
	// Chosen among those found, it is the commit it is in the graph.
	click(t, tt, "Add the parser")
	tt.Frame()
	if cm := a.commitAt(a.chosen); cm == nil || cm.Subject != "Add the parser" {
		t.Fatalf("chosen: %+v", cm)
	}
	// Words nothing has: it says so, in place of the rows.
	a.search.query = "no such words anywhere"
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.FindNone())
	// The toggle off, the graph is whole, with the commit chosen still.
	a.search.query = "parser"
	tt.Frame()
	click(t, tt, locales.SearchFilter())
	tt.Frame()
	tt.Frame()
	if a.filtering() {
		t.Fatal("it leaves out still")
	}
	wantTexts(t, tt, "Start", "Add the parser")
	if cm := a.commitAt(a.chosen); cm == nil || cm.Subject != "Add the parser" {
		t.Errorf("chosen after: %+v", cm)
	}
}
