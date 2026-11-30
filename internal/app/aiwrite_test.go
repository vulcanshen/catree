package app

import (
	"context"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// A model writes the commit message of what is staged, when somebody is
// chosen and the repository is not kept from them: told the format set
// for the repository and the messages of the commits before, it writes
// where the user does, who can have back what they had written.
func TestAModelWritesTheCommitMessage(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\n")
	s.Git("add", "NOTES.txt")
	a, tt := open(t, s)
	a.Go = func(f func()) { f() }
	var asked []ai.Question
	answer, fails := "```\nfeat(notes): add a fourth\n```", error(nil)
	a.AI = &AI{
		Key: func(vendor string) string { return "k-" + vendor },
		Ask: func(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
			asked = append(asked, q)
			if fails != nil {
				return "", fails
			}
			sofar("feat(notes)")
			return answer, nil
		},
	}
	tt.Frame()
	click(t, tt, locales.WipTitle())
	tt.Frame()
	wantTexts(t, tt, locales.CommitButton())
	// Nobody is chosen: nothing of it shows.
	if tt.HasText(locales.AiWrite()) {
		t.Fatal("it is offered before anybody is chosen")
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	wantTexts(t, tt, locales.AiWrite())
	wantTip(t, tt, locales.AiWrite(), locales.AiWriteTooltip("Gemini"))

	// The settings of the repository are of what a model does in it, a
	// page for each thing it writes: there is nothing to turn on, for a
	// model is asked wherever somebody is chosen.
	click(t, tt, locales.RepoSettingsButton())
	tt.Frame()
	wantTexts(t, tt, locales.RepoSettingsTitle(a.repo.Dir[strings.LastIndexByte(a.repo.Dir, '/')+1:]), locales.AiSends("Gemini"), locales.RepoAiLanguageApp(), locales.RepoTabCommit(), locales.RepoTabReview())
	if tt.HasText(locales.RepoCommitFormatHint()) {
		t.Error("the page of commits shows before it is chosen")
	}
	click(t, tt, locales.RepoTabCommit())
	tt.Frame()
	wantTexts(t, tt, locales.RepoCommitFormat(), locales.RepoCommitFormatHint())
	click(t, tt, locales.RepoTabReview())
	tt.Frame()
	wantTexts(t, tt, locales.RepoReviewRules())
	click(t, tt, locales.SettingsDone())
	tt.Frame()
	a.setRepo(settings.Repo{CommitFormat: "type(scope): summary"})
	tt.Frame()

	// What the user had written stays until the model answers, and can be
	// had back after.
	a.message = "mine"
	tt.Frame()
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || a.message != "feat(notes): add a fourth" || a.aiWriting {
		t.Fatalf("asked %d times, the message is %q", len(asked), a.message)
	}
	q := asked[0]
	if q.Base != "https://generativelanguage.googleapis.com/v1beta/openai" || q.Key != "k-gemini" || q.Model != "flash" {
		t.Errorf("asked of %+v", q)
	}
	for _, part := range []string{"<format>\ntype(scope): summary\n</format>", "<message>\nMerge feature\n</message>", "+four", "NOTES.txt", "Branch: main\n", "Never invent a ticket"} {
		if !strings.Contains(q.User, part) {
			t.Errorf("the question has no %q:\n%s", part, q.User)
		}
	}
	wantTexts(t, tt, locales.AiPutBack())
	click(t, tt, locales.AiPutBack())
	tt.Frame()
	if a.message != "mine" || tt.HasText(locales.AiPutBack()) {
		t.Errorf("put back: %q", a.message)
	}

	// Refused, what was written is as it was, and why is said.
	fails = &ai.Error{Kind: ai.ErrQuota, Said: "quota"}
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if a.message != "mine" {
		t.Errorf("refused, the message is %q", a.message)
	}
	wantTexts(t, tt, locales.AiErrQuota())

	// With no format, it is told to write as the commits before, and with
	// nothing staged it is not asked.
	fails = nil
	a.setRepo(settings.Repo{})
	if len(a.Settings.Repos) != 0 {
		t.Errorf("a repository with nothing set is kept: %+v", a.Settings.Repos)
	}
	tt.Frame()
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	if q := asked[len(asked)-1]; strings.Contains(q.User, "<format>") || !strings.Contains(q.User, "in the language the recent commit messages") {
		t.Errorf("with no format:\n%s", q.User)
	}
	// What is set for the repository comes before what is set for all.
	a.Settings.AILanguage = "zh-Hant"
	a.setRepo(settings.Repo{AILanguage: "en"})
	if got := a.aiLanguage(); got != "English" {
		t.Errorf("set to English for the repository: %q", got)
	}
	a.setRepo(settings.Repo{})
	if got := a.aiLanguage(); !strings.HasPrefix(got, "Traditional Chinese") {
		t.Errorf("as every repository: %q", got)
	}
	// The language is the one set, or the one the app shows: whatever
	// the commits before are written in.
	for set, told := range map[string]string{"zh-Hant": "Write the message in Traditional Chinese", "ja": "Write the message in Japanese", settings.AILanguageApp: "Write the message in English", "xx": "in the language the recent commit messages"} {
		a.Settings.AILanguage = set
		tt.Frame()
		click(t, tt, locales.AiWrite())
		tt.Frame()
		tt.Frame()
		if q := asked[len(asked)-1]; !strings.Contains(q.User, told) {
			t.Errorf("set to %s:\n%s", set, q.User)
		}
	}
	a.Settings.AILanguage = ""
	s.Git("reset", "-q")
	a.Refresh()
	tt.Frame()
	tt.Frame()
	n := len(asked)
	if tt.Click(locales.AiWrite()) == nil {
		tt.Frame()
	}
	if len(asked) != n {
		t.Error("asked with nothing staged")
	}
	if got := a.noMessageFromAI(); got != locales.OffNothingStaged() {
		t.Errorf("with nothing staged, it is off because %q", got)
	}
}

// What is staged is sent as far as a model reads, and said to go on;
// what a model wrote has no fence around it.
func TestTheQuestionOfACommitMessage(t *testing.T) {
	long := strings.Repeat("+a line of the change\n", aiMostDiff/22+10)
	_, user, cut := commitQuestion(long, "", "", nil, "")
	if !cut || len(user) > aiMostDiff+2000 || !strings.Contains(user, "the rest was too long") || strings.Contains(user, "Recent commit messages") {
		t.Errorf("cut %v, %d long", cut, len(user))
	}
	if _, _, cut := commitQuestion("+short\n", "main", "", []string{"One"}, " "); cut {
		t.Error("a short one is cut")
	}
	for in, want := range map[string]string{"```\nFix it\n\nBecause.\n```": "Fix it\n\nBecause.", "```text\nFix it\n```\n": "Fix it", " Fix it\n": "Fix it", "Use ``` here": "Use ``` here", "```": "```"} {
		if got := unfenced(in); got != want {
			t.Errorf("%q without its fence is %q", in, got)
		}
	}
}
