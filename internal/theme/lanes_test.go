package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func near(a, b, by float64) bool { return math.Abs(a-b) <= by }

func TestOKLCH(t *testing.T) {
	// Known values of Oklab.
	if o := toOKLCH(ui.RGB(255, 255, 255)); !near(o.L, 1, 0.001) || !near(o.C, 0, 0.001) {
		t.Errorf("white is %+v", o)
	}
	if o := toOKLCH(ui.RGB(255, 0, 0)); !near(o.L, 0.628, 0.002) || !near(o.C, 0.2577, 0.002) || !near(o.H, 29.23, 0.2) {
		t.Errorf("red is %+v", o)
	}
	if o := toOKLCH(ui.RGB(0, 0, 255)); !near(o.L, 0.452, 0.002) || !near(o.H, 264.05, 0.2) {
		t.Errorf("blue is %+v", o)
	}
	// And back.
	for _, c := range []ui.Color{ui.Hex("#cba6f7"), ui.Hex("#1e66f5"), ui.Hex("#40a02b"), ui.Hex("#11111b")} {
		if got := toOKLCH(c).color(); got != c {
			t.Errorf("%v comes back as %v", c, got)
		}
	}
	// A color the screen cannot show is made less vivid, not another hue.
	shown := toOKLCH(oklch{0.7, 0.4, 150}.color())
	if !near(shown.L, 0.7, 0.02) || !near(shown.H, 150, 3) || shown.C > 0.3 {
		t.Errorf("out of gamut: shown as %+v", shown)
	}
}

// apart returns how far apart two colors look.
func apart(a, b ui.Color) float64 { return distance(lab(a), lab(b)) }

func TestLanes(t *testing.T) {
	for _, th := range Builtin() {
		// The colors of the theme first, as they are.
		own := th.Lanes(len(Hues))
		for i, name := range Hues {
			if own[i] != th.Color(name) {
				t.Errorf("%s: lane %d is not its %s", th.Name, i, name)
			}
		}
		if got := th.Lanes(3); len(got) != 3 || got[0] != own[0] {
			t.Errorf("%s: three lanes are %v", th.Name, got)
		}

		// Then as many as asked, each unlike every other, and clear on
		// the background.
		const n = 80
		lanes := th.Lanes(n)
		if len(lanes) != n {
			t.Fatalf("%s gives %d colors for %d", th.Name, len(lanes), n)
		}
		base := toOKLCH(th.Color("base"))
		nearest := 1.0
		for i, c := range lanes {
			if i >= len(Hues) && math.Abs(toOKLCH(c).L-base.L) < 0.2 {
				t.Errorf("%s: lane %d is too near the background", th.Name, i)
			}
			for j := i + 1; j < n; j++ {
				// Those of the theme are as near each other as it made them.
				if d := apart(c, lanes[j]); j >= len(Hues) && d < nearest {
					nearest = d
				}
			}
		}
		// A palette of few, quiet colors, as Kanagawa Dragon, leaves
		// less room between those made of it.
		if nearest < 0.025 {
			t.Errorf("%s: two of %d lanes are only %.3f apart", th.Name, n, nearest)
		}
		t.Logf("%s: of %d lanes, the two most alike are %.3f apart", th.Name, n, nearest)
		// More of them only adds: the first stay as they were.
		if more := th.Lanes(n + 20); !slicesEqual(more[:n], lanes) {
			t.Errorf("%s: asking for more colors changes the first", th.Name)
		}
	}
}

func slicesEqual(a, b []ui.Color) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
