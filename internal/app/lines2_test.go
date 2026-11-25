package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A click chooses the line under the pointer, the first as the others:
// what shows over the lines once one is chosen does not move them.
func TestAClickChoosesTheLineUnderIt(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a list", "list.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n")
	s.Write("list.txt", "1\ntwo\n3\n4\nfive\nsix\nseven\n8\n9\n10\neleven\n12\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")
	tt.Frame()
	// The lines are 20 high, the first from 163.
	for line := 1; line < 7; line++ {
		y := float32(173 + 20*line)
		tt.Press(900, y)
		tt.Frame()
		tt.Release(900, y)
		tt.Frame()
		if r, ok := a.diff.SelectedLines(); !ok || r != (editor.DiffLineRange{Side: editor.DiffNew, Start: line, End: line}) {
			t.Fatalf("the click on line %d chose %+v, %v", line+1, r, ok)
		}
	}
}
