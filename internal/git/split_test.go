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

// The paths of a diff that is read here are told as a/ and b/ whatever
// the user has git put before them, or nothing: the pieces are of the
// files they change, and are staged.
func TestADiffThatIsReadTellsItsPathsOneWay(t *testing.T) {
	for _, config := range []string{"diff.mnemonicPrefix", "diff.noprefix"} {
		s := gittest.Sample(t)
		s.Git("config", config, "true")
		base := s.Git("rev-parse", "HEAD")
		s.Write("src/parser.go", "package parser\n")
		s.Write("README.md", "# Sample\n\nmore\n")
		r := open(t, s.Dir)
		pieces, err := r.Pieces()
		if err != nil {
			t.Fatal(err)
		}
		if len(pieces) != 2 || pieces[0].Path != "README.md" || pieces[1].Path != "src/parser.go" {
			t.Fatalf("with %s, pieces: %+v", config, pieces)
		}
		if err := r.StagePieces(base, pieces); err != nil {
			t.Fatalf("with %s: %v", config, err)
		}
		if got := s.Git("status", "--porcelain"); got != "M  README.md\nA  src/parser.go" {
			t.Errorf("with %s, staged: %q", config, got)
		}
		s.Git("commit", "-q", "-m", "More")
		diff, err := r.Changes(base, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range []string{"diff --git a/README.md b/README.md", "--- a/README.md", "+++ b/README.md", "+++ b/src/parser.go"} {
			if !strings.Contains(diff, line+"\n") {
				t.Errorf("with %s, no %q in:\n%s", config, line, diff)
			}
		}
	}
}
