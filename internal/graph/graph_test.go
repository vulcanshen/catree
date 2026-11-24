package graph

import (
	"slices"
	"testing"
)

func TestMerge(t *testing.T) {
	// m merges b into a; both come from r. Tags: 1 for the trunk, 2 for b.
	//   m
	//   |\
	//   a |
	//   | b
	//   |/
	//   r
	var g Graph
	g.Add("m", []string{"a", "b"}, 1, []int32{1, 2})
	g.Add("a", []string{"r"}, 1, []int32{1})
	g.Add("b", []string{"r"}, 2, []int32{2})
	g.Add("r", nil, 1, nil)

	if g.Len() != 4 || g.Lanes() != 2 {
		t.Fatalf("%d rows, %d lanes", g.Len(), g.Lanes())
	}
	rows := []struct {
		lane    int32
		tag     int32
		through uint64
		edges   []Edge
	}{
		{0, 1, 0, []Edge{{0, 0, Bottom, 1}, {0, 1, Bottom, 2}}},
		{0, 1, 0b10, []Edge{{0, 0, Top, 1}, {0, 0, Bottom, 1}}},
		// b joins the lane waiting for r, which the trunk took.
		{1, 2, 0b01, []Edge{{1, 1, Top, 2}, {1, 0, Bottom, 1}}},
		{0, 1, 0, []Edge{{0, 0, Top, 1}}},
	}
	for i, want := range rows {
		if g.Lane(i) != want.lane || g.Tag(i) != want.tag || g.Through(i) != want.through || !slices.Equal(g.Edges(i), want.edges) {
			t.Errorf("row %d: lane %d, tag %d, through %b, edges %v; want %+v",
				i, g.Lane(i), g.Tag(i), g.Through(i), g.Edges(i), want)
		}
	}
	// The lanes passing by have the tags of their paths.
	if got := g.ThroughTag(1, 1); got != 2 {
		t.Errorf("lane 1 passes row 1 with tag %d, want 2", got)
	}
	if got := g.ThroughTag(2, 0); got != 1 {
		t.Errorf("lane 0 passes row 2 with tag %d, want 1", got)
	}
}

func TestLanesAreReused(t *testing.T) {
	// Two branches, one after the other, off a line: the second takes the
	// lane the first left, with its own tag.
	var g Graph
	g.Add("b2", []string{"x"}, 2, nil)
	g.Add("tip", []string{"x"}, 1, nil)
	g.Add("x", []string{"y"}, 1, nil)
	g.Add("b1", []string{"z"}, 3, nil)
	g.Add("y", []string{"z"}, 1, nil)
	g.Add("z", nil, 1, nil)
	if g.Lanes() != 2 {
		t.Errorf("%d lanes, want 2", g.Lanes())
	}
	// Lane 0: b2's path to x (tag 2), which x goes on in to y (tag 1).
	for row, want := range map[int]int32{1: 2, 2: 2, 3: 1} {
		if got := g.ThroughTag(row, 0); got != want {
			t.Errorf("above row %d lane 0 has tag %d, want %d", row, got, want)
		}
	}
	// Lane 1, which tip left at once, is b1's to z (tag 3).
	if got := g.ThroughTag(4, 1); got != 3 {
		t.Errorf("above row 4 lane 1 has tag %d, want 3", got)
	}
	// Without tags for the paths, a path has its commit's.
	if e := g.Edges(0); len(e) != 1 || e[0].Tag != 2 {
		t.Errorf("edges of the first row: %v", e)
	}
}
