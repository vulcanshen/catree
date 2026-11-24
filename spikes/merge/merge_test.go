package main

import (
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestRegions(t *testing.T) {
	// Ours changes line 2 into two lines; theirs changes lines 2 to 3 (a
	// conflict with it), and deletes line 10, alone.
	ours := []editor.DiffHunk{{OldStart: 2, OldEnd: 3, NewStart: 2, NewEnd: 4}}
	theirs := []editor.DiffHunk{
		{OldStart: 2, OldEnd: 4, NewStart: 2, NewEnd: 4},
		{OldStart: 10, OldEnd: 11, NewStart: 10, NewEnd: 10},
	}
	want := []region{
		{m0: 2, m1: 4, o0: 2, o1: 5, t0: 2, t1: 4, ours: true, theirs: true},
		{m0: 10, m1: 11, o0: 11, o1: 12, t0: 10, t1: 10, theirs: true},
	}
	if got := regions(ours, theirs); !slices.Equal(got, want) {
		t.Errorf("regions %+v, want %+v", got, want)
	}
}

func newTest(n int) (*merge, *ui.Tester) {
	ours, base, theirs := sample(n)
	m := newMerge(ours, base, theirs, "main.go")
	tt := ui.NewTester(m.view, 1500, 900)
	tt.Frame()
	return m, tt
}

// checkAligned fails unless the line after each region is at the same
// height in the three panes.
func checkAligned(t *testing.T, m *merge) {
	t.Helper()
	if len(m.regions) == 0 {
		t.Fatal("no regions")
	}
	for _, r := range m.regions {
		o, mid, th := m.ours.LineTop(r.o1), m.mid.LineTop(r.m1), m.theirs.LineTop(r.t1)
		if math.Abs(o-mid) > 0.01 || math.Abs(th-mid) > 0.01 {
			t.Fatalf("after region %+v: ours at %v, middle at %v, theirs at %v", r, o, mid, th)
		}
	}
}

func TestAlignedAndSynced(t *testing.T) {
	m, tt := newTest(2000)
	checkAligned(t, m)
	if m.conflicts() == 0 || m.conflicts() == len(m.regions) {
		t.Errorf("%d conflicts of %d regions: want some of each", m.conflicts(), len(m.regions))
	}

	// Scrolling any pane scrolls the three.
	for i, x := range []float32{250, 750, 1250} {
		tt.Scroll(x, 450, 0, 400)
		tt.Frame()
		want := float64(400 * (i + 1))
		for name, st := range map[string]*editor.State{"ours": m.ours, "middle": m.mid, "theirs": m.theirs} {
			if y := st.ScrollY(); math.Abs(y-want) > 0.01 {
				t.Errorf("after scrolling pane %d: %s at %v, want %v", i, name, y, want)
			}
		}
	}
}

func TestMiddleEdits(t *testing.T) {
	m, tt := newTest(2000)
	ours, theirs := m.ours.Buffer.String(), m.theirs.Buffer.String()
	lines := m.mid.Buffer.LineCount()
	regions := len(m.regions)

	// The sides are read only.
	tt.ClickAt(250, 450)
	tt.Type("nope")
	// The middle takes typing, with new lines, and the panes align again.
	tt.ClickAt(750, 450)
	tt.Type("typed\nmore\n")
	tt.Frame()
	if m.ours.Buffer.String() != ours || m.theirs.Buffer.String() != theirs {
		t.Error("a side changed")
	}
	mid := m.mid.Buffer.String()
	if !strings.Contains(mid, "typed\nmore\n") || strings.Contains(mid, "nope") {
		t.Error("the middle did not take the typing alone")
	}
	if got := m.mid.Buffer.LineCount(); got != lines+2 {
		t.Errorf("middle has %d lines, want %d", got, lines+2)
	}
	if len(m.regions) <= regions {
		t.Errorf("%d regions after typing, want more than %d", len(m.regions), regions)
	}
	checkAligned(t, m)
}

// TestCompose types Chinese through an input method into the middle.
func TestCompose(t *testing.T) {
	m, tt := newTest(200)
	tt.ClickAt(750, 450)
	tt.Compose("ㄓㄨㄥ", 3)
	tt.Type("中文")
	tt.Frame()
	if !strings.Contains(m.mid.Buffer.String(), "中文") || strings.Contains(m.mid.Buffer.String(), "ㄓ") {
		t.Error("the middle did not take the composed text")
	}
	// And into the commit message, a plain text area.
	if err := tt.Click("Commit message"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("ㄓㄨㄥ", 3)
	tt.Type("修正")
	if m.message != "修正" {
		t.Errorf("commit message %q, want 修正", m.message)
	}
}

func TestSnapshot(t *testing.T) {
	out := os.Getenv("CATREE_SNAPSHOT")
	if out == "" {
		t.Skip("set CATREE_SNAPSHOT to a png path")
	}
	_, tt := newTest(2000)
	tt.Scroll(750, 450, 0, 60)
	tt.Frame()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// BenchmarkType types a letter into the middle of a 4,000-line file each
// frame: the diffs against both sides, the alignment and the frame.
func BenchmarkType(b *testing.B) {
	_, tt := newTest(4000)
	tt.ClickAt(750, 450)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("x")
	}
}

// BenchmarkScroll scrolls the three panes 30 DIPs a frame.
func BenchmarkScroll(b *testing.B) {
	m, tt := newTest(4000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dy := float32(30)
		if m.mid.ScrollY() > 60000 {
			dy = -60000
		}
		tt.Scroll(750, 450, 0, dy)
	}
}
