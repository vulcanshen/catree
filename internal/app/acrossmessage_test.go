package app

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// Under a commit of the graph laid across is its whole message, in
// a frame as high under every commit. Pressed, the frame has the focus
// and the commit is chosen; pressed twice, the whole message shows over
// the window, until Escape, which closes that and nothing else.
func TestTheMessageOfACommitLaidAcross(t *testing.T) {
	s := gittest.New(t)
	s.Commit("Start", "notes.txt", "one\n")
	long := "It reads a line at a time." + strings.Repeat("\nAnd a line more of what it does.", 30)
	s.Commit("Add the parser\n\n"+long, "parser.go", "package parser\n")
	a, tt := open(t, s)
	a.setAcross(true)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	// A message that is its subject alone shows in its frame too.
	if alone, ok := tt.Access(locales.AcrossMessage()); !ok || alone.Bounds.H != acrossMessageH() {
		t.Errorf("the frame of a message: %+v, found %v", alone.Bounds, ok)
	}
	body, ok := tt.Find("Add the parser\n\n" + long)
	if !ok {
		t.Fatal("the whole message does not show under its commit")
	}
	// Every frame is as high, and the files begin level under them.
	one, _ := tt.Find("parser.go")
	other, _ := tt.Find("notes.txt")
	if one.Y != other.Y {
		t.Errorf("the files begin at %.0f and at %.0f", one.Y, other.Y)
	}

	// Pressed once: the commit is chosen, and the frame has the focus.
	a.acrossChoose(a.rowOf[a.commits[1].Hash]+a.offset(), 0)
	tt.Frame()
	x, y := body.X+20, body.Y+10
	tt.ClickAt(x, y)
	for range 3 {
		tt.Frame()
	}
	if cm := a.commitAt(a.chosen); cm == nil || cm.Subject != "Add the parser" {
		t.Errorf("pressed, its commit is not chosen: %+v", cm)
	}
	if a.wide.word != "" {
		t.Fatal("pressed once, the whole message shows")
	}

	// Pressed twice: the whole of it, over the window.
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.wide.word != a.commits[0].Hash {
		t.Fatalf("pressed twice, the message of %q shows", a.wide.word)
	}
	if !tt.HasText(a.commits[0].When.Format("2006-01-02 15:04")) {
		t.Error("the whole message does not show over the window")
	}
	if out := os.Getenv("CATREE_SNAPSHOT_MESSAGE"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// Escape closes it, and leaves the commit chosen.
	was := a.chosen
	tt.Key(0, ui.KeyEscape)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.wide.word != "" || a.chosen != was || !a.sideways {
		t.Errorf("after Escape: the message of %q shows, row %d chosen, not %d", a.wide.word, a.chosen, was)
	}
}
