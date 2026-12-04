package app

import (
	"context"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/conflict"
	"github.com/vulcanshen/catree/locales"
)

// A model is asked what a conflict is to become: what it answers shows
// under the conflict with why, and is taken as if typed, or left. It
// picks nothing by itself, and the file is written when the user says.
func TestAModelSuggestsWhatAConflictBecomes(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	if tt.HasText(locales.AiConflict()) {
		t.Fatal("a model is offered before anybody is chosen")
	}
	var asked []ai.Question
	answer, fails := "<why>\nBoth titles say something.\n</why>\n<result>\n# Sample and other\n</result>", error(nil)
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return answer, fails
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	click(t, tt, locales.AiConflict())
	tt.Frame()
	r := a.resolve
	if len(asked) != 1 || !r.ai[0].has || r.typing[0] || r.picked() != 0 {
		t.Fatalf("asked %d times: %+v, typing %v", len(asked), r.ai[0], r.typing[0])
	}
	for _, part := range []string{"in the file README.md", "<ours>\n# Sample, and more\n</ours>", "# Other", "(clash)", "Write what is in <why> in English"} {
		if !strings.Contains(asked[0].User, part) {
			t.Errorf("the question has no %q:\n%s", part, asked[0].User)
		}
	}
	wantTexts(t, tt, locales.AiConflictGot(), "Both titles say something.", "# Sample and other", locales.AiConflictTake(), locales.AiConflictLeave())
	// Left, nothing of it stays.
	click(t, tt, locales.AiConflictLeave())
	tt.Frame()
	if r.ai[0].has || r.typing[0] || tt.HasText("Both titles say something.") {
		t.Fatalf("left: %+v", r.ai[0])
	}
	// Taken, it is as typed: to be changed still, and saved by the user.
	click(t, tt, locales.AiConflict())
	tt.Frame()
	click(t, tt, locales.AiConflictTake())
	tt.Frame()
	if !r.typing[0] || r.typed[0] != "# Sample and other" || r.ai[0].has {
		t.Fatalf("taken: typing %v, %q", r.typing[0], r.typed[0])
	}
	if got := read(t, s, "README.md"); !strings.Contains(got, "<<<<<<<") {
		t.Errorf("the file was written before the user said: %q", got)
	}
	wantTexts(t, tt, locales.ConflictTyped(), locales.ConflictProgress(1, 1))
	// What cannot be read, or is refused, is said, and nothing is offered.
	answer = "I would keep both."
	click(t, tt, locales.AiConflict())
	tt.Frame()
	wantTexts(t, tt, locales.AiConflictUnreadable())
	fails = &ai.Error{Kind: ai.ErrBusy, Said: "busy"}
	click(t, tt, locales.AiConflict())
	tt.Frame()
	wantTexts(t, tt, locales.AiErrBusy())
	if tt.HasText(locales.AiConflictTake()) {
		t.Error("something is offered of an answer that did not come")
	}
	click(t, tt, locales.ConflictSave())
	tt.Frame()
	if got := read(t, s, "README.md"); got != "# Sample and other\n" {
		t.Errorf("the file has %q", got)
	}
}

// What a model answered of a conflict is read whatever it put around it,
// and not at all with the marks of a conflict left in.
func TestWhatAModelAnsweredOfAConflict(t *testing.T) {
	for in, want := range map[string][2]string{
		"<why>Because.</why>\n<result>\n\ta := 1\n\tb := 2\n</result>": {"\ta := 1\n\tb := 2", "Because."},
		"Sure!\n<result>\n```go\nx()\n```\n</result>\nDone.":           {"x()", ""},
		"<why>Both go.</why><result>\n</result>":                       {"", "Both go."},
		"<result>\nTitle\n=======\n</result>":                          {"Title\n=======", ""},
		"<result>\n<<<<<<< HEAD\na\n=======\nb\n>>>>>>> x\n</result>":  {"!", ""},
		"keep ours": {"!", ""},
	} {
		lines, why, ok := conflictAnswer(in)
		if want[0] == "!" {
			if ok {
				t.Errorf("%q is read: %q", in, lines)
			}
			continue
		}
		if !ok || lines != want[0] || why != want[1] {
			t.Errorf("%q is %q, %q, %v", in, lines, why, ok)
		}
	}
	_, user := conflictQuestion("a.go", strings.Repeat("b\n", 100)+"last\n", "first\n"+strings.Repeat("a\n", 100), conflict.Block{Ours: "o\n", Theirs: "t\n"}, "the current branch", "the other side", "Japanese")
	if strings.Count(user, "b\n") != aiMostAround-1 || !strings.Contains(user, "last\n</before>") || !strings.Contains(user, "<after>\nfirst\n") || !strings.Contains(user, "the other side") || !strings.Contains(user, "in Japanese") {
		t.Errorf("the question:\n%s", user)
	}
}
