package git_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

func TestFileLogFollowsRenames(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a fourth", "NOTES.txt", "one\ntwo\nthree\nfour\n")
	r := open(t, s.Dir)
	revs, err := r.FileLog("", "NOTES.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 3 {
		t.Fatalf("%d commits, want 3: %+v", len(revs), revs)
	}
	for i, want := range []struct {
		subject, path, old string
		status             byte
	}{
		{"Add a fourth", "NOTES.txt", "", byte(0x4d)},
		{"Rename the notes", "NOTES.txt", "notes.txt", byte(0x52)},
		{"Describe the project", "notes.txt", "", byte(0x41)},
	} {
		got := revs[i]
		if got.Subject != want.subject || got.Path != want.path || got.OldPath != want.old || got.Status != want.status {
			t.Errorf("commit %d is %q, %c %q from %q", i, got.Subject, got.Status, got.Path, got.OldPath)
		}
	}

	// Up to a commit, under the name the file had then.
	if revs, err = r.FileLog("v1", "notes.txt"); err != nil || len(revs) != 1 {
		t.Errorf("%d commits up to v1, %v", len(revs), err)
	}
	if !r.Has("HEAD", "NOTES.txt") || r.Has("HEAD", "notes.txt") || !r.Has("v1", "notes.txt") {
		t.Error("Has is wrong about the notes")
	}
}

func TestBlame(t *testing.T) {
	s := gittest.Sample(t)
	added := s.Commit("Add a fourth", "NOTES.txt", "one\ntwo\nthree\nfour\n")
	r := open(t, s.Dir)
	lines, err := r.Blame("", "NOTES.txt", git.BlameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Fatalf("%d lines, want 4", len(lines))
	}
	if l := lines[0]; l.Text != "one" || l.Subject != "Describe the project" || l.Author != "Ada" || l.When.IsZero() {
		t.Errorf("the first line is %+v", l)
	}
	if l := lines[3]; l.Text != "four" || l.Hash != added || l.Path != "NOTES.txt" || l.PrevPath != "NOTES.txt" || len(l.Prev) != 40 {
		t.Errorf("the last line is %+v", l)
	}
	if l := lines[0]; l.Path != "notes.txt" || l.Prev != "" {
		t.Errorf("the first line comes from %q, after %q", l.Path, l.Prev)
	}

	// A line of the work tree has no commit yet.
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\nfive\n")
	lines, err = r.Blame("", "NOTES.txt", git.BlameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 5 || lines[4].Hash != "" || lines[4].Text != "five" {
		t.Errorf("the lines of the work tree are %+v", lines)
	}

	// As it was at a commit.
	if lines, err = r.Blame("v1", "notes.txt", git.BlameOptions{}); err != nil || len(lines) != 3 {
		t.Errorf("%d lines at v1, %v", len(lines), err)
	}
}
