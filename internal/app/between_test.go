package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// Two commits chosen together, the right panel says what differs between
// them, the one chosen first the base; a file of it shows as it is in
// both. A third chosen, the diff is closed and the panel says where more
// are compared, with a button that takes them there.
func TestTwoCommitsChosenAreCompared(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	start, parser, merge := s.Git("rev-parse", "HEAD~3"), s.Git("rev-parse", "feature"), s.Git("rev-parse", "HEAD")

	// Start first, then the merge: Start is the base.
	click(t, tt, "Start")
	if err := tt.ClickWith(ui.Cmd, "Merge feature"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tt.Frame()
	b := a.between
	if b == nil || b.base != start || b.other != merge || !b.done || b.err != nil {
		t.Fatalf("between: %+v", b)
	}
	wantTexts(t, tt, locales.BetweenTitle(), locales.CompareBase(), locales.BetweenOther(), "NOTES.txt", "parser.go")
	if tt.HasText(locales.DetailDate()) {
		t.Error("the panel of one commit shows with two chosen")
	}
	var paths []string
	for _, fc := range b.files {
		paths = append(paths, string(fc.Status)+" "+fc.Path)
	}
	if !slices.Equal(paths, []string{"A NOTES.txt", "A parser.go"}) {
		t.Errorf("what differs: %q", paths)
	}

	// A file of it: as it is in the base, beside what it is in the other.
	click(t, tt, "parser.go")
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.CompareAt(start[:7]), locales.CompareAt(merge[:7]))
	if a.open == nil || a.between.shown != "parser.go" {
		t.Fatalf("shown: %+v, %q", a.open, a.between.shown)
	}

	// The other way: the one the choice is on is the one compared.
	a.closeDiff()
	tt.Frame()
	click(t, tt, "Merge feature")
	if err := tt.ClickWith(ui.Cmd, "Start"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if b := a.between; b == nil || b.base != merge || b.other != start {
		t.Fatalf("the other way: %+v", a.between)
	}
	if !slices.ContainsFunc(a.between.files, func(fc git.FileChange) bool { return fc.Status == 'D' && fc.Path == "parser.go" }) {
		t.Errorf("the other way, what differs: %+v", a.between.files)
	}

	// A third chosen while a file shows: its diff is closed, and the panel
	// says where more are compared.
	click(t, tt, "parser.go")
	tt.Frame()
	if a.open == nil {
		t.Fatal("no diff")
	}
	a.picks.Add(parser)
	tt.Frame()
	tt.Frame()
	if a.open != nil || a.between != nil {
		t.Errorf("with three chosen, the diff: %v, between: %v", a.open, a.between)
	}
	wantTexts(t, tt, locales.SeveralChosen(3), locales.SeveralHint(), locales.SeveralCompare(3))
	if tt.HasText(locales.BetweenTitle()) {
		t.Error("the panel of two shows with three chosen")
	}
	click(t, tt, locales.SeveralCompare(3))
	tt.Frame()
	tt.Frame()
	if a.screen != screenCompare || len(a.compare.picked) != 3 {
		t.Errorf("the screen is %q, with %q", a.screen, a.compare.picked)
	}

	// The graph again, by Escape, the three are chosen still; Escape once
	// more leaves the one chosen first alone, and the panel is of it.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.screen != "" || a.picks.Len() != 3 {
		t.Fatalf("the screen is %q, with %d chosen", a.screen, a.picks.Len())
	}
	wantTexts(t, tt, locales.SeveralChosen(3), locales.SeveralKey())
	// A capital D does what the button does, and Escape goes back.
	tt.Key(ui.Shift, ui.KeyD)
	tt.Frame()
	tt.Frame()
	if a.screen != screenCompare {
		t.Fatalf("after a capital D, the screen is %q", a.screen)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.screen != "" || a.picks.Len() != 3 {
		t.Fatalf("back from it, the screen is %q, with %d chosen", a.screen, a.picks.Len())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if cm := a.commitAt(a.chosen); a.picks.Len() != 1 || cm == nil || cm.Hash != merge {
		t.Fatalf("after Escape, %d chosen, the choice on %+v", a.picks.Len(), cm)
	}
	wantTexts(t, tt, locales.DetailDate(), "Merge feature")
	if tt.HasText(locales.SeveralChosen(3)) {
		t.Error("after Escape, the panel is of several still")
	}
}
