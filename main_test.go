package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
)

// The window is as large the first time as the primary display has room
// for, at most: on a small one it would reach past the foot of the screen.
func TestTheFirstSizeOfTheWindow(t *testing.T) {
	display := func(w, h int, primary bool) mygo.Display {
		return mygo.Display{WorkArea: mygo.Rectangle{Width: w, Height: h}, Primary: primary}
	}
	for _, c := range []struct {
		what          string
		displays      []mygo.Display
		width, height int
	}{
		{"a large display", []mygo.Display{display(2560, 1400, true)}, 1400, 860},
		{"1280 by 800, less its taskbar", []mygo.Display{display(1280, 752, true)}, 1280, 752},
		{"1366 by 768, less its taskbar", []mygo.Display{display(1366, 720, true)}, 1366, 720},
		{"a small one beside a large one that is not the primary", []mygo.Display{display(1280, 752, true), display(3840, 2100, false)}, 1280, 752},
		{"one smaller than the window may be", []mygo.Display{display(640, 400, true)}, 800, 480},
		{"none known", nil, 1400, 860},
	} {
		if w, h := firstSize(c.displays); w != c.width || h != c.height {
			t.Errorf("%s: %d by %d, not %d by %d", c.what, w, h, c.width, c.height)
		}
	}
}

// What the app is started again with before its window is there waits
// for it, in the order it came; after, it is shown at once.
func TestStartedAgainBeforeTheWindowIsThere(t *testing.T) {
	var a again
	var got []string
	a.came([]string{"one"}, "/a")
	a.came([]string{"two"}, "/b")
	a.ready(func(args []string, dir string) { got = append(got, dir+":"+args[0]) })
	a.came([]string{"three"}, "/c")
	if want := []string{"/a:one", "/b:two", "/c:three"}; !slices.Equal(got, want) {
		t.Errorf("shown %v, not %v", got, want)
	}
}
