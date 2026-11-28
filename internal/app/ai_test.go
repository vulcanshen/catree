package app

import (
	"context"
	"slices"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// Who is asked for text is chosen in the preferences, by the name people
// know: a key is pasted and kept, the models of its vendor are listed,
// and one is chosen. What leaves the computer is said there.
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
		Key: func(vendor string) string { return keys[vendor] },
		Save: func(vendor, key string) error {
			if key == "" {
				delete(keys, vendor)
			} else {
				keys[vendor] = key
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
	if a.aiReady() {
		t.Error("a model can be asked before anybody is chosen")
	}
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAi())
	tt.Frame()
	wantTexts(t, tt, locales.AiAbout(), locales.AiVendor(), locales.AiOff())
	if tt.HasText(locales.AiKey()) || tt.HasText(locales.AiModel()) {
		t.Error("off, it asks for a key or a model")
	}

	// Gemini: what is sent is said, a key is asked for, and no model is
	// listed before there is one.
	a.Settings.AIVendor = "gemini"
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.AiSends("Gemini"), locales.AiKeyGet("Gemini"), locales.AiKeyHint(), locales.AiModelNeedsKey())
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
	wantTexts(t, tt, locales.AiKeyKept(), locales.AiErrKey())
	click(t, tt, locales.AiKeyRemove())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if len(keys) != 0 || a.AI.has {
		t.Fatalf("removed, it is kept: %q", keys)
	}
	a.AI.input = "good"
	tt.Frame()
	click(t, tt, locales.AccountSave())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if keys["gemini"] != "good" || a.AI.input != "" || !slices.Equal(a.AI.models, []string{"small", "large"}) {
		t.Fatalf("kept %q, listing %q", keys, a.AI.models)
	}
	wantTexts(t, tt, locales.AiKeyKept(), locales.AiModelsAgain())
	if a.aiReady() {
		t.Error("a model can be asked before one is chosen")
	}
	a.Settings.AIModel = "large"
	tt.Frame()
	if !a.aiReady() {
		t.Error("with a key and a model, none can be asked")
	}
	if last := listed[len(listed)-1]; last != "https://generativelanguage.googleapis.com/v1beta/openai good" {
		t.Errorf("listed: %q", listed)
	}
	// The model chosen is tried there: one that answers is said to, one
	// the vendor has not for the key is offered no more, and one refused
	// for anything else stays.
	a.aiTry()
	tt.Frame()
	wantTexts(t, tt, locales.AiModelAnswers())
	a.Settings.AIModel = "small"
	a.aiTry()
	tt.Frame()
	if a.Settings.AIModel != "" || !slices.Equal(a.Settings.AIUnusable, []string{"small"}) || a.aiReady() {
		t.Errorf("refused: chosen %q, unusable %q", a.Settings.AIModel, a.Settings.AIUnusable)
	}
	wantTexts(t, tt, locales.AiModelUnusable("small", "no longer available"))
	a.Settings.AIModel = "busy"
	a.aiTry()
	tt.Frame()
	if a.Settings.AIModel != "busy" || len(a.Settings.AIUnusable) != 1 {
		t.Errorf("too busy: chosen %q, unusable %q", a.Settings.AIModel, a.Settings.AIUnusable)
	}
	wantTexts(t, tt, locales.AiErrBusy())
	a.Settings.AIModel = "odd"
	a.aiTry()
	tt.Frame()
	if a.Settings.AIModel != "odd" || len(a.Settings.AIUnusable) != 1 {
		t.Errorf("refused for something else: chosen %q, unusable %q", a.Settings.AIModel, a.Settings.AIUnusable)
	}
	wantTexts(t, tt, locales.AiErrSaid("something else"))
	if want := []string{"large", "small", "busy", "odd"}; !slices.Equal(tried, want) {
		t.Errorf("tried %q", tried)
	}
	click(t, tt, locales.AiModelsAgain())
	tt.Frame()
	tt.Frame()
	if len(a.Settings.AIUnusable) != 0 {
		t.Errorf("read again, some are still left out: %q", a.Settings.AIUnusable)
	}

	// A model on this computer: nothing leaves it, it has an address and
	// no key.
	a.Settings.AIVendor, a.Settings.AIModel = ai.Local, ""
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
	a.Settings.AIBase = "http://localhost:1234/v1"
	tt.Frame()
	click(t, tt, locales.AiModelsAgain())
	tt.Frame()
	tt.Frame()
	if last := listed[len(listed)-1]; last != "http://localhost:1234/v1 " {
		t.Errorf("listed again: %q", listed)
	}
}
