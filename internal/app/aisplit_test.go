package app

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A model parts what is not committed into commits. It is shown the
// pieces, numbered; what it proposes is shown to be changed, and nothing
// is staged or committed before the user says so. Then each commit has
// its pieces and no more, and what it put in none is left as it was.
func TestAModelPartsChangesIntoCommits(t *testing.T) {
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
	s.Write("debug.txt", "left over\n")
	a, tt := open(t, s)
	var asked []ai.Question
	answer := "```json\n[{\"message\": \"Say where the end is\\n\\nNear it.\", \"pieces\": [3, 4, 9]},\n {\"message\": \"Name the third\", \"pieces\": [2, 3]}, {\"message\": \"Nothing\", \"pieces\": []}]\n```"
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return answer, nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	click(t, tt, "Uncommitted changes")
	tt.Frame()
	click(t, tt, locales.AiSplit())
	tt.Frame()
	d := &a.splitting
	// debug.txt, long.txt twice, new.txt: as git tells them, by path.
	if !d.open || len(d.pieces) != 4 || d.pieces[0].Path != "debug.txt" || d.pieces[3].Path != "new.txt" {
		t.Fatalf("the pieces: %+v", d.pieces)
	}
	wantTexts(t, tt, locales.AiSplitTitle(), "long.txt", locales.AiSplitAt("1"), locales.AiSplitAbout("Gemini"))
	wantTip(t, tt, locales.AiSplitCommit(), locales.OffNoSplit())
	if len(asked) != 0 {
		t.Fatal("asked before it was asked for")
	}
	click(t, tt, locales.AiSplitAsk())
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || d.err != "" || len(d.groups) != 2 {
		t.Fatalf("asked %d times: %q, %+v", len(asked), d.err, d.groups)
	}
	if q := asked[0].User; !strings.Contains(q, "<piece n=\"2\" file=\"long.txt\">\n@@ ") || !strings.Contains(q, "<piece n=\"4\" file=\"new.txt\" change=\"new file\">") || !strings.Contains(q, "+near the end") {
		t.Errorf("the question:\n%s", q)
	}
	// A piece is in the first commit that names it; one named by none is
	// left; a commit of nothing is not one.
	if g := d.groups; g[0].subject != "Say where the end is" || g[0].body != "Near it." || len(g[0].pieces) != 2 || len(g[1].pieces) != 1 || g[1].pieces[0] != 1 {
		t.Fatalf("the commits: %+v", g)
	}
	if len(d.left) != 1 || d.left[0] != 0 {
		t.Fatalf("left: %v", d.left)
	}
	wantTexts(t, tt, locales.AiSplitNumber("1", "2"), locales.AiSplitLeft(), "debug.txt")
	if got := s.Git("rev-parse", "HEAD"); got != base || strings.Contains(s.Git("status", "--porcelain"), "M  ") {
		t.Fatal("something was done before it was said to")
	}
	// The message is the user's to change.
	d.groups[1].subject = "Call the third the third"
	tt.Frame()
	click(t, tt, locales.AiSplitCommit())
	tt.Frame()
	tt.Frame()
	if a.splitting.open {
		t.Fatalf("still open: %q", a.splitting.err)
	}
	if got := s.Git("log", "--format=%B", base+"..HEAD"); got != "Call the third the third\n\nSay where the end is\n\nNear it." {
		t.Errorf("the commits are %q", got)
	}
	if got := s.Git("show", "--format=", "HEAD~1"); !strings.Contains(got, "+near the end") || !strings.Contains(got, "new.txt") || strings.Contains(got, "the third") {
		t.Errorf("the first commit:\n%s", got)
	}
	if got := s.Git("show", "--format=", "HEAD"); !strings.Contains(got, "+the third") || strings.Contains(got, "near the end") || strings.Contains(got, "new.txt") {
		t.Errorf("the second commit:\n%s", got)
	}
	if got := s.Git("status", "--porcelain"); got != "?? debug.txt" {
		t.Errorf("left: %q", got)
	}
	// Each is undone as a commit is.
	a.Undo()
	tt.Frame()
	tt.Frame()
	if got := s.Git("log", "--format=%s", base+"..HEAD"); got != "Say where the end is" {
		t.Errorf("after undoing one: %q", got)
	}
}

// An answer that is not commits is said to be none, and one of what is
// no longer there commits nothing and leaves what was staged staged.
func TestWhatCannotBeSplitIsSaid(t *testing.T) {
	if _, _, ok := split("I would make two commits.", 3); ok {
		t.Error("read commits where there are none")
	}
	if _, _, ok := split("[{\"message\": \"\", \"pieces\": [1]}]", 3); ok {
		t.Error("a commit with no message")
	}
	s := gittest.Sample(t)
	s.Write("one.txt", "1\n")
	s.Write("two.txt", "2\n")
	s.Git("add", "one.txt")
	a, tt := open(t, s)
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) {
			return "[{\"message\": \"Both\", \"pieces\": [1, 2]}]", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	head := s.Git("rev-parse", "HEAD")
	click(t, tt, "Uncommitted changes")
	tt.Frame()
	click(t, tt, locales.AiSplit())
	tt.Frame()
	click(t, tt, locales.AiSplitAsk())
	tt.Frame()
	tt.Frame()
	// A hook that refuses: nothing is committed.
	s.Write(".git/hooks/pre-commit", "#!/bin/sh\necho not today >&2\nexit 1\n")
	if err := os.Chmod(s.Dir+"/.git/hooks/pre-commit", 0o755); err != nil {
		t.Fatal(err)
	}
	click(t, tt, locales.AiSplitCommit())
	tt.Frame()
	tt.Frame()
	d := &a.splitting
	if !d.open || !strings.Contains(d.err, "not today") {
		t.Fatalf("open %v, %q", d.open, d.err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != head {
		t.Error("committed all the same")
	}
	if got := s.Git("status", "--porcelain"); got != "A  one.txt\n?? two.txt" {
		t.Errorf("what was staged: %q", got)
	}
}
