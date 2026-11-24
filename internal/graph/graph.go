// Package graph lays out the lanes of a commit graph, and says which
// branch each part of it is on.
package graph

import (
	"slices"
	"sort"
)

// An Edge is one line segment of the graph inside a row, between lanes.
type Edge struct {
	From, To int32
	Part     Part
	Tag      int32 // of the path it is a part of
}

// Part is the half of a row an edge is in.
type Part uint8

const (
	Top    Part = iota // top of the row in lane From, to the commit's dot in lane To
	Bottom             // the commit's dot in lane From, to the bottom of the row in lane To
)

// A Graph is the lane layout of a list of commits, children before their
// parents. Add lays out more commits below those it has.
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

	waiting map[string]int32 // the lane waiting for each commit
	free    []int32          // lanes no longer used, lowest last
	occ     uint64           // the first 64 lanes in use
	laneTag []int32          // the tag of the path in each lane
	spans   [][]span         // for each lane, the paths it held, by row
}

// A span is a path taking a lane: from the bottom half of a row on.
type span struct{ row, tag int32 }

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

// Edges returns the segments a row draws to and from its commit.
func (g *Graph) Edges(row int) []Edge { return g.edges[g.start[row]:g.start[row+1]] }

func bit(lane int32) uint64 {
	if lane >= 64 {
		return 0
	}
	return 1 << lane
}

func (g *Graph) alloc() int32 {
	var lane int32
	if n := len(g.free); n > 0 {
		lane, g.free = g.free[n-1], g.free[:n-1]
	} else {
		lane = int32(g.lanes)
		g.lanes++
		g.laneTag = append(g.laneTag, 0)
		g.spans = append(g.spans, nil)
	}
	g.occ |= bit(lane)
	return lane
}

func (g *Graph) release(lane int32) {
	g.occ &^= bit(lane)
	i, _ := slices.BinarySearchFunc(g.free, lane, func(a, b int32) int { return int(b - a) })
	g.free = slices.Insert(g.free, i, lane)
}

// take gives a lane to a path, from the bottom of the row being added.
func (g *Graph) take(lane, tag int32) {
	g.laneTag[lane] = tag
	g.spans[lane] = append(g.spans[lane], span{int32(len(g.col)), tag})
}

// Add lays out a commit, given its hash and its parents', its tag, and
// for each parent the tag of the path to it, which the lane takes when
// the parent has none waiting for it yet.
func (g *Graph) Add(hash string, parents []string, tag int32, paths []int32) {
	if g.waiting == nil {
		g.waiting = map[string]int32{}
		g.start = append(g.start, 0)
	}
	col, had := g.waiting[hash]
	if had {
		delete(g.waiting, hash)
		g.through = append(g.through, g.occ&^bit(col))
		g.edges = append(g.edges, Edge{col, col, Top, g.laneTag[col]})
	} else {
		g.through = append(g.through, g.occ)
		col = g.alloc()
	}
	kept := false // the commit's lane goes on to a parent
	for i, p := range parents {
		t, ok := g.waiting[p]
		if !ok {
			if !kept {
				t, kept = col, true
			} else {
				t = g.alloc()
			}
			g.waiting[p] = t
			path := tag
			if i < len(paths) {
				path = paths[i]
			}
			g.take(t, path)
		}
		g.edges = append(g.edges, Edge{col, t, Bottom, g.laneTag[t]})
	}
	if !kept {
		g.release(col)
	}
	g.col = append(g.col, col)
	g.tag = append(g.tag, tag)
	g.start = append(g.start, int32(len(g.edges)))
}
