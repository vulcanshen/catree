package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The graph is laid across when asked: its commits side by side, each
// with the files it changed under it. A commit pressed is chosen, as a
// row of the graph laid down; a file pressed shows under the graph, which
// stays; the arrows go from a commit to the one beside it; and the way it
// runs is kept with the repository.
func TestTheGraphLaidAcross(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	if tt.HasText("parser.go") {
		t.Fatal("the files of the commits show in the graph laid down")
	}
	click(t, tt, locales.GraphAcross())
	for range 8 {
		tt.Frame()
	}
	if !a.sideways {
		t.Fatal("it is not laid across")
	}
	wantTexts(t, tt, "Start", "Add the parser", "Merge feature", "parser.go")

	// A commit pressed is chosen, and the right panel is of it.
	click(t, tt, "Add the parser")
	tt.Frame()
	tt.Frame()
	cm := a.commitAt(a.chosen)
	if cm == nil || cm.Subject != "Add the parser" || a.detailFor != cm.Hash {
		t.Fatalf("chosen %+v, the panel of %q", cm, a.detailFor)
	}
	// Its files are under it: the right panel, which would say the same,
	// gives its room.
	if !a.rightHidden() {
		t.Error("the right panel shows beside the graph laid across")
	}
	// The arrows: to the right is the commit after it, to the left back.
	was := a.chosen
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Frame()
	if a.chosen != was-1 {
		t.Errorf("to the right of row %d is row %d", was, a.chosen)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Frame()
	if a.chosen != was {
		t.Errorf("back to the left: row %d, not %d", a.chosen, was)
	}

	// A file of it, pressed, shows under the graph, which stays.
	files, ok := a.acrossFiles(cm.Hash)
	if !ok || len(files) != 1 || files[0].Path != "parser.go" {
		t.Fatalf("its files: %+v, read %v", files, ok)
	}
	a.acrossChoose(a.chosen, 0)
	a.openFileOf(cm.Hash, cm.Parents, files[0])
	for range 4 {
		tt.Frame()
	}
	if a.open == nil || a.open.path != "parser.go" || a.diff == nil {
		t.Fatalf("the file: %+v", a.open)
	}
	wantTexts(t, tt, "Merge feature", locales.GraphAcross(), locales.DiffAtCommit(cm.Hash[:7]))

	a.closeDiff()
	tt.Frame()
	// What is not committed is committed in the right panel, which comes
	// for it: its column, the last, is brought into the room that is left.
	s.Write("notes.txt", "more\n")
	a.Refresh()
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	a.acrossChoose(0, 0)
	// All the way: the two move together, and the column is never under
	// the panel as it comes.
	for i := range 40 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		card, shows := tt.Find(locales.WipTitle())
		panel, comes := tt.Find(locales.CommitButton())
		if i > 1 && shows && comes && card.X+card.W > panel.X {
			t.Fatalf("on its way, at %d: the column ends at %.0f, the panel begins before %.0f", i, card.X+card.W, panel.X)
		}
	}
	if !a.onWIP() || a.rightHidden() {
		t.Fatalf("on what is not committed %v, the panel hidden %v", a.onWIP(), a.rightHidden())
	}
	card, ok := tt.Find(locales.WipTitle())
	panel, _ := tt.Find(locales.CommitButton())
	if !ok || card.X+card.W > panel.X {
		t.Errorf("its column is under the panel: it ends at %.0f, the panel begins before %.0f", card.X+card.W, panel.X)
	}
	// With Shift, all from the one chosen first to the one pressed.
	last := min(a.offset()+len(a.commits), a.graph.Len()) - 1
	a.acrossChoose(last, 0)
	a.acrossChoose(last-2, ui.Shift)
	tt.Frame()
	if got := len(a.severalChosen()); got != 3 || a.first != a.commitAt(last).Hash || a.rightHidden() {
		t.Errorf("with Shift, %d are chosen, the first %q, the panel hidden %v", got, a.first, a.rightHidden())
	}
	a.acrossChoose(last, 0)
	tt.Frame()
	// Kept: the repository opened again has it across still.
	if again := New(a.repo); !again.sideways {
		t.Error("opened again, it is laid down")
	}
	a.closeDiff()
	tt.Frame()
	click(t, tt, locales.GraphDown())
	tt.Frame()
	tt.Frame()
	if a.sideways || New(a.repo).sideways {
		t.Error("it is across still")
	}
}

// A commit that changed thousands of files has under it only those that
// show, the others built as they are scrolled to: the last of them is
// there once it is.
func TestTheManyFilesOfACommitLaidAcross(t *testing.T) {
	s := gittest.New(t)
	s.Commit("Start", "notes.txt", "one\n")
	for k := range 500 {
		s.Write(fmt.Sprintf("many/f%03d.txt", k), "x\n")
	}
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "Add many")
	a, tt := open(t, s)
	a.setAcross(true)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	top, ok := tt.Find("f000.txt")
	if !ok || tt.HasText("f499.txt") || tt.HasText("f200.txt") {
		t.Fatalf("at first: the first shows %v, the last %v, one in the middle %v", ok, tt.HasText("f499.txt"), tt.HasText("f200.txt"))
	}
	// To its end: the last file, where the 500th is.
	tt.Scroll(top.X+20, top.Y+40, 0, 22*500)
	for range 10 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("f499.txt") || tt.HasText("f000.txt") {
		t.Errorf("scrolled to its end: the last shows %v, the first %v", tt.HasText("f499.txt"), tt.HasText("f000.txt"))
	}
	// A file of it pressed shows, as of any commit.
	click(t, tt, "f499.txt")
	for range 4 {
		tt.Frame()
	}
	if a.open == nil || a.open.path != "many/f499.txt" {
		t.Errorf("the last file pressed: %+v", a.open)
	}
}
