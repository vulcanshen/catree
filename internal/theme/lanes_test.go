package theme

import (
	"maps"
	"math"
	"testing"
	"time"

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

// The graph asks for a few colors more each time it comes to a few
// branches more, and a face for some at every drawing: those made are
// added to, not made again from the first each time, which took longer
// and longer, into seconds, as a history went on.
func TestLanesAskedForAFewMoreAtATime(t *testing.T) {
	th := Builtin()[0]
	began := time.Now()
	var lanes []ui.Color
	for n := 8; n <= 1000; n += 8 {
		lanes = th.Lanes(n)
	}
	// A theme with few colors of its own has the rest made at every asking.
	few := Theme{Colors: map[string]string{"base": "#1e1e2e", "blue": "#89b4fa"}}
	for range 2000 {
		few.Lanes(8)
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("a thousand colors, a few more at a time, took %v", took)
	}
	// As they are when asked for all at once.
	fresh := Builtin()[0]
	if !slicesEqual(lanes, fresh.Lanes(1000)) {
		t.Error("made a few at a time, the colors are not those made at once")
	}
}

// The colors made are of the colors the theme has: changed, as the user
// changes those of a theme of their own, the theme has others made, and
// a copy of it is not given those of the theme it was copied from.
func TestLanesFollowTheColorsOfTheTheme(t *testing.T) {
	th := Builtin()[0]
	before := th.Lanes(40)
	copied := th
	copied.Colors = maps.Clone(th.Colors)
	copied.Colors["blue"], copied.Colors["base"] = "#0000ff", "#000000"
	fresh := Theme{Colors: copied.Colors}
	want := fresh.Lanes(40)
	if got := copied.Lanes(40); !slicesEqual(got, want) || slicesEqual(got, before) {
		t.Errorf("the copy with other colors has the lanes %v", got)
	}
	if got := th.Lanes(40); !slicesEqual(got, before) {
		t.Error("the lanes of the theme changed with those of its copy")
	}
	th.Colors["blue"], th.Colors["base"] = "#0000ff", "#000000"
	if got := th.Lanes(40); !slicesEqual(got, want) {
		t.Errorf("with its colors changed, the theme has the lanes %v", got)
	}
	// What is returned is the caller's to add to.
	got := th.Lanes(20)
	_ = append(got, ui.Hex("#ffffff"))
	if more := th.Lanes(40); !slicesEqual(more, want) {
		t.Error("adding to the lanes returned changed those kept")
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
