package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The pointer itself, on the lines of the diff: where they are is that of
// a window of 1400 by 860, as open makes.
func TestDragOverTheLinesOfADiff(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a list", "list.txt", "1\n2\n3\n4\n5\n6\n")
	s.Write("list.txt", "1\ntwo\nthree\nfour\n5\n6\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")
	tt.Frame()

	// From the second line of the new side to the third.
	tt.Press(760, 193)
	tt.Frame()
	if r, ok := a.diff.SelectedLines(); !ok || r != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}) {
		t.Fatalf("the press chose %+v, %v", r, ok)
	}
	tt.Move(770, 212)
	tt.Frame()
	tt.Move(770, 213)
	tt.Frame()
	tt.Release(770, 213)
	tt.Frame()
	if r, ok := a.diff.SelectedLines(); !ok || r != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 2}) {
		t.Fatalf("the drag chose %+v, %v", r, ok)
	}
	wantTexts(t, tt, locales.LinesSelected(2))
	click(t, tt, locales.LinesStage())
	if got := s.Git("show", ":list.txt"); got != "1\n2\n3\n4\ntwo\nthree\n5\n6" {
		t.Errorf("the index has %q", got)
	}
}
