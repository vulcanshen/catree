package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// Who is asked for text is set in the preferences, by the name people
// know: one is added to the list, a key is pasted and kept, the models
// of its vendor are listed, one is chosen and tried, and it is asked
// from then on if it answered. What leaves the computer is said there.
func TestThePageOfAI(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Go = func(f func()) { f() }
	keys := map[string]string{}
	var listed, tried []string
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	a.AI = &AI{
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			tried = append(tried, q.Model)
			switch q.Model {
			case "small":
				return "", &ai.Error{Kind: ai.ErrModel, Said: "no longer available"}
			case "busy":
				return "", &ai.Error{Kind: ai.ErrBusy, Said: "high demand"}
			case "odd":
				return "", &ai.Error{Said: "something else"}
			}
			return "OK", nil
		},
		Key: func(id string) string { return keys[id] },
		Save: func(id, key string) error {
			if key == "" {
				delete(keys, id)
			} else {
				keys[id] = key
			}
			return nil
		},
		Models: func(base, key string) ([]string, error) {
			listed = append(listed, base+" "+key)
			switch key {
			case "wrong":
				return nil, &ai.Error{Kind: ai.ErrKey, Said: "Incorrect API key"}
			case "":
				return []string{"llama"}, nil
			}
			return []string{"small", "large"}, nil
		},
	}
	if a.aiReady() || a.aiState() != aiUnset {
		t.Error("a model can be asked before anybody is set")
	}
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAi())
	tt.Frame()
	wantTexts(t, tt, locales.AiAbout(), locales.AiOn(), locales.AiOnHint(), locales.AiServicesAbout(), locales.AiServiceAdd(),
		locales.AiLanguage(), locales.AiLanguageHint())
	if tt.HasText(locales.AiKey()) || tt.HasText(locales.AiVendorChoose()) {
		t.Error("with nobody set, it asks for a key or a vendor")
	}

	// One more to ask: it is in the list, not checked, and open.
	click(t, tt, locales.AiServiceAdd())
	tt.Frame()
	if len(a.Settings.AIServices) != 1 || a.AI.edit != a.Settings.AIServices[0].ID || a.AI.edit == "" {
		t.Fatalf("added: %+v, open %q", a.Settings.AIServices, a.AI.edit)
	}
	one := a.Settings.AIServices[0].ID
	// It takes the page, with the way back to the list.
	wantTexts(t, tt, locales.AiServiceNth("1"), locales.AiVendor(), locales.AiVendorChoose())
	if tt.HasText(locales.AiServicesAbout()) {
		t.Error("the list shows under the one being set")
	}
	click(t, tt, "‹ "+locales.AiServiceShut())
	tt.Frame()
	wantTexts(t, tt, locales.AiServiceNew(), locales.AiServiceNoModel(), locales.AiServiceUnverified(), locales.AiServicesAbout())
	click(t, tt, locales.AiServiceEdit())
	tt.Frame()

	// Gemini: what is sent is said, a key is asked for, and no model is
	// listed before there is one.
	a.aiService(one).Vendor = "gemini"
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, "Gemini", locales.AiSends("Gemini"), locales.AiKeyGet("Gemini"), locales.AiKeyHint(), locales.AiModelNeedsKey(),
		locales.AiTimeout(), locales.AiTimeoutSeconds("60"))
	if len(listed) != 0 {
		t.Errorf("the models were asked for without a key: %q", listed)
	}
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	click(t, tt, locales.AiKeyGet("Gemini"))
	if want := []string{"https://aistudio.google.com/apikey"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q", opened)
	}
	// A key that is refused is said so, in plain words.
	a.AI.input = " wrong "
	tt.Frame()
	click(t, tt, locales.AccountSave())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	// It is not kept, and stays where it was pasted, to be put right.
	wantTexts(t, tt, locales.AiErrKey(), locales.AiModelNeedsKey())
	if tt.HasText(locales.AiModelsAgain()) {
		t.Error("with a key refused, it asks for a model")
	}
	if len(keys) != 0 || a.AI.has || a.AI.input != " wrong " || tt.HasText(locales.AiKeyKept()) {
		t.Fatalf("refused, it is kept: %q, pasted %q", keys, a.AI.input)
	}
	a.AI.input = "good"
	tt.Frame()
	click(t, tt, locales.AccountSave())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	// The key is kept under the one it is of, not under its vendor: two
	// of a vendor have a key each.
	if keys[one] != "good" || len(keys) != 1 || a.AI.input != "" || !slices.Equal(a.AI.models, []string{"small", "large"}) {
		t.Fatalf("kept %q, listing %q", keys, a.AI.models)
	}
	wantTexts(t, tt, locales.AiKeyKept(), locales.AiModelsAgain())
	if last := listed[len(listed)-1]; last != "https://generativelanguage.googleapis.com/v1beta/openai good" {
		t.Errorf("listed: %q", listed)
	}

	// A model chosen is not asked before it answered when tried.
	a.aiService(one).Model = "large"
	tt.Frame()
	if a.aiReady() {
		t.Error("a model can be asked before it was tried")
	}
	wantTexts(t, tt, locales.AiModelTry())
	click(t, tt, locales.AiModelTry())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.AiModelAnswers())
	if !a.aiReady() || !a.aiService(one).Verified || !saved[len(saved)-1].AIServices[0].Verified {
		t.Errorf("tried and answered, it is not asked: %+v", a.Settings.AIServices)
	}
	// One that is refused stays chosen and on the list, with why, and is
	// not asked.
	for model, why := range map[string]string{"small": locales.AiErrModel("no longer available"), "busy": locales.AiErrBusy(), "odd": locales.AiErrSaid("something else")} {
		a.aiService(one).Model = model
		a.aiTry()
		tt.Frame()
		if a.aiService(one).Model != model || !slices.Equal(a.AI.models, []string{"small", "large"}) {
			t.Errorf("%s, refused: chosen %q of %q", model, a.aiService(one).Model, a.AI.models)
		}
		wantTexts(t, tt, why)
		if tt.HasText(locales.AiModelAnswers()) || a.aiReady() {
			t.Errorf("%s is said to answer, or is asked", model)
		}
	}
	if len(tried) != 4 || tried[0] != "large" {
		t.Errorf("tried %q", tried)
	}
	a.aiService(one).Model = "large"
	a.aiTry()
	tt.Frame()

	// In the list, it is said to have answered.
	a.aiEdit(one)
	tt.Frame()
	wantTexts(t, tt, "Gemini", "large", "✓ "+locales.AiServiceVerified())

	// A model on this computer, after it: nothing leaves it, it has an
	// address and no key.
	click(t, tt, locales.AiServiceAdd())
	tt.Frame()
	two := a.Settings.AIServices[1].ID
	if a.AI.edit != two || two == one {
		t.Fatalf("the second is %q, open %q", two, a.AI.edit)
	}
	a.aiService(two).Vendor = ai.Local
	tt.Frame()
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.AiSendsNothing(), locales.AiAddress(), locales.AiModelsAgain())
	if tt.HasText(locales.AiKey()) {
		t.Error("a model on this computer asks for a key")
	}
	if last := listed[len(listed)-1]; last != "http://localhost:11434/v1 " {
		t.Errorf("listed: %q", listed)
	}
	a.aiService(two).Base = "http://localhost:1234/v1"
	tt.Frame()
	click(t, tt, locales.AiModelsAgain())
	tt.Frame()
	tt.Frame()
	if last := listed[len(listed)-1]; last != "http://localhost:1234/v1 " {
		t.Errorf("listed again: %q", listed)
	}
	a.aiService(two).Model = "llama"
	a.aiTry()
	a.aiEdit(two)
	tt.Frame()
	if got := a.aiUsable(); len(got) != 2 || got[0].ID != one || got[1].ID != two {
		t.Fatalf("asked: %+v", got)
	}
	// Who a question may go to is named in the order they are tried in.
	if v := a.aiVendor(); v.Name != "Gemini, "+locales.AiLocal() || v.Local {
		t.Errorf("named %+v", v)
	}

	// The order is the order they are tried in.
	a.aiMove(0, 1)
	tt.Frame()
	if got := a.aiUsable(); got[0].ID != two || got[1].ID != one || saved[len(saved)-1].AIServices[0].ID != two {
		t.Errorf("moved: %+v", got)
	}

	// No more than so many.
	for len(a.Settings.AIServices) < settings.MaxAIServices {
		a.aiAdd()
	}
	a.aiEdit(a.AI.edit)
	tt.Frame()
	a.aiAdd()
	if len(a.Settings.AIServices) != settings.MaxAIServices {
		t.Errorf("%d are set", len(a.Settings.AIServices))
	}
	wantTip(t, tt, locales.AiServiceAdd(), locales.AiServicesFull("5"))

	// Taken away, its key is forgotten.
	a.aiRemove(one)
	tt.Frame()
	if _, kept := keys[one]; kept || a.aiService(one) != nil || len(a.Settings.AIServices) != settings.MaxAIServices-1 {
		t.Errorf("removed: keys %q, set %+v", keys, a.Settings.AIServices)
	}

	// Said not to be used, none is asked, whoever is set.
	click(t, tt, locales.AiOn())
	tt.Frame()
	if !a.Settings.AIOff || a.aiState() != aiOff || a.aiReady() || !saved[len(saved)-1].AIOff {
		t.Errorf("off: %v, state %d", a.Settings.AIOff, a.aiState())
	}
	click(t, tt, locales.AiOn())
	tt.Frame()
	if a.Settings.AIOff || !a.aiReady() {
		t.Errorf("on again: %v, state %d", a.Settings.AIOff, a.aiState())
	}
}

// The one the app kept when it asked one only is asked as before, with
// the key it had, and is the first of the list once the page shows.
func TestTheOneAskedBeforeIsTheFirstOfTheList(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Go = func(f func()) { f() }
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	var askedWith string
	a.AI = &AI{
		Key: func(id string) string { return "k-" + id },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			askedWith = q.Base + " " + q.Model + " " + q.Key
			return "OK", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "claude", "opus"
	tt.Frame()
	if !a.aiReady() {
		t.Fatal("the one asked before is not asked")
	}
	if _, err := a.ask(context.Background(), a.aiQuestion(), nil); err != nil || askedWith != "https://api.anthropic.com/v1 opus k-claude" {
		t.Fatalf("asked with %q: %v", askedWith, err)
	}
	if len(saved) != 0 {
		t.Error("the settings were written before the page showed")
	}
	a.OpenSettings()
	a.settingsTab = settingsAI
	tt.Frame()
	tt.Frame()
	want := []settings.AIService{{ID: "claude", Vendor: "claude", Model: "opus", Verified: true}}
	if !slices.Equal(a.Settings.AIServices, want) || a.Settings.AIVendor != "" || a.Settings.AIModel != "" || len(saved) == 0 {
		t.Fatalf("listed: %+v, before %q %q", a.Settings.AIServices, a.Settings.AIVendor, a.Settings.AIModel)
	}
	wantTexts(t, tt, "Claude", "opus", "✓ "+locales.AiServiceVerified())
	if !a.aiReady() {
		t.Error("listed, it is no longer asked")
	}
}

// Pictures of the page, and of what asks a model, for the eye: written
// where CATREE_SHOTS names a directory.
func TestShotsAI(t *testing.T) {
	dir := os.Getenv("CATREE_SHOTS")
	if dir == "" {
		t.Skip("CATREE_SHOTS names no directory")
	}
	for _, tag := range []string{"en", "zh-Hant"} {
		i18n.SetLocaleFunc(func() string { return tag })
		s := gittest.Sample(t)
		s.Write("NOTES.txt", "one\ntwo\n")
		s.Git("add", "NOTES.txt")
		a, tt := open(t, s)
		a.Go = func(f func()) { f() }
		a.AI = &AI{
			Key:    func(id string) string { return "k" },
			Save:   func(id, key string) error { return nil },
			Models: func(base, key string) ([]string, error) { return []string{"gemini-3.5-flash", "gemini-3.5-pro"}, nil },
			Ask: func(context.Context, ai.Question, func(string)) (string, error) {
				return "", &ai.Error{Kind: ai.ErrQuota, Said: "no quota"}
			},
		}
		shot := func(name string) {
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, name+"-"+tag+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, tt.Image())
		}
		tt.Frame()
		click(t, tt, locales.WipTitle())
		shot("ai-button-unset")
		a.Settings.AIOff = true
		shot("ai-button-off")
		a.Settings.AIOff = false
		a.OpenSettings()
		a.settingsTab = settingsAI
		shot("ai-empty")
		a.Settings.AIServices = []settings.AIService{
			{ID: "one", Vendor: "gemini", Model: "gemini-3.5-flash", Verified: true},
			{ID: "two", Vendor: "claude", Model: "claude-opus-5-5", Verified: true},
			{ID: "three", Vendor: ai.Local, Model: "llama3.3"},
			{ID: "four"},
		}
		shot("ai-list")
		a.aiEdit("one")
		tt.Frame()
		shot("ai-form")
		a.aiEdit("one")
		a.settingsUI = false
		a.aiSwitched = locales.AiSwitched("Claude")
		shot("ai-switched")
	}
	i18n.SetLocaleFunc(nil)
}
