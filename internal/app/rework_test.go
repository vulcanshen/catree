package app

import (
	"image/png"
	"os"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestReworkCommits(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two\n\nIts body.", "two.txt", "2\n")
	s.Commit("Three", "three.txt", "3\n")
	a, tt := open(t, s)

	// Not from before a merge, whose commits are not made again.
	if a.reworkable(s.Git("rev-parse", base+"^")) != nil {
		t.Error("the commits from before the merge can be reworked")
	}
	choose(t, tt, "One", locales.MenuRework())
	d := &a.reworking
	if !d.open || len(d.rows) != 3 || d.rows[0].Subject != "Three" || d.base != base {
		t.Fatalf("the rework asked: %+v", d)
	}
	wantTexts(t, tt, locales.ReworkTitle(3), "Three", "One")
	if out := os.Getenv("CATREE_SHOT"); out != "" {
		d.rows[1].action = git.Reword
		tt.Frame()
		tt.Frame()
		tt.Frame()
		f, _ := os.Create(out)
		png.Encode(f, tt.Image())
		f.Close()
		d.rows[1] = reworkRow{Commit: d.rows[1].Commit, action: git.Keep, subject: d.rows[1].Subject}
	}

	// The oldest cannot join one below it.
	d.rows[2].action = git.Squash
	tt.Frame()
	wantTexts(t, tt, locales.ReworkNothingBelow())
	d.rows[2].action = git.Keep

	// Three goes under Two, which gets another first line, and One is
	// joined to nothing: it is dropped.
	d.rows[0], d.rows[1] = d.rows[1], d.rows[0]
	d.rows[0].action, d.rows[0].subject = git.Reword, "Two, again"
	d.rows[2].action = git.Drop
	tt.Frame()
	// What comes after the first line is there to change too.
	tt.Frame()
	if !d.rows[0].known || d.rows[0].body != "Its body." {
		t.Fatalf("the rest of the message: %+v", d.rows[0])
	}
	d.rows[0].body = "Its body, again.\n\nAnd more."
	click(t, tt, locales.ReworkStart())
	tt.Frame()
	if a.notice != "" || d.open {
		t.Fatalf("after the rework: notice %q, open %v", a.notice, d.open)
	}
	if got := s.Git("log", "--format=%s", base+"..HEAD"); got != "Two, again\nThree" {
		t.Errorf("the commits are %q", got)
	}
	if got := s.Git("log", "-1", "--format=%b"); got != "Its body, again.\n\nAnd more." {
		t.Errorf("the body is %q", got)
	}

	// It is one step, which undo takes back.
	if last := a.ops.Last(); last == nil || last.Kind != "rebase" {
		t.Fatalf("the step recorded: %+v", last)
	}
	a.Undo()
	tt.Frame()
	if got := s.Git("log", "--format=%s", base+"..HEAD"); got != "Three\nTwo\nOne" {
		t.Errorf("after undo the commits are %q", got)
	}
}
