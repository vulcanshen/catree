package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// Those set are asked in order: when one does not answer, the next is,
// from the start, with its own key; what failed is kept in the log, and
// that another answered is said. One that was not checked is not asked.
func TestTheNextIsAskedWhenOneDoesNotAnswer(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Go = func(f func()) { f() }
	a.Log = applog.Open("")
	gemini, _ := ai.VendorOf("gemini")
	claude, _ := ai.VendorOf("claude")
	var asked []string
	answers := map[string]func(ctx context.Context, sofar func(string)) (string, error){}
	a.AI = &AI{
		Key: func(id string) string { return "k-" + id },
		Ask: func(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
			asked = append(asked, q.Base+" "+q.Model+" "+q.Key+" "+q.User)
			return answers[q.Base](ctx, sofar)
		},
	}
	a.Settings.AIServices = []settings.AIService{
		{ID: "one", Vendor: "gemini", Model: "flash", Verified: true},
		{ID: "never", Vendor: "chatgpt", Model: "mini"},
		{ID: "two", Vendor: "claude", Model: "opus", Verified: true},
	}
	tt.Frame()
	ask := func(ctx context.Context) (string, error, []string) {
		asked = nil
		var heard []string
		q := a.aiQuestion()
		q.User = "what changed"
		text, err := a.ask(ctx, q, func(all string) { heard = append(heard, all) })
		tt.Frame()
		return text, err, heard
	}

	// The first answers: nobody else is asked, and nothing is said.
	answers[gemini.Base] = func(_ context.Context, sofar func(string)) (string, error) {
		sofar("from the")
		return "from the first", nil
	}
	answers[claude.Base] = func(_ context.Context, sofar func(string)) (string, error) {
		sofar("from the second")
		return "from the second", nil
	}
	text, err, heard := ask(context.Background())
	if err != nil || text != "from the first" || len(asked) != 1 || a.aiSwitched != "" || a.Log.Len() != 0 {
		t.Fatalf("%q, %v, asked %q, said %q", text, err, asked, a.aiSwitched)
	}

	// The first runs out after it began to write: the second is asked,
	// what the first wrote is dropped, and it is said.
	answers[gemini.Base] = func(_ context.Context, sofar func(string)) (string, error) {
		sofar("half of")
		return "", &ai.Error{Kind: ai.ErrQuota, Said: "no quota", Status: 429}
	}
	text, err, heard = ask(context.Background())
	want := []string{gemini.Base + " flash k-one what changed", claude.Base + " opus k-two what changed"}
	if err != nil || text != "from the second" || !slices.Equal(asked, want) {
		t.Fatalf("%q, %v, asked %q", text, err, asked)
	}
	if !slices.Equal(heard, []string{"half of", "", "from the second"}) {
		t.Errorf("heard %q", heard)
	}
	if a.aiSwitched != locales.AiSwitched("Claude") {
		t.Errorf("said %q", a.aiSwitched)
	}
	wantTexts(t, tt, locales.AiSwitched("Claude"), locales.AiSwitchedWhy())
	if got := a.Log.Entries(); len(got) != 1 || got[0].Vendor != "gemini" || got[0].Reason != "quota" || got[0].Model != "flash" {
		t.Fatalf("kept %+v", got)
	}
	// The way to why opens the log.
	click(t, tt, locales.AiSwitchedWhy())
	tt.Frame()
	if !a.settingsUI || a.settingsTab != settingsLog || a.aiSwitched != "" {
		t.Errorf("the log is not shown: %v, page %d, %q", a.settingsUI, a.settingsTab, a.aiSwitched)
	}
	a.settingsUI = false
	a.Log.Clear()

	// One that says nothing for too long is given up, as one that
	// refuses.
	a.Settings.AIServices[0].Timeout = 1
	answers[gemini.Base] = func(ctx context.Context, sofar func(string)) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	began := time.Now()
	text, err, _ = ask(context.Background())
	if err != nil || text != "from the second" || len(asked) != 2 || time.Since(began) > 10*time.Second {
		t.Fatalf("%q, %v, asked %q", text, err, asked)
	}
	if got := a.Log.Entries(); len(got) != 1 || got[0].Reason != "timeout" {
		t.Fatalf("kept %+v", got)
	}
	a.Settings.AIServices[0].Timeout = 0
	a.Log.Clear()

	// More than a model reads: the next would refuse it too, and is not
	// asked.
	answers[gemini.Base] = func(context.Context, func(string)) (string, error) {
		return "", &ai.Error{Kind: ai.ErrLarge, Said: "too long"}
	}
	if _, err, _ := ask(context.Background()); !errors.Is(err, ai.ErrLarge) || len(asked) != 1 {
		t.Fatalf("%v, asked %q", err, asked)
	}
	a.Log.Clear()

	// Stopped by the user while the first is asked: nobody else is, and
	// nothing failed.
	ctx, cancel := context.WithCancel(context.Background())
	answers[gemini.Base] = func(ctx context.Context, _ func(string)) (string, error) {
		cancel()
		return "", ctx.Err()
	}
	if _, err, _ := ask(ctx); err == nil || len(asked) != 1 || a.Log.Len() != 0 {
		t.Fatalf("%v, asked %q, kept %d", err, asked, a.Log.Len())
	}

	// Nobody answers: the last of the reasons is told, and each is kept.
	answers[gemini.Base] = func(context.Context, func(string)) (string, error) { return "", errors.New("no route to host") }
	answers[claude.Base] = func(context.Context, func(string)) (string, error) {
		return "", &ai.Error{Kind: ai.ErrKey, Said: "invalid x-api-key", Status: 401}
	}
	_, err, _ = ask(context.Background())
	if !errors.Is(err, ai.ErrKey) || len(asked) != 2 {
		t.Fatalf("%v, asked %q", err, asked)
	}
	if got := a.Log.Entries(); len(got) != 2 || got[0].Reason != "network" || got[1].Reason != "key" || got[1].Code != 401 {
		t.Fatalf("kept %+v", got)
	}
}

// What asks a model shows wherever one could be asked: off while none is
// to be, where it does nothing and says so; leading to where one is set
// while none that answered is; and asking once one is.
func TestWhatAsksAModelShowsWhetherOneCanBeAskedOrNot(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "one\ntwo\n")
	s.Git("add", "NOTES.txt")
	a, tt := open(t, s)
	a.Go = func(f func()) { f() }
	asked := 0
	a.AI = &AI{
		Key: func(id string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) {
			asked++
			return "Add the notes", nil
		},
	}
	tt.Frame()
	click(t, tt, locales.WipTitle())
	tt.Frame()

	// Nobody is set: the button is there, and leads to where one is.
	wantTexts(t, tt, locales.AiWrite())
	wantTip(t, tt, locales.AiWrite(), locales.AiUnsetHint())
	click(t, tt, locales.AiWrite())
	tt.Frame()
	if asked != 0 || !a.settingsUI || a.settingsTab != settingsAI {
		t.Fatalf("asked %d times, settings %v at %d", asked, a.settingsUI, a.settingsTab)
	}
	a.settingsUI = false
	tt.Frame()

	// One is set, but did not answer when tried: as nobody.
	a.Settings.AIServices = []settings.AIService{{ID: "one", Vendor: "gemini", Model: "flash"}}
	tt.Frame()
	if a.aiState() != aiUnset {
		t.Errorf("with one not checked, the state is %d", a.aiState())
	}

	// None is to be asked: off, it does nothing.
	a.Settings.AIServices[0].Verified = true
	a.Settings.AIOff = true
	tt.Frame()
	wantTip(t, tt, locales.AiWrite(), locales.AiOffHint())
	click(t, tt, locales.AiWrite())
	tt.Frame()
	if asked != 0 || a.settingsUI {
		t.Fatalf("off, it asked %d times or opened the settings: %v", asked, a.settingsUI)
	}

	// One that answered is set: it is asked.
	a.Settings.AIOff = false
	tt.Frame()
	if tip := locales.AiWriteTooltip("Gemini"); !strings.Contains(tip, "Gemini") {
		t.Fatal(tip)
	}
	wantTip(t, tt, locales.AiWrite(), locales.AiWriteTooltip("Gemini"))
	click(t, tt, locales.AiWrite())
	tt.Frame()
	tt.Frame()
	if asked != 1 || a.message != "Add the notes" {
		t.Errorf("asked %d times, the message is %q", asked, a.message)
	}
}
