package app

import (
	"hash/fnv"
	"math"

	"github.com/egoist/mygo/ui"
)

// A placement puts the paw print, drawn in a square of 100 with its toes
// up, somewhere in the window: centered, sized and turned.
type placement struct {
	cx, cy, scale float32
	sin, cos      float32
}

func place(cx, cy, size float32, angle float64) placement {
	sin, cos := math.Sincos(angle)
	return placement{cx: cx, cy: cy, scale: size / 100, sin: float32(sin), cos: float32(cos)}
}

func (pl placement) point(u, v float32) (x, y float32) {
	u, v = (u-50)*pl.scale, (v-50)*pl.scale
	return pl.cx + u*pl.cos - v*pl.sin, pl.cy + u*pl.sin + v*pl.cos
}

// ellipse adds an ellipse centered at (u, v) of the square, of radii a
// and b, tilted clockwise by tilt degrees.
func (pl placement) ellipse(path *ui.Path, u, v, a, b, tilt float32) {
	const k = 0.5523 // of the radius: the handles of a quarter circle
	sin, cos := math.Sincos(float64(tilt) * math.Pi / 180)
	at := func(x, y float32) (float32, float32) {
		return pl.point(u+x*float32(cos)-y*float32(sin), v+x*float32(sin)+y*float32(cos))
	}
	move := func(x, y float32) { px, py := at(x, y); path.MoveTo(px, py) }
	curve := func(x1, y1, x2, y2, x, y float32) {
		ax, ay := at(x1, y1)
		bx, by := at(x2, y2)
		px, py := at(x, y)
		path.CubeTo(ax, ay, bx, by, px, py)
	}
	move(a, 0)
	curve(a, k*b, k*a, b, 0, b)
	curve(-k*a, b, -a, k*b, -a, 0)
	curve(-a, -k*b, -k*a, -b, 0, -b)
	curve(k*a, -b, a, -k*b, a, 0)
	path.Close()
}

// The pad of the paw: from its top, round the right lobe, along the
// bottom, which rises in the middle, round the left lobe and back. Each
// row is a cubic curve: two handles, then where it ends.
var pad = [8][6]float32{
	{62, 44, 68, 56, 74, 64},
	{80, 71, 88, 74, 88, 82},
	{88, 90, 80, 94, 72, 92},
	{64, 90, 58, 86, 50, 86},
	{42, 86, 36, 90, 28, 92},
	{20, 94, 12, 90, 12, 82},
	{12, 74, 20, 71, 26, 64},
	{32, 56, 38, 44, 50, 44},
}

// The toes, left to right: where each is, its radii and its tilt.
var toes = [4][5]float32{
	{13, 47, 11, 14, -22},
	{34, 21, 12, 16, -8}, // the two in the middle are higher
	{66, 21, 12, 16, 8},
	{87, 47, 11, 14, 22},
}

// pawParts is how many parts a print has: its pad, then its four toes.
const pawParts = 5

// part adds one part of the print to a path: 0 is the pad, 1 to 4 the
// toes.
func (pl placement) part(path *ui.Path, i int) {
	if i > 0 {
		t := toes[i-1]
		pl.ellipse(path, t[0], t[1], t[2], t[3], t[4])
		return
	}
	x, y := pl.point(50, 44)
	path.MoveTo(x, y)
	for _, c := range pad {
		ax, ay := pl.point(c[0], c[1])
		bx, by := pl.point(c[2], c[3])
		x, y := pl.point(c[4], c[5])
		path.CubeTo(ax, ay, bx, by, x, y)
	}
	path.Close()
}

// drawPaw draws a cat's paw print: centered at (cx, cy), size DIPs wide,
// its toes toward angle, in radians clockwise from straight up.
func drawPaw(p *ui.Painter, cx, cy, size float32, angle float64, c ui.Color) {
	pl := place(cx, cy, size, angle)
	var path ui.Path
	for i := range pawParts {
		pl.part(&path, i)
	}
	p.FillPath(&path, c)
}

// drawMixedPaw draws a print whose pad and toes are each of one of two
// colors, as the print of a merge is of its two branches. Which part
// takes which color follows from seed, the same every time for the same
// commit, and both colors always show.
func drawMixedPaw(p *ui.Painter, cx, cy, size float32, a, b ui.Color, seed string) {
	h := fnv.New32a()
	h.Write([]byte(seed))
	bits := h.Sum32() & (1<<pawParts - 1)
	if bits == 0 || bits == 1<<pawParts-1 {
		bits = 0b00110 // all of one color: the two middle toes of the other
	}
	pl := place(cx, cy, size, 0)
	var first, second ui.Path
	for i := range pawParts {
		if bits>>i&1 == 0 {
			pl.part(&first, i)
		} else {
			pl.part(&second, i)
		}
	}
	p.FillPath(&first, a)
	p.FillPath(&second, b)
}

// drawTrail draws the mark of the branches: a trail of three small paw
// prints going up to the right, a step to one side then to the other, as
// those of the graph. Size DIPs across, centered at (cx, cy).
func drawTrail(p *ui.Painter, cx, cy, size float32, c ui.Color) {
	const heading = 0.6 // radians right of straight up
	var path ui.Path
	// Along the way it goes, a third of the size apart, left of it then
	// right of it: far enough that no two prints touch.
	for _, at := range [3][2]float32{{-0.30, 0.20}, {0.12, 0.08}, {0.07, -0.34}} {
		pl := place(cx+at[0]*size, cy+at[1]*size, size*0.33, heading)
		for i := range pawParts {
			pl.part(&path, i)
		}
	}
	p.FillPath(&path, c)
}

// drawTag draws the mark of a tag: a label, square at the corner with
// the hole its string goes through and pointed at the other, with the
// head of a cat cut out of it. Size DIPs across, centered at (cx, cy).
func drawTag(p *ui.Painter, cx, cy, size float32, c ui.Color) {
	pl := place(cx, cy, size, 0)
	var path ui.Path
	move := func(u, v float32) { x, y := pl.point(u, v); path.MoveTo(x, y) }
	line := func(u, v float32) { x, y := pl.point(u, v); path.LineTo(x, y) }
	round := func(cu, cv, u, v float32) { // a corner, turned at (cu, cv)
		qx, qy := pl.point(cu, cv)
		x, y := pl.point(u, v)
		path.QuadTo(qx, qy, x, y)
	}
	// From the top of the square corner, round the point, and back.
	move(16, 6)
	line(46, 6)
	round(51, 6, 55, 10)
	line(91, 46)
	round(97, 52, 91, 58)
	line(58, 91)
	round(52, 97, 46, 91)
	line(10, 55)
	round(6, 51, 6, 46)
	line(6, 16)
	round(6, 6, 16, 6)
	path.Close()
	pl.ellipse(&path, 24, 24, 7, 7, 0) // the hole for its string
	// The head of a cat, as large as fits with the same room on every
	// side: in the middle of the largest circle the label has clear of
	// its edges and of the hole. Round and wide, with small ears set
	// apart, and no face. One outline, ears and all: shapes of a path
	// that overlap would cut each other out.
	head := pl
	head.cx, head.cy = pl.point(52, 49.5)
	head.scale = pl.scale * 0.54
	at := head.point
	shape := func(from [2]float32, quads ...[4]float32) {
		x, y := at(from[0], from[1])
		path.MoveTo(x, y)
		for _, q := range quads {
			qx, qy := at(q[0], q[1])
			x, y = at(q[2], q[3])
			path.QuadTo(qx, qy, x, y)
		}
		path.Close()
	}
	shape([2]float32{23, 23}, // the tip of the left ear
		[4]float32{31, 26, 39, 34}, // down its inside
		[4]float32{50, 31, 61, 34}, // across the top of the head
		[4]float32{69, 26, 77, 23}, // up the inside of the right ear
		[4]float32{84, 34, 85, 52}, // down its outside, to the cheek
		[4]float32{90, 88, 50, 88}, // round the right cheek to the chin
		[4]float32{10, 88, 15, 52}, // and the left cheek
		[4]float32{16, 34, 23, 23}, // up the outside of the left ear
	)
	p.FillPath(path.FillRule(ui.EvenOdd), c)
}

// The sizes of the prints, in DIPs at the text's own size, with which
// they grow.
func nodePaw() float32  { return fs(14) }  // the print of a commit
func mergePaw() float32 { return fs(20) }  // that of a merge
func stepPaw() float32  { return fs(6) }   // those of the trail between commits
func stepOut() float32  { return fs(2.2) } // how far a step is from the middle of its lane

// stepToe is the radians a step turns outward, as a cat's do.
const stepToe = 0.2

// stepsPerRow is how many prints a trail has in the height of a row.
const stepsPerRow = 4

// step draws one print of a trail going toward heading: left of the lane
// when left, else right.
func step(p *ui.Painter, x, y float32, heading float64, left bool, c ui.Color) {
	side, toe := stepOut(), stepToe
	if left {
		side, toe = -side, -toe
	}
	sin, cos := math.Sincos(heading)
	// Sideways is the heading turned a quarter to the right.
	drawPaw(p, x+side*float32(cos), y+side*float32(sin), stepPaw(), heading+toe, c)
}
