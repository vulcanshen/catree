package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// What follows went down once: each is done again here, and must not.

func TestNoCommandFoundAndTheArrowsThenEnter(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	a.openPalette()
	tt.Frame()
	tt.Type("zzzzqq")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.palette.row != 0 || !a.palette.open {
		t.Errorf("with no command found, row %d, open %v", a.palette.row, a.palette.open)
	}
}
