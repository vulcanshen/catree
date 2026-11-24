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
	mirror        bool // left and right swapped
}

func place(cx, cy, size float32, angle float64) placement {
	sin, cos := math.Sincos(angle)
	return placement{cx: cx, cy: cy, scale: size / 100, sin: float32(sin), cos: float32(cos)}
}

func (pl placement) point(u, v float32) (x, y float32) {
	if pl.mirror {
		u = 100 - u
	}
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

// drawCat draws a cat seen from the side, standing, size DIPs long,
// centered at (cx, cy): looking right, or left. It stands where a path
// leaves a lane for another, looking at the branch that goes or comes.
func drawCat(p *ui.Painter, cx, cy, size float32, left bool, c ui.Color) {
	pl := place(cx, cy, size, 0)
	pl.mirror = left
	at := pl.point
	var path ui.Path
	pl.ellipse(&path, 44, 60, 27, 15, 0) // the body
	pl.ellipse(&path, 76, 42, 15, 14, 0) // the head
	pl.ellipse(&path, 28, 80, 5, 13, 0)  // the legs
	pl.ellipse(&path, 60, 80, 5, 13, 0)
	for _, ear := range [2][6]float32{{64, 36, 67, 14, 77, 29}, {78, 29, 88, 14, 90, 38}} {
		x, y := at(ear[0], ear[1])
		path.MoveTo(x, y)
		x, y = at(ear[2], ear[3])
		path.LineTo(x, y)
		x, y = at(ear[4], ear[5])
		path.LineTo(x, y)
		path.Close()
	}
	// The tail, up and curled back.
	curve := func(c [6]float32) {
		ax, ay := at(c[0], c[1])
		bx, by := at(c[2], c[3])
		x, y := at(c[4], c[5])
		path.CubeTo(ax, ay, bx, by, x, y)
	}
	x, y := at(22, 56)
	path.MoveTo(x, y)
	curve([6]float32{8, 52, 0, 36, 8, 18})
	x, y = at(16, 20)
	path.LineTo(x, y)
	curve([6]float32{10, 34, 14, 46, 26, 50})
	path.Close()
	p.FillPath(&path, c)
}

const (
	catSize  = 17  // DIPs, the cat where a path changes lanes
	nodePaw  = 14  // DIPs, the print of a commit
	mergePaw = 20  // that of a merge
	stepPaw  = 6   // those of the trail between commits
	stepOut  = 2.2 // how far a step is from the middle of its lane
	stepToe  = 0.2 // radians a step turns outward, as a cat's do
)

// stepsPerRow is how many prints a trail has in the height of a row.
const stepsPerRow = 3

// step draws one print of a trail going toward heading: left of the lane
// when left, else right.
func step(p *ui.Painter, x, y float32, heading float64, left bool, c ui.Color) {
	side, toe := float32(stepOut), stepToe
	if left {
		side, toe = -side, -toe
	}
	sin, cos := math.Sincos(heading)
	// Sideways is the heading turned a quarter to the right.
	drawPaw(p, x+side*float32(cos), y+side*float32(sin), stepPaw, heading+toe, c)
}
