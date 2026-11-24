package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// testApp loads the repo in CATREE_REPO, or skips.
func testApp(tb testing.TB) *app {
	repo := os.Getenv("CATREE_REPO")
	if repo == "" {
		tb.Skip("set CATREE_REPO to a git repository")
	}
	cs, err := loadCommits(repo)
	if err != nil {
		tb.Fatal(err)
	}
	a := &app{commits: cs, status: "test"}
	a.graph.add(cs)
	return a
}

// TestSnapshot writes a frame to CATREE_SNAPSHOT, to look at.
func TestSnapshot(t *testing.T) {
	out := os.Getenv("CATREE_SNAPSHOT")
	if out == "" {
		t.Skip("set CATREE_SNAPSHOT to a png path")
	}
	a := testApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	a.list.ScrollTo(len(a.commits)/2, ui.Start)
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

// BenchmarkScroll scrolls 3 rows a frame, drawn on the CPU.
func BenchmarkScroll(b *testing.B) {
	a := testApp(b)
	tt := ui.NewTester(a.view, 1200, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.list.ScrollTo((i*3)%len(a.commits), ui.Start)
		tt.Frame()
	}
}
