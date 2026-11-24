package graph

import (
	"slices"
	"testing"
)

func TestMerge(t *testing.T) {
	// m merges b into a; both come from r.
	//   m
	//   |\
	//   a |
	//   | b
	//   |/
	//   r
	var g Graph
	g.Add("m", []string{"a", "b"})
	g.Add("a", []string{"r"})
	g.Add("b", []string{"r"})
	g.Add("r", nil)

	if g.Len() != 4 || g.Lanes() != 2 {
		t.Fatalf("%d rows, %d lanes", g.Len(), g.Lanes())
	}
	rows := []struct {
		lane    int32
		through uint64
		edges   []Edge
	}{
		{0, 0, []Edge{{0, 0, Bottom}, {0, 1, Bottom}}},
		{0, 0b10, []Edge{{0, 0, Top}, {0, 0, Bottom}}},
		{1, 0b01, []Edge{{1, 1, Top}, {1, 0, Bottom}}},
		{0, 0, []Edge{{0, 0, Top}}},
	}
	for i, want := range rows {
		if g.Lane(i) != want.lane || g.Through(i) != want.through || !slices.Equal(g.Edges(i), want.edges) {
			t.Errorf("row %d: lane %d, through %b, edges %v; want %+v", i, g.Lane(i), g.Through(i), g.Edges(i), want)
		}
	}
}

func TestLanesAreReused(t *testing.T) {
	// Two branches, one after the other, off a line: the second takes the
	// lane the first left.
	var g Graph
	g.Add("b2", []string{"x"})
	g.Add("tip", []string{"x"})
	g.Add("x", []string{"y"})
	g.Add("b1", []string{"z"})
	g.Add("y", []string{"z"})
	g.Add("z", nil)
	if g.Lanes() != 2 {
		t.Errorf("%d lanes, want 2", g.Lanes())
	}
}
