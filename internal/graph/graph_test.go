package graph

import (
	"slices"
	"testing"
)

type row struct {
	lane    int32
	tag     int32
	through uint64
	edges   []Edge
}

func check(t *testing.T, g *Graph, rows []row) {
	t.Helper()
	if g.Len() != len(rows) {
		t.Fatalf("%d rows, want %d", g.Len(), len(rows))
	}
	for i, want := range rows {
		if g.Lane(i) != want.lane || g.Tag(i) != want.tag || g.Through(i) != want.through || !slices.Equal(g.Edges(i), want.edges) {
			t.Errorf("row %d: lane %d, tag %d, through %b, edges %v; want %+v",
				i, g.Lane(i), g.Tag(i), g.Through(i), g.Edges(i), want)
		}
	}
}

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

	if g.Lanes() != 2 {
		t.Fatalf("%d lanes", g.Lanes())
	}
	check(t, &g, []row{
		// The merge leaves for b in a lane of its own.
		{0, 1, 0, []Edge{{0, 0, Bottom, 1}, {0, 1, Bottom, 2}}},
		{0, 1, 0b10, []Edge{{0, 0, Top, 1}, {0, 0, Bottom, 1}}},
		// b keeps its lane down to r, as a does.
		{1, 2, 0b01, []Edge{{1, 1, Top, 2}, {1, 1, Bottom, 2}}},
		// Both come to r: the trunk straight down, b from the side.
		{0, 1, 0, []Edge{{0, 0, Top, 1}, {1, 0, Top, 2}}},
	})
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
	// lane the first left.
	var g Graph
	g.Add("tip", []string{"x"}, 1, nil)
	g.Add("b2", []string{"x"}, 2, nil)
	g.Add("x", []string{"y"}, 1, nil)
	g.Add("b1", []string{"y"}, 3, nil)
	g.Add("y", nil, 1, nil)
	if g.Lanes() != 2 {
		t.Errorf("%d lanes, want 2", g.Lanes())
	}
	for i, want := range []int32{0, 1, 0, 1, 0} {
		if g.Lane(i) != want {
			t.Errorf("row %d is in lane %d, want %d", i, g.Lane(i), want)
		}
	}
	// Without tags for the paths, a path has its commit's.
	if e := g.Edges(1); len(e) != 1 || e[0].Tag != 2 {
		t.Errorf("edges of b2: %v", e)
	}
	if got := g.ThroughTag(4, 1); got != 3 {
		t.Errorf("lane 1 comes to y with tag %d, want 3", got)
	}
}

// The pinned line has the first lane, whatever comes before it: here a
// branch newer than the trunk, which a plain layout would give the first.
func TestPinned(t *testing.T) {
	commits := []struct {
		hash    string
		parents []string
		tag     int32
	}{
		{"f2", []string{"f1"}, 2},
		{"f1", []string{"m1"}, 2},
		{"m2", []string{"m1"}, 1},
		{"m1", []string{"m0"}, 1},
		{"m0", nil, 1},
	}
	lanes := func(pin string) []int32 {
		var g Graph
		g.Pin(pin)
		for _, c := range commits {
			g.Add(c.hash, c.parents, c.tag, nil)
		}
		var out []int32
		for i := range commits {
			out = append(out, g.Lane(i))
		}
		return out
	}
	if got, want := lanes(""), []int32{0, 0, 1, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("with none pinned: %v, want %v", got, want)
	}
	// The trunk pinned: the branch is beside it, and joins it at m1.
	if got, want := lanes("m2"), []int32{1, 1, 0, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("with the trunk pinned: %v, want %v", got, want)
	}
	// The branch pinned: it has the first lane down to the root, through
	// the commits it shares with the trunk, and the trunk joins it.
	if got, want := lanes("f2"), []int32{0, 0, 1, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("with the branch pinned: %v, want %v", got, want)
	}

	var g Graph
	g.Pin("m2")
	for _, c := range commits {
		g.Add(c.hash, c.parents, c.tag, nil)
	}
	// Above the trunk's first commit its lane is empty: nothing passes
	// there. Beside that commit, the branch goes by on its way to m1.
	if g.Through(0) != 0 || g.Through(1) != 0 || g.Through(2) != 0b10 {
		t.Errorf("through %b, %b and %b", g.Through(0), g.Through(1), g.Through(2))
	}
	// At m1 the trunk comes straight down and the branch from the side.
	if want := []Edge{{0, 0, Top, 1}, {1, 0, Top, 2}, {0, 0, Bottom, 1}}; !slices.Equal(g.Edges(3), want) {
		t.Errorf("edges of m1: %v, want %v", g.Edges(3), want)
	}
}

// A merge of a commit that a lane already waits for goes to that lane.
func TestMergeIntoAWaitingLane(t *testing.T) {
	var g Graph
	g.Add("a", []string{"x"}, 1, nil)
	g.Add("m", []string{"y", "x"}, 2, nil)
	if want := []Edge{{1, 1, Bottom, 2}, {1, 0, Bottom, 1}}; !slices.Equal(g.Edges(1), want) {
		t.Errorf("edges of the merge: %v, want %v", g.Edges(1), want)
	}
	if g.Lanes() != 2 {
		t.Errorf("%d lanes, want 2", g.Lanes())
	}
}
