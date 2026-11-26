package theme

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// An oklch is a color as the eye tells colors apart: how light, how
// vivid, and of which hue, in degrees. Two colors as light and as vivid
// look as strong as each other whatever their hues, which RGB and HSL do
// not give.
type oklch struct{ L, C, H float64 }

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func fromLinear(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// toOKLCH converts a color of the screen, by Björn Ottosson's Oklab.
func toOKLCH(c ui.Color) oklch {
	r, g, b := toLinear(c.R), toLinear(c.G), toLinear(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	L := 0.2104542553*l + 0.7936177850*m - 0.0040720468*s
	A := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	B := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	h := math.Atan2(B, A) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return oklch{L, math.Hypot(A, B), h}
}

// rgb returns the color in the screen's red, green and blue, each from 0
// to 1 when the screen can show it.
func (o oklch) rgb() (r, g, b float64) {
	A := o.C * math.Cos(o.H*math.Pi/180)
	B := o.C * math.Sin(o.H*math.Pi/180)
	l := o.L + 0.3963377774*A + 0.2158037573*B
	m := o.L - 0.1055613458*A - 0.0638541728*B
	s := o.L - 0.0894841775*A - 1.2914855480*B
	l, m, s = l*l*l, m*m*m, s*s*s
	return fromLinear(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		fromLinear(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		fromLinear(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)
}

// color returns the color for the screen: as vivid as the screen can
// show at that lightness and hue, when it cannot show it as it is.
func (o oklch) color() ui.Color {
	const eps = 0.0005
	in := func(v float64) bool { return v >= -eps && v <= 1+eps }
	for range 40 {
		if r, g, b := o.rgb(); in(r) && in(g) && in(b) {
			break
		}
		o.C *= 0.95
	}
	r, g, b := o.rgb()
	to := func(v float64) uint8 { return uint8(math.Round(max(0, min(1, v)) * 255)) }
	return ui.RGB(to(r), to(g), to(b))
}

// Lanes returns n colors for the branches of the graph, each unlike the
// others: the hues of the theme first, in an order that puts far apart
// those that follow each other, then as many more as are asked, made as
// they are needed.
//
// A color made is as vivid as those of the theme, and as light, while
// there is room: each is the one, among all hues, that looks least like
// any color there is already, as far from the nearest of them as can be.
// When none would look unlike enough, the next are made at another
// lightness, among those clear of the background, and when those are
// used up too, more vivid than the theme is: pale themes have little room
// between their colors. Past a hundred or so the colors made begin to
// look alike all the same: there are only so many to tell apart. Asking
// for more colors never changes the first ones.
func (t *Theme) Lanes(n int) []ui.Color {
	var lanes []ui.Color
	for _, name := range Hues {
		if _, ok := t.Colors[name]; ok {
			lanes = append(lanes, t.Color(name))
		}
	}
	if len(lanes) == 0 {
		lanes = []ui.Color{t.accent()}
	}
	if n <= len(lanes) {
		return lanes[:max(n, 1)]
	}
	var ls, cs []float64
	have := make([][3]float64, 0, n) // the colors there are, in Oklab
	for _, c := range lanes {
		o := toOKLCH(c)
		ls, cs = append(ls, o.L), append(cs, o.C)
		have = append(have, lab(c))
	}
	vivid := max(median(cs), 0.04)
	levels := levels(median(ls), toOKLCH(t.Color("base")).L)

	// The colors to choose from, in sets taken one after the other: every
	// other degree of hue at each level, as vivid as the theme, then at
	// each level again, more vivid.
	type candidate struct {
		c   ui.Color
		lab [3]float64
	}
	var choices [][]candidate
	for _, more := range []float64{1, 1.8} {
		for _, l := range levels {
			var set []candidate
			for h := 0.0; h < 360; h += 2 {
				c := oklch{l, vivid * more, h}.color()
				set = append(set, candidate{c, lab(c)})
			}
			choices = append(choices, set)
		}
	}
	// farthest returns the color of a set least like those there are,
	// and how far it is from the nearest of them.
	farthest := func(set int) (best candidate, far float64) {
		far = -1
		for _, k := range choices[set] {
			nearest := math.Inf(1)
			for _, h := range have {
				nearest = min(nearest, distance(k.lab, h))
			}
			if nearest > far {
				best, far = k, nearest
			}
		}
		return best, far
	}
	set := 0
	for len(lanes) < n {
		next, far := farthest(set)
		for far < unlike && set < len(choices)-1 {
			set++
			next, far = farthest(set)
		}
		if far < unlike {
			// Every set is used up: the least alike of them all.
			for i := range choices {
				if k, d := farthest(i); d > far {
					next, far = k, d
				}
			}
		}
		lanes = append(lanes, next.c)
		have = append(have, next.lab)
	}
	return lanes
}

// lab returns a color in Oklab, where the distance between two colors is
// how unlike they look.
func lab(c ui.Color) [3]float64 {
	o := toOKLCH(c)
	return [3]float64{o.L, o.C * math.Cos(o.H*math.Pi/180), o.C * math.Sin(o.H*math.Pi/180)}
}

func distance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// unlike is how far apart, in Oklab, two colors are to look unlike side
// by side with room to spare.
const unlike = 0.05

// levels returns the lightnesses colors are made at: that of the theme's
// own first, then others a step or more from it and from each other, all
// clear of the background and neither near black nor near white.
func levels(light, background float64) []float64 {
	const clear, step = 0.25, 0.11
	lo, hi := 0.3, 0.9
	if background < 0.5 {
		lo = max(lo, background+clear)
	} else {
		hi = min(hi, background-clear)
	}
	light = max(lo, min(hi, light))
	out := []float64{light}
	// Outward from the theme's own, a step at a time, nearer first.
	for k := 1; k < 6; k++ {
		for _, l := range []float64{light - float64(k)*step, light + float64(k)*step} {
			if l >= lo-0.001 && l <= hi+0.001 {
				out = append(out, l)
			}
		}
	}
	return out
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// Trunk reports whether a branch is the main one, which takes the first
// color.
func Trunk(branch string) bool {
	return branch == "main" || branch == "master" || branch == "trunk"
}
