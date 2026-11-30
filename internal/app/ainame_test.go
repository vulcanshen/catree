package app

import (
	"context"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A model names the branch that is to hold what is not committed: told
// the changes and how the other branches are named, it writes the name
// where the user does. There is nothing to name one after elsewhere.
func TestAModelNamesABranch(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	var asked []ai.Question
	answer := "`fix/retry upload`\nBecause it retries."
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return answer, nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	a.askNewBranch(a.head)
	tt.Frame()
	// Nothing is changed: nothing to name it after, and it says so.
	wantTip(t, tt, locales.AiName(), locales.OffNothingToName())
	if tt.Click(locales.AiName()); len(asked) != 0 {
		t.Fatal("asked with nothing to tell")
	}
	a.dialog.open = false
	s.Write("README.md", "# Sample\n\nRetries the upload.\n")
	a.Load()
	a.askNewBranch(a.head)
	tt.Frame()
	click(t, tt, locales.AiName())
	tt.Frame()
	d := &a.dialog
	if len(asked) != 1 || d.name != "fix/retry-upload" || d.aiAsking || d.err != "" {
		t.Fatalf("asked %d times: %q, %q", len(asked), d.name, d.err)
	}
	for _, part := range []string{"<branches>\nfeature\nmain\n</branches>", "README.md", "+Retries the upload.", "Never invent a ticket"} {
		if !strings.Contains(asked[0].User, part) {
			t.Errorf("the question has no %q:\n%s", part, asked[0].User)
		}
	}
	// What git would refuse as a name is not written there.
	d.name, answer = "mine", "a..b"
	click(t, tt, locales.AiName())
	tt.Frame()
	if d.name != "mine" {
		t.Errorf("named %q", d.name)
	}
	wantTexts(t, tt, locales.AiNameUnusable())
	// Not of a commit that is not where the changes are, nor of a tag.
	d.open = false
	a.askNewBranch(s.Git("rev-parse", "HEAD^"))
	tt.Frame()
	wantTip(t, tt, locales.AiName(), locales.OffNothingToName())
	d.open = false
	a.askNewTag(a.head)
	tt.Frame()
	if tt.HasText(locales.AiName()) {
		t.Error("a model is offered to name a tag")
	}
}

// A model writes the one message of commits joined into one: it becomes
// the message of the one they join, to be changed, and the others are
// joined without theirs.
func TestAModelWritesTheMessageOfCommitsJoined(t *testing.T) {
	s := gittest.Sample(t)
	base := s.Git("rev-parse", "HEAD")
	s.Commit("One\n\nThe first.", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	s.Commit("Three", "three.txt", "3\n")
	a, tt := open(t, s)
	var asked []ai.Question
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return "Count to three\n\nOne, two and three.", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	choose(t, tt, "One", locales.MenuRework())
	d := &a.reworking
	tt.Frame()
	// There whether anything is joined or not, so that nothing moves
	// when something is: off, and saying why.
	wantTip(t, tt, locales.AiJoined(), locales.OffNothingJoined())
	if tt.Click(locales.AiJoined()); len(asked) != 0 {
		t.Fatal("asked where nothing is joined")
	}
	// Three is joined with its message, Two without: only the first is
	// told to the model with One.
	d.rows[0].action, d.rows[1].action = git.Squash, git.Fixup
	tt.Frame()
	click(t, tt, locales.AiJoined())
	tt.Frame()
	if len(asked) != 1 || d.aiBusy || d.aiErr != "" {
		t.Fatalf("asked %d times, %q", len(asked), d.aiErr)
	}
	if !strings.Contains(asked[0].User, "<message>\nOne\n\nThe first.\n</message>\n<message>\nThree\n</message>") || strings.Contains(asked[0].User, "<message>\nTwo") || !strings.Contains(asked[0].User, "+++ b/three.txt") || !strings.Contains(asked[0].User, "+++ b/two.txt") {
		t.Errorf("the question:\n%s", asked[0].User)
	}
	// Shown under the commits, and nothing of them changed, until taken.
	if len(d.aiGot) != 1 || d.rows[2].action != git.Keep || d.rows[0].action != git.Squash {
		t.Fatalf("before it is taken: %+v, %s", d.aiGot, d.rows[2].action)
	}
	wantTexts(t, tt, locales.AiJoinedGot(), locales.AiJoinedFor(2, "One"), "Count to three", "One, two and three.")
	click(t, tt, locales.AiConflictLeave())
	tt.Frame()
	if len(d.aiGot) != 0 || d.rows[2].action != git.Keep {
		t.Fatalf("left: %+v", d.aiGot)
	}
	click(t, tt, locales.AiJoined())
	tt.Frame()
	click(t, tt, locales.AiConflictTake())
	tt.Frame()
	if r := d.rows[2]; r.action != git.Reword || r.subject != "Count to three" || r.body != "One, two and three." || !r.known {
		t.Fatalf("the row: %+v", r)
	}
	if d.rows[0].action != git.Fixup || d.rows[1].action != git.Fixup {
		t.Errorf("the others: %s, %s", d.rows[0].action, d.rows[1].action)
	}
	click(t, tt, locales.ReworkStart())
	tt.Frame()
	if got := s.Git("log", "--format=%B", base+"..HEAD"); got != "Count to three\n\nOne, two and three." {
		t.Errorf("the commits are %q", got)
	}
	if got := s.Git("show", "--stat", "--format=", "HEAD"); !strings.Contains(got, "one.txt") || !strings.Contains(got, "three.txt") {
		t.Errorf("the commit has %q", got)
	}
}
