package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

// The file chosen scrolls under each commit together, and the base in the
// sidebar with them: scrolled under one, the others show from the line of
// the base it shows from, whatever each has folded away.
func TestTheFileScrollsUnderEachCommitTogether(t *testing.T) {
	s := gittest.New(t)
	text := func(changed ...int) string {
		var b strings.Builder
		for i := range 400 {
			word := "line"
			for _, at := range changed {
				if i == at {
					word = "changed"
				}
			}
			fmt.Fprintf(&b, "%s %d\n", word, i)
		}
		return b.String()
	}
	one := s.Commit("One", "long.txt", text())
	two := s.Commit("Two", "long.txt", text(60, 150, 250, 330))
	three := s.Commit("Three", "long.txt", text(20, 120, 200, 380))
	a, tt := open(t, s)
	for _, h := range []string{one, two, three} {
		a.compareAdd(h)
	}
	a.show(screenCompare)
	tt.Frame()
	tt.Frame()
	click(t, tt, "long.txt")
	for range 4 {
		tt.Frame()
	}
	cmp := &a.compare
	lead, other, base := cmp.columns[one], cmp.columns[two], cmp.columns[three]
	if cmp.base != three || lead == nil || lead.diff == nil || other.diff == nil || base.diff == nil {
		t.Fatalf("the columns: base %s, %+v", short(cmp.base), cmp.columns)
	}
	// Under the oldest, the wheel: it goes down, and the others with it.
	at, ok := tt.Find(short(one)) // over its column, whose file is lower down
	if !ok {
		t.Fatal("its column does not show")
	}
	tt.Scroll(at.X+at.W/2, 700, 0, 300)
	for range 4 {
		tt.Frame()
	}
	if lead.diff.ScrollY() < 100 {
		t.Fatalf("it did not scroll: %v", lead.diff.ScrollY())
	}
	line, _ := diffLineAt(lead.diff, editor.DiffOld, lead.diff.ScrollY())
	if got, _ := diffLineAt(base.diff, editor.DiffNew, base.diff.ScrollY()); line < 5 || got != line {
		t.Errorf("the base shows from line %d, the one scrolled from %d", got, line)
	}
	// Another has that line folded away, and goes down as far as where it
	// is folded.
	if other.diff.ScrollY() <= 0 {
		t.Errorf("another is at %v, the line at %v", other.diff.ScrollY(), other.diff.LineTop(editor.DiffOld, cmp.underLine))
	}
}
