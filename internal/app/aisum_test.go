package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A model writes what a set of commits did, of several chosen in the
// graph or of those made since a tag. Nothing is sent before it is asked
// in the dialog; what it writes shows there, to be copied, and changes
// nothing.
func TestAModelSummarizesCommits(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("One\n\nThe first.", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	head := s.Git("rev-parse", "HEAD")
	a, tt := open(t, s)
	// Not offered before anybody is chosen to be asked.
	if err := tt.RightClick("v1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.MenuSummarizeSince()); err == nil {
		t.Fatal("offered before anybody is chosen")
	}
	tt.Frame()
	var asked []ai.Question
	answer, failing := "- Counts to two\n- Tells the first apart", error(nil)
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, sofar func(string)) (string, error) {
			asked = append(asked, q)
			return answer, failing
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()

	// Of the commits since a tag: all that what is checked out has more.
	choose(t, tt, "v1", locales.MenuSummarizeSince())
	d := &a.summing
	n := len(d.commits)
	if !d.open || n < 3 || d.commits[n-1].message != "Two" || d.commits[n-2].message != "One\n\nThe first." {
		t.Fatalf("since the tag: %+v", d.commits)
	}
	wantTexts(t, tt, locales.AiSummaryTitle(n), "One", "Two", locales.AiSummaryAbout("Gemini"))
	if len(asked) != 0 {
		t.Fatal("asked before it was asked for")
	}
	click(t, tt, locales.AiSummaryClose())
	tt.Frame()
	tt.Frame()
	if a.summing.open {
		t.Fatal("still open")
	}

	// Of commits chosen, in whatever order: the oldest is told first.
	a.picks.Add(head)
	a.picks.Add(s.Git("rev-parse", "HEAD~1"))
	tt.Frame()
	choose(t, tt, "Two", locales.MenuSummarizeMany(2))
	wantTexts(t, tt, locales.AiSummaryTitle(2))
	click(t, tt, locales.AiSummaryWrite())
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || d.busy || d.err != "" || d.text != answer {
		t.Fatalf("asked %d times: %q, %q", len(asked), d.err, d.text)
	}
	q := asked[0].User
	if !strings.Contains(q, "<message>\nOne\n\nThe first.\n</message>\n<message>\nTwo\n</message>") || !strings.Contains(q, "+++ b/one.txt") || !strings.Contains(q, "+++ b/two.txt") {
		t.Errorf("the question:\n%s", q)
	}
	wantTexts(t, tt, "Counts to two", locales.AiSummaryAgain())
	click(t, tt, locales.AiSummaryCopy())
	tt.Frame()
	if tt.Clipboard() != answer {
		t.Errorf("copied %q", tt.Clipboard())
	}
	wantTexts(t, tt, locales.AiSummaryCopied())
	// Nothing of the repository is changed by any of it.
	if got := s.Git("rev-parse", "HEAD"); got != head || s.Git("status", "--porcelain") != "" {
		t.Errorf("the repository changed: %s", got)
	}

	// What goes wrong is said there, in place of what was written.
	failing = errors.New("no")
	click(t, tt, locales.AiSummaryAgain())
	tt.Frame()
	tt.Frame()
	if d.err == "" || d.text != "" {
		t.Errorf("failed: %q, %q", d.err, d.text)
	}
}

// Every message is told, however much the commits change: what they
// change is cut where there is no more room, and it is said.
func TestASummaryOfMuchIsCut(t *testing.T) {
	_, user := summaryQuestion([]string{"One", " Two \n"}, "+a\n", "Traditional Chinese")
	if !strings.Contains(user, "<message>\nOne\n</message>\n<message>\nTwo\n</message>") || !strings.Contains(user, "Write it in Traditional Chinese") || !strings.Contains(user, "<diff>\n+a\n\n</diff>") {
		t.Errorf("the question:\n%s", user)
	}
	s := gittest.Sample(t)
	s.Commit("Much", "much.txt", strings.Repeat("a line of the change\n", aiMostDiff/20+10))
	s.Commit("After it", "after.txt", "1\n")
	a, tt := open(t, s)
	var asked []ai.Question
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return "- Much", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	a.askSummarySince("v1")
	tt.Frame()
	click(t, tt, locales.AiSummaryWrite())
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || !a.summing.cut {
		t.Fatalf("asked %d times, cut %v", len(asked), a.summing.cut)
	}
	if q := asked[0].User; len(q) > aiMostDiff+4000 || !strings.Contains(q, "<message>\nAfter it\n</message>") || strings.Contains(q, "after.txt") || !strings.Contains(q, "the rest was too long") {
		t.Errorf("the question is %d long", len(q))
	}
	wantTexts(t, tt, locales.AiCutSummary())
}
