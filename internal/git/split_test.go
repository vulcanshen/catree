package git_test

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

// What is not committed is told in pieces, a hunk each, that are
// committed apart: the first commit has those chosen for it and no
// more, and the rest is still there for the next.
func TestPiecesAreCommittedApart(t *testing.T) {
	s := gittest.Sample(t)
	var lines []string
	for i := range 40 {
		lines = append(lines, "line "+strings.Repeat("x", i+1))
	}
	s.Commit("Long", "long.txt", strings.Join(lines, "\n")+"\n")
	base := s.Git("rev-parse", "HEAD")
	lines[2], lines[35] = "the third", "near the end"
	s.Write("long.txt", strings.Join(lines, "\n")+"\n")
	s.Write("new.txt", "new\n")
	s.Git("add", "long.txt") // staged or not, it is all told
	r := open(t, s.Dir)
	pieces, err := r.Pieces()
	if err != nil {
		t.Fatal(err)
	}
	if len(pieces) != 3 || pieces[0].Path != "long.txt" || pieces[1].Path != "long.txt" || pieces[2].Path != "new.txt" {
		t.Fatalf("pieces: %+v", pieces)
	}
	if !strings.Contains(pieces[0].Hunk, "+the third") || !strings.Contains(pieces[1].Hunk, "+near the end") {
		t.Fatalf("hunks: %q, %q", pieces[0].Hunk, pieces[1].Hunk)
	}
	if got := s.Git("status", "--porcelain"); got != "M  long.txt\n?? new.txt" {
		t.Fatalf("the index was touched: %q", got)
	}
	// The second hunk and the new file first, then the first hunk.
	if err := r.StagePieces(base, pieces[1:]); err != nil {
		t.Fatal(err)
	}
	s.Git("commit", "-q", "-m", "First")
	if got := s.Git("show", "--format=", "HEAD"); strings.Contains(got, "the third") || !strings.Contains(got, "+near the end") || !strings.Contains(got, "new.txt") {
		t.Errorf("the first commit:\n%s", got)
	}
	if err := r.StagePieces(base, pieces); err != nil {
		t.Fatal(err)
	}
	s.Git("commit", "-q", "-m", "Second")
	if got := s.Git("show", "--format=", "HEAD"); !strings.Contains(got, "+the third") || strings.Contains(got, "near the end") {
		t.Errorf("the second commit:\n%s", got)
	}
	if got := s.Git("status", "--porcelain"); got != "" {
		t.Errorf("left: %q", got)
	}
}
