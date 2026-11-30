package git_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// Who only changed the spaces of a line, or moved lines from another
// file, wrote them as git tells it; told not to count those, the lines
// are of who wrote them first.
func TestBlameLooksPastSpacesAndMoves(t *testing.T) {
	s := gittest.Sample(t)
	body := "func retry() {\n\twait := time.Second\n\tfor range attempts {\n\t\tif upload() == nil {\n\t\t\treturn\n\t\t}\n\t\ttime.Sleep(wait)\n\t\twait *= 2\n\t}\n}\n"
	wrote := s.Commit("Write it", "old.go", "package a\n\n"+body)
	// Moved to another file, whole, in one commit.
	s.Write("old.go", "package a\n")
	moved := s.Commit("Move it", "new.go", "package a\n\n"+body)
	// Then only its spaces changed.
	spaced := s.Commit("Indent it", "new.go", "package a\n\n"+"func retry() {\n    wait := time.Second\n    for range attempts {\n        if upload() == nil {\n            return\n        }\n        time.Sleep(wait)\n        wait *= 2\n    }\n}\n")
	r := open(t, s.Dir)
	at := func(how git.BlameOptions) string {
		t.Helper()
		lines, err := r.Blame("", "new.go", how)
		if err != nil || len(lines) != 12 {
			t.Fatalf("%d lines, %v", len(lines), err)
		}
		return lines[3].Hash // "wait := time.Second"
	}
	if got := at(git.BlameOptions{}); got != spaced {
		t.Errorf("as git tells it: %s, want %s", got, spaced)
	}
	if got := at(git.BlameOptions{NoSpace: true}); got != moved {
		t.Errorf("past the spaces: %s, want %s", got, moved)
	}
	if got := at(git.BlameOptions{NoSpace: true, Moved: true}); got != wrote {
		t.Errorf("past the spaces and the move: %s, want %s", got, wrote)
	}
}
