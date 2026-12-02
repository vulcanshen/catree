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
	tt.Type("the")
	tt.Frame()
	tt.Frame()
	hits := a.found()
	if len(hits) == 0 || len(hits) >= len(a.commits) {
		t.Fatalf("found %d of %d", len(hits), len(a.commits))
	}
	wantTexts(t, tt, "Start", "Add the parser", locales.SearchModeFind(), locales.SearchModeFilter())
	if a.filtering() {
		t.Fatal("it leaves out before it is asked to")
	}
	click(t, tt, locales.SearchModeFilter())
	tt.Frame()
	tt.Frame()
	if !a.filtering() || tt.HasText("Start") {
		t.Fatalf("filtering %v, and what was not found shows: %v", a.filtering(), tt.HasText("Start"))
	}
	wantTexts(t, tt, "Add the parser")
	// Chosen among those found, it is the commit it is in the graph, and
	// the right panel is of it.
	other := -1
	for _, i := range hits {
		if i+a.offset() != a.chosen {
			other = i
		}
	}
	if other < 0 {
		t.Fatalf("one commit found alone: %v", hits)
	}
	want := a.commits[other]
	click(t, tt, want.Subject)
	tt.Frame()
	tt.Frame()
	if cm := a.commitAt(a.chosen); cm == nil || cm.Hash != want.Hash || a.detailFor != want.Hash {
		t.Fatalf("chosen: %+v, and the panel is of %q, not %q", cm, a.detailFor, want.Hash)
	}
	// Words nothing has: it says so, in place of the rows.
	a.search.query = "no such words anywhere"
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.FindNone())
	// In what the commits change, it waits to be asked, and then shows
	// the commits found there alone.
	a.search.query = "package parser"
	tt.Frame()
	before, _ := tt.Find(locales.SearchInside())
	click(t, tt, locales.SearchInside())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if now, _ := tt.Find(locales.SearchInside()); now.W != before.W {
		t.Errorf("the button changed its width: %+v, then %+v", before, now)
	}
	if !a.search.inside || !a.filtering() || len(a.found()) != 1 || tt.HasText("Start") {
		t.Fatalf("in changes: inside %v, filtering %v, found %v", a.search.inside, a.filtering(), a.found())
	}
	wantTexts(t, tt, "Add the parser")
	a.search.query = "func"
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.SearchInsideEnter())
	// By part of a file's path, it finds the commits that changed the
	// file: none of them added or took away those words.
	a.search.query = "PARSER.G"
	a.findInside()
	tt.Frame()
	tt.Frame()
	if hits := a.found(); len(hits) != 1 || a.commits[hits[0]].Subject != "Add the parser" {
		t.Fatalf("by its path: %v", hits)
	}
	a.search.query = "func"
	tt.Frame()
	tt.Frame()
	click(t, tt, locales.SearchInside())
	tt.Frame()
	want = *a.commitAt(a.chosen) // where the search in the changes went
	// Back to the search that leaves nothing out, the graph is whole, with the commit chosen still.
	a.search.query = "the"
	tt.Frame()
	click(t, tt, locales.SearchModeFind())
	tt.Frame()
	tt.Frame()
	if a.filtering() {
		t.Fatal("it leaves out still")
	}
	wantTexts(t, tt, "Start", "Add the parser")
	if cm := a.commitAt(a.chosen); cm == nil || cm.Hash != want.Hash {
		t.Errorf("chosen after: %+v", cm)
	}
	// Not leaving out, what it did not find stands back; asked to look in
	// the changes, it stands back still until git has answered, and the
	// rows do not all come forward meanwhile.
	a.search.inside = false
	a.search.query = "the"
	tt.Frame()
	tt.Frame()
	if a.filtering() || len(a.search.kept) == 0 {
		t.Fatalf("filtering %v, kept %d", a.filtering(), len(a.search.kept))
	}
	a.search.inside = true // and git not asked yet
	tt.Frame()
	if a.searching() || len(a.search.kept) == 0 {
		t.Errorf("waiting for the changes: searching %v, kept %d", a.searching(), len(a.search.kept))
	}
	a.search.inside = false
	tt.Frame()
	// Escape leaves the search, from wherever the keys are.
	click(t, tt, locales.SearchModeFilter())
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.search.query != "" || a.searching() {
		t.Errorf("after Escape, it looks for %q still", a.search.query)
	}
}
