// Package graph lays out the lanes of a commit graph, and says which
// branch each part of it is on.
package graph

import "sort"

// An Edge is one segment of the graph inside a row: a path coming to the
// row's commit, or leaving it.
type Edge struct {
	From, To int32
	Part     Part
	Tag      int32 // of the path it is a part of
}

// Part is the half of a row an edge is in.
type Part uint8

const (
	// Top is a path coming down lane From to the commit, in lane To:
	// straight down when they are the same, else joining it from the
	// side, as a branch that left the commit does.
	Top Part = iota
	// Bottom is a path from the commit, in lane From, going down lane To:
	// straight down to its first parent, and to the side to those it
	// merges.
	Bottom
)

// A Graph is the lane layout of a list of commits, children before their
// parents. Add lays out more commits below those it has.
//
// A commit keeps the lane of the first of its children whose first parent
// it is, so a line of history goes straight down; the other children come
// to it from their own lanes, at its row, and the parents it merges leave
// it for theirs.
//
// One line can be pinned: a commit and its first parents, down to the
// end. It has the first lane, which no other line takes.
//
// Every commit and every path has a tag, a number the caller gives: that
// of its branch, to color it by. A lane keeps the tag of the path that
// took it until another takes it.
type Graph struct {
	col     []int32
	tag     []int32 // of each row's commit
	through []uint64
	start   []int32 // one more than col: the end of the last row
	edges   []Edge
	lanes   int

	waiting []string // the commit each lane waits for, "" when free
	laneTag []int32  // the tag of the path in each lane
	spans   [][]span // for each lane, the paths it held, by row
	pinned  bool     // the first lane is the pinned line's
	chain   string   // the next commit of the pinned line
}

// A span is a path taking a lane: from the bottom half of a row on.
type span struct{ row, tag int32 }

// Pin gives the first lane to the line of a commit: it and its first
// parents. Before any commit is added; "" pins none.
func (g *Graph) Pin(hash string) { g.pinned, g.chain = hash != "", hash }

// Len returns how many rows are laid out.
func (g *Graph) Len() int { return len(g.col) }

// Lanes returns how many lanes the widest row has.
func (g *Graph) Lanes() int { return g.lanes }

// Lane returns the lane of a row's commit.
func (g *Graph) Lane(row int) int32 { return g.col[row] }

// Tag returns the tag of a row's commit.
func (g *Graph) Tag(row int) int32 { return g.tag[row] }

// Through returns a bit for each of the first 64 lanes that passes a row
// by, top to bottom.
func (g *Graph) Through(row int) uint64 { return g.through[row] }

// ThroughTag returns the tag of the path passing a row by in a lane.
func (g *Graph) ThroughTag(row int, lane int32) int32 {
	spans := g.spans[lane]
	// The last that took the lane above the row.
	i := sort.Search(len(spans), func(i int) bool { return int(spans[i].row) >= row })
	if i == 0 {
		return 0
	}
	return spans[i-1].tag
}

// Edges returns the paths a row draws to and from its commit.
func (g *Graph) Edges(row int) []Edge { return g.edges[g.start[row]:g.start[row+1]] }

// lane makes sure the lanes go as far as i.
func (g *Graph) lane(i int) {
	for len(g.waiting) <= i {
		g.waiting = append(g.waiting, "")
	}
	for len(g.laneTag) <= i {
		g.laneTag = append(g.laneTag, 0)
		g.spans = append(g.spans, nil)
	}
}

// alloc returns the first free lane that is not the pinned line's nor
// skip.
func (g *Graph) alloc(skip int32) int32 {
	for i, w := range g.waiting {
		if w == "" && int32(i) != skip && !(i == 0 && g.pinned) {
			return int32(i)
		}
	}
	g.lane(len(g.waiting))
	return int32(len(g.waiting) - 1)
}

// take gives a lane to a path waiting for a commit, from the bottom of
// the row being added.
func (g *Graph) take(lane int32, hash string, tag int32) {
	g.waiting[lane] = hash
	g.laneTag[lane] = tag
	g.spans[lane] = append(g.spans[lane], span{int32(len(g.col)), tag})
}

// Add lays out a commit, given its hash and its parents', its tag, and
// for each parent the tag of the path to it.
func (g *Graph) Add(hash string, parents []string, tag int32, paths []int32) {
	if len(g.start) == 0 {
		g.start = append(g.start, 0)
		if g.pinned {
			g.lane(0)
		}
	}
	path := func(i int) int32 {
		if i < len(paths) {
			return paths[i]
		}
		return tag
	}
	pinned := g.pinned && hash == g.chain
	col := int32(-1)
	if pinned {
		col = 0
	}
	var through uint64
	for i, w := range g.waiting {
		switch {
		case w == hash && col < 0:
			col = int32(i)
		case w != "" && w != hash && i < 64:
			through |= 1 << i
		}
	}
	if col < 0 { // a tip: no child of it was seen
		col = g.alloc(-1)
	}
	g.through = append(g.through, through)

	// The paths that waited for it: its own lane's, straight down, and
	// those of its other children, which end here.
	for i, w := range g.waiting {
		if w == hash {
			g.edges = append(g.edges, Edge{int32(i), col, Top, g.laneTag[i]})
			g.waiting[i] = ""
		}
	}
	// And those to its parents: its lane goes on to the first, and the
	// others have lanes of their own, or the one already waiting for them.
	for i, p := range parents {
		to := col
		if i > 0 {
			to = -1
			for k, w := range g.waiting {
				if w == p && int32(k) != col {
					to = int32(k)
					break
				}
			}
		}
		if i == 0 || to < 0 {
			if to < 0 {
				to = g.alloc(col)
			}
			g.take(to, p, path(i))
		}
		g.edges = append(g.edges, Edge{col, to, Bottom, g.laneTag[to]})
	}
	if pinned {
		g.chain = ""
		if len(parents) > 0 {
			g.chain = parents[0]
		}
	}

	g.lanes = max(g.lanes, len(g.waiting))
	for n := len(g.waiting); n > 0 && g.waiting[n-1] == "" && !(n == 1 && g.pinned); n-- {
		g.waiting = g.waiting[:n-1]
	}
	g.col = append(g.col, col)
	g.tag = append(g.tag, tag)
	g.start = append(g.start, int32(len(g.edges)))
}
