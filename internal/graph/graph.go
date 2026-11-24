// Package graph lays out the lanes of a commit graph.
package graph

import "slices"

// An Edge is one line segment of the graph inside a row, between lanes.
type Edge struct {
	From, To int32
	Part     Part
}

// Part is the half of a row an edge is in.
type Part uint8

const (
	Top    Part = iota // top of the row in lane From, to the commit's dot in lane To
	Bottom             // the commit's dot in lane From, to the bottom of the row in lane To
)

// A Graph is the lane layout of a list of commits, children before their
// parents. Add lays out more commits below those it has.
type Graph struct {
	col     []int32
	through []uint64
	start   []int32 // one more than col: the end of the last row
	edges   []Edge
	lanes   int

	waiting map[string]int32 // the lane waiting for each commit
	free    []int32          // lanes no longer used, lowest last
	occ     uint64           // the first 64 lanes in use
}

// Len returns how many rows are laid out.
func (g *Graph) Len() int { return len(g.col) }

// Lanes returns how many lanes the widest row has.
func (g *Graph) Lanes() int { return g.lanes }

// Lane returns the lane of a row's commit.
func (g *Graph) Lane(row int) int32 { return g.col[row] }

// Through returns a bit for each of the first 64 lanes that passes a row
// by, top to bottom.
func (g *Graph) Through(row int) uint64 { return g.through[row] }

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
	}
	g.occ |= bit(lane)
	return lane
}

func (g *Graph) release(lane int32) {
	g.occ &^= bit(lane)
	i, _ := slices.BinarySearchFunc(g.free, lane, func(a, b int32) int { return int(b - a) })
	g.free = slices.Insert(g.free, i, lane)
}

// Add lays out a commit, given its hash and its parents'.
func (g *Graph) Add(hash string, parents []string) {
	if g.waiting == nil {
		g.waiting = map[string]int32{}
		g.start = append(g.start, 0)
	}
	col, had := g.waiting[hash]
	if had {
		delete(g.waiting, hash)
		g.through = append(g.through, g.occ&^bit(col))
		g.edges = append(g.edges, Edge{col, col, Top})
	} else {
		g.through = append(g.through, g.occ)
		col = g.alloc()
	}
	kept := false // the commit's lane goes on to a parent
	for _, p := range parents {
		t, ok := g.waiting[p]
		if !ok {
			if !kept {
				t, kept = col, true
			} else {
				t = g.alloc()
			}
			g.waiting[p] = t
		}
		g.edges = append(g.edges, Edge{col, t, Bottom})
	}
	if !kept {
		g.release(col)
	}
	g.col = append(g.col, col)
	g.start = append(g.start, int32(len(g.edges)))
}
