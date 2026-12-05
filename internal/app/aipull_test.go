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

// A model writes the title and the description of a request being
// opened: told what the branch brings since it left its base, and the
// template set for the repository, it writes where the user does, who
// can have back what they had written.
func TestAModelWritesARequest(t *testing.T) {
	s := gittest.WithRemote(t)
	a, tt := open(t, s)
	a.Go = func(f func()) { f() }
	var asked []ai.Question
	answer, fails := "# Read the remote\n\n## What\n- remote.txt", error(nil)
	a.AI = &AI{
		Key: func(vendor string) string { return "k" },
		Ask: func(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
			asked = append(asked, q)
			if fails != nil {
				return "", fails
			}
			sofar("Read the")
			return answer, nil
		},
	}
	a.askPull("topic/remote-only", false)
	tt.Frame()
	// Nobody is set: it leads to where one is.
	wantTip(t, tt, locales.AiWrite(), locales.AiUnsetHint())
	a.Settings.AIVendor, a.Settings.AIModel, a.Settings.AILanguage = "gemini", "flash", "zh-Hant"
	a.setRepo(settings.Repo{PullTemplate: "## What"})
	d := &a.drafting
	was := d.title
	d.body.set("mine")
	tt.Frame()
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || d.title != "Read the remote" || d.body.text() != "## What\n- remote.txt" || d.aiWriting {
		t.Fatalf("asked %d times: %q, %q", len(asked), d.title, d.body.text())
	}
	for _, part := range []string{"the branch topic/remote-only into main", "<template>\n## What\n</template>", "remote.txt", "Write both in Traditional Chinese", "Never invent a ticket", "<message>"} {
		if !strings.Contains(asked[0].User, part) {
			t.Errorf("the question has no %q:\n%s", part, asked[0].User)
		}
	}
	wantTexts(t, tt, locales.AiPutBack())
	click(t, tt, locales.AiPutBack())
	tt.Frame()
	if d.title != was || d.body.text() != "mine" {
		t.Errorf("put back: %q, %q", d.title, d.body.text())
	}
	// Refused, both are as they were, and why is said.
	fails = &ai.Error{Kind: ai.ErrBusy, Said: "busy"}
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	if d.title != was || d.body.text() != "mine" {
		t.Errorf("refused: %q, %q", d.title, d.body.text())
	}
	wantTexts(t, tt, locales.AiErrBusy())

	// The settings of the repository have the template.
	d.open = false
	tt.Frame()
	click(t, tt, locales.RepoSettingsButton())
	tt.Frame()
	a.repoSettingsTab = repoAI
	tt.Frame()
	wantTexts(t, tt, locales.RepoPullTemplate(a.pullKind()), locales.RepoPullTemplateHint(a.pullKind()))
}

// What a model wrote of a request is parted into its title and the
// rest, whatever it put before the title.
func TestTheTitleOfWhatAModelWrote(t *testing.T) {
	for in, want := range map[string][2]string{
		"Fix it\n\nBecause.\n":             {"Fix it", "Because."},
		"## Fix it\nBecause.":              {"Fix it", "Because."},
		"Title: Fix it":                    {"Fix it", ""},
		"```\nFix it\n\n- one\n- two\n```": {"Fix it", "- one\n- two"},
		"":                                 {"", ""},
	} {
		if title, body := titled(in); title != want[0] || body != want[1] {
			t.Errorf("%q is %q and %q", in, title, body)
		}
	}
	if _, user, cut := pullQuestion(strings.Repeat("+a line\n", aiMostDiff/8+10), "b", "main", "", nil, ""); !cut || !strings.Contains(user, "the language the commit messages") {
		t.Errorf("cut %v", cut)
	}
}
