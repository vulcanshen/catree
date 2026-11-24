package main

import (
	"slices"
	"testing"
)

func TestLayoutMerge(t *testing.T) {
	// m merges b into a; both come from r.
	//   m
	//   |\
	//   a |
	//   | b
	//   |/
	//   r
	cs := []commit{
		{hash: "m", parents: []string{"a", "b"}},
		{hash: "a", parents: []string{"r"}},
		{hash: "b", parents: []string{"r"}},
		{hash: "r"},
	}
	var g graph
	g.add(cs[:2]) // in two batches
	g.add(cs[2:])
	if want := []int32{0, 0, 1, 0}; !slices.Equal(g.col, want) {
		t.Fatalf("columns %v, want %v", g.col, want)
	}
	if want := []uint64{0, 0b10, 0b01, 0}; !slices.Equal(g.through, want) {
		t.Errorf("lanes passing by %b, want %b", g.through, want)
	}
	if g.lanes != 2 {
		t.Errorf("lanes %d, want 2", g.lanes)
	}
	rows := [][]edge{
		{{0, 0, partBottom}, {0, 1, partBottom}},
		{{0, 0, partTop}, {0, 0, partBottom}},
		{{1, 1, partTop}, {1, 0, partBottom}},
		{{0, 0, partTop}},
	}
	for i, want := range rows {
		if got := g.edges[g.start[i]:g.start[i+1]]; !slices.Equal(got, want) {
			t.Errorf("row %d: edges %v, want %v", i, got, want)
		}
	}
}
