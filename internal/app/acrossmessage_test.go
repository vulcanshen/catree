package app

import (
	"fmt"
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
// a frame as high under every commit, which the wheel over it scrolls.
// Pressed, the whole message shows over the window, until Escape, which
// closes that and nothing else.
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

	// The wheel over it scrolls it, there being more of it than shows.
	x, y := body.X+20, body.Y+10
	tt.Move(x, y)
	tt.Frame()
	tt.Frame()
	before := inked(tt, body)
	tt.Wheel(x, y, 0, 40)
	for range 20 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if inked(tt, body) == before {
		t.Error("the wheel over the message does not scroll it")
	}

	// Pressed: the whole of it, over the window, and the commit chosen
	// before is chosen still.
	was := a.chosen
	tt.ClickAt(x, y)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.wide.word != a.commits[0].Hash {
		t.Fatalf("pressed, the message of %q shows", a.wide.word)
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
	tt.Key(0, ui.KeyEscape)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.wide.word != "" || a.chosen != was || !a.sideways {
		t.Errorf("after Escape: the message of %q shows, row %d chosen, not %d", a.wide.word, a.chosen, was)
	}
}

// inked tells what is drawn in a part of the window, to tell whether it
// changed.
func inked(tt *ui.Tester, r ui.Rect) string {
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1400
	var b strings.Builder
	for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
		for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
			at := img.RGBAAt(x, y)
			b.WriteByte(at.R)
		}
	}
	return b.String()
}

// Between two commits laid across, as over them, the wheel goes through
// time: beside their cards and beside their messages, where no commit is
// under the pointer.
func TestTheWheelBetweenCommitsLaidAcross(t *testing.T) {
	s := gittest.New(t)
	for k := range 40 {
		s.Commit(fmt.Sprintf("Change %d", k), "notes.txt", fmt.Sprintf("%d\n", k))
	}
	a, tt := open(t, s)
	a.setAcross(true)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	// A frame all of which shows, with one before it.
	var frame ui.AccessInfo
	for _, e := range tt.AccessAll() {
		if e.Name == locales.AcrossMessage() && e.Bounds.W > 100 && e.Bounds.X > frame.Bounds.X {
			frame = e
		}
	}
	if frame.Bounds.W == 0 {
		t.Fatal("no message shows")
	}
	// Just left of a frame is the room between it and the one before.
	x := frame.Bounds.X - 5
	for _, at := range []struct {
		where string
		y     float32
	}{
		{"beside the cards", frame.Bounds.Y - 40},
		{"beside the messages", frame.Bounds.Y + 20},
		{"under the messages", frame.Bounds.Y + frame.Bounds.H + 4},
	} {
		tt.Move(x, at.y)
		tt.Frame()
		tt.Frame()
		was := a.wide.scroll.X
		dy := float32(60)
		if was == 0 {
			dy = -60
		}
		tt.Wheel(x, at.y, 0, dy)
		// It glides there: on its way after a frame, there after a while.
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		tt.Frame()
		part := a.wide.scroll.X
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		if moved := a.wide.scroll.X - was; moved != -dy {
			t.Errorf("%s a notch of %.0f took the commits %.0f", at.where, dy, moved)
		}
		if part == was || part == a.wide.scroll.X {
			t.Errorf("%s the commits do not glide: from %.0f by %.0f to %.0f", at.where, was, part, a.wide.scroll.X)
		}
		if a.wide.scroll.X == was {
			t.Errorf("%s the wheel does not go through the commits: at %.0f,%.0f, scrolled %.0f, frame %+v", at.where, x, at.y, was, frame.Bounds)
		}
	}
}

// A commit far away gone to, the graph laid across is there at once, and
// the commits between are not read; one near, it glides to.
func TestACommitFarAwayLaidAcross(t *testing.T) {
	s := gittest.New(t)
	for k := range 60 {
		s.Commit(fmt.Sprintf("Change %d", k), "notes.txt", fmt.Sprintf("%d\n", k))
	}
	a, tt := open(t, s)
	a.setAcross(true)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	asked := len(a.wide.asked)
	a.reveal(a.commits[len(a.commits)-1].Hash) // the oldest: sixty away
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if a.wide.scroll.Scrolling() || a.wide.scroll.X != 0 {
		t.Errorf("far away, it is on its way still: at %.0f", a.wide.scroll.X)
	}
	for range 10 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("Change 0") {
		t.Error("the commit gone to does not show")
	}
	// Those that show there are read, with one each side, and no other.
	if more := len(a.wide.asked) - asked; more == 0 || more > int(a.wide.width/acrossW())+3 {
		t.Errorf("%d commits were read going there", more)
	}
	// Near, it glides.
	a.reveal(a.commits[len(a.commits)-8].Hash)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if !a.wide.scroll.Scrolling() {
		t.Error("near, it does not glide there")
	}
}
