package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// AI is how the app asks a model, of whoever the user chose in the
// preferences: its key is the system's to keep, and all of it may be
// slow, and is called off the UI thread. The tabs share it.
type AI struct {
	// Key returns the key kept for a vendor, "" for none, and Save keeps
	// one, or forgets it when given "".
	Key  func(vendor string) string
	Save func(vendor, key string) error
	// Models returns the models a vendor has for a key.
	Models func(base, key string) ([]string, error)
	// Ask asks a model, and tells sofar what it wrote so far as it
	// comes. Ending ctx gives up.
	Ask func(ctx context.Context, q ai.Question, sofar func(string)) (string, error)

	// The page of the preferences: the key being pasted; whether one is
	// kept, and the models there are, as read for loaded, which names
	// the vendor and how many times it was asked again.
	input   string
	has     bool
	models  []string
	err     string
	loading bool
	loaded  string
	again   int
	// The model chosen is tried, to find here whether it answers: trying
	// while it is, tried the one that did, and tryErr why one did not.
	trying bool
	tried  string
	tryErr string
}

// The languages a model can be told to write in: the tag the settings
// keep, the name its speakers read, and the name the model is told.
var aiLanguages = []struct{ tag, name, told string }{
	{"en", "English", "English"},
	{"zh-Hant", "繁體中文（台灣）", "Traditional Chinese as written in Taiwan (never Simplified Chinese)"},
	{"ja", "日本語", "Japanese"},
	{"ko", "한국어", "Korean"},
	{"es", "Español", "Spanish"},
	{"fr", "Français", "French"},
	{"de", "Deutsch", "German"},
}

// aiLanguage is the language a model is told to write in, as it is
// told, and "" when it is to write as the commits before are written.
func (a *App) aiLanguage() string {
	tag := a.Settings.AILanguage
	// What is set for the repository comes first: a team writes in one
	// language whatever the user writes theirs in.
	if a.repo != nil {
		if of := a.repoSet().AILanguage; of != "" {
			tag = of
		}
	}
	if tag == settings.AILanguageApp {
		tag = i18n.Locale()
	}
	for _, l := range aiLanguages {
		// The language of the app may say more than the tag: of where.
		if tag == l.tag || strings.HasPrefix(tag, l.tag+"-") {
			return l.told
		}
	}
	return ""
}

// aiName is a vendor as the user reads it.
func aiName(v ai.Vendor) string {
	switch v.ID {
	case ai.Local:
		return locales.AiLocal()
	case ai.Other:
		return locales.AiOther()
	}
	return v.Name
}

// aiBase is where the vendor chosen answers: its own address, or the one
// the user gave for one that has none of its own, or runs here.
func (a *App) aiBase() string {
	v, _ := ai.VendorOf(a.Settings.AIVendor)
	if at := strings.TrimSpace(a.Settings.AIBase); at != "" && (v.Local || v.ID == ai.Other) {
		return at
	}
	return v.Base
}

// aiError says in the user's words why a vendor did not answer.
func aiError(err error) string {
	var said *ai.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ai.ErrKey):
		return locales.AiErrKey()
	case errors.Is(err, ai.ErrQuota):
		return locales.AiErrQuota()
	case errors.Is(err, ai.ErrLarge):
		return locales.AiErrLarge()
	case errors.Is(err, ai.ErrBusy):
		return locales.AiErrBusy()
	case errors.Is(err, ai.ErrModel):
		if errors.As(err, &said) {
			return locales.AiErrModel(said.Said)
		}
		return locales.AiErrModel(err.Error())
	case errors.As(err, &said):
		return locales.AiErrSaid(said.Said)
	}
	return locales.AiErrUnreachable(err.Error())
}

// aiRead reads whether a key is kept for the vendor chosen, and the
// models it has.
func (a *App) aiRead(want string) {
	h := a.AI
	v, ok := ai.VendorOf(a.Settings.AIVendor)
	h.loaded, h.err, h.models = want, "", nil
	if !ok {
		h.has = false
		return
	}
	h.loading = true
	base := a.aiBase()
	a.Go(func() {
		key := ""
		if !v.Local && h.Key != nil {
			key = h.Key(v.ID)
		}
		var models []string
		var err error
		// One whose address the user gives may want no key.
		if h.Models != nil && base != "" && (key != "" || v.Local || v.ID == ai.Other) {
			models, err = h.Models(base, key)
		}
		a.Post(func() {
			if h.loaded != want {
				return
			}
			h.loading, h.has, h.models, h.err = false, key != "", models, aiError(err)
		})
	})
}

// aiKeep keeps the key pasted, or forgets the one kept when there is
// none, then reads the models again.
func (a *App) aiKeep(key string) {
	h := a.AI
	if h.Save == nil || h.loading {
		return
	}
	vendor := a.Settings.AIVendor
	h.loading = true
	a.Go(func() {
		err := h.Save(vendor, key)
		a.Post(func() {
			h.loading = false
			if err != nil {
				h.err = err.Error()
				return
			}
			h.input = ""
			h.again++
		})
	})
}

// aiTry asks the model chosen for a word, to find whether it answers at
// all: the vendors list models they then refuse, and where the user
// chooses one is where they can choose another. One that is refused
// stays on the list: what the vendor said of it is shown, and it may
// answer another time.
func (a *App) aiTry() {
	h, set := a.AI, &a.Settings
	v, ok := ai.VendorOf(set.AIVendor)
	model := set.AIModel
	if !ok || h.Ask == nil || model == "" || h.trying {
		return
	}
	h.trying, h.tried, h.tryErr = true, "", ""
	q := ai.Question{Base: a.aiBase(), Model: model, User: "Reply with the single word OK."}
	a.Go(func() {
		if !v.Local && h.Key != nil {
			q.Key = h.Key(v.ID)
		}
		_, err := h.Ask(context.Background(), q, nil)
		a.Post(func() {
			h.trying = false
			if set.AIModel != model || set.AIVendor != v.ID {
				return
			}
			if err != nil {
				h.tryErr = aiError(err)
				return
			}
			h.tried = model
		})
	})
}

// aiSettings is the page of who is asked: which of those people use,
// the key it gave the user, and the model.
func (a *App) aiSettings(c *ui.Context) {
	h, t, set := a.AI, c.Theme(), &a.Settings
	ui.Text(c, locales.AiAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	setting(c, locales.AiVendor(), func() {
		options, chosen := []string{locales.AiOff()}, locales.AiOff()
		for _, v := range ai.Vendors {
			options = append(options, aiName(v))
			if v.ID == set.AIVendor {
				chosen = aiName(v)
			}
		}
		if ui.Select(c, &chosen, options).Label(locales.AiVendor()).Width(fs(300)).Changed() {
			set.AIVendor, set.AIModel, set.AIBase, h.input = "", "", "", ""
			h.tried, h.tryErr = "", ""
			if i := slices.Index(options, chosen); i > 0 {
				set.AIVendor = ai.Vendors[i-1].ID
			}
			a.changed()
		}
	})
	v, ok := ai.VendorOf(set.AIVendor)
	if !ok {
		return
	}
	// The language it writes in, whatever the app shows: a team writes
	// its commits in one, whoever reads the app in another.
	setting(c, locales.AiLanguage(), func() {
		options := []string{locales.AiLanguageCommits(), locales.AiLanguageApp()}
		chosen := options[0]
		if set.AILanguage == settings.AILanguageApp {
			chosen = options[1]
		}
		for _, l := range aiLanguages {
			options = append(options, l.name)
			if l.tag == set.AILanguage {
				chosen = l.name
			}
		}
		if ui.Select(c, &chosen, options).Label(locales.AiLanguage()).Width(fs(300)).Changed() {
			switch i := slices.Index(options, chosen); {
			case i == 1:
				set.AILanguage = settings.AILanguageApp
			case i >= 2:
				set.AILanguage = aiLanguages[i-2].tag
			default:
				set.AILanguage = ""
			}
			a.changed()
		}
		ui.Text(c, locales.AiLanguageHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
	if want := v.ID + " " + strconv.Itoa(h.again); h.loaded != want && !h.loading {
		a.later(func() { a.aiRead(want) })
	}
	// What leaves the computer, said before anything does.
	sends := locales.AiSends(aiName(v))
	if v.Local {
		sends = locales.AiSendsNothing()
	}
	setting(c, "", func() { ui.Text(c, sends).FontSize(fs(12)) })
	if v.Local || v.ID == ai.Other {
		setting(c, locales.AiAddress(), func() {
			hint := v.Base
			if hint == "" {
				hint = "https://…/v1"
			}
			if ui.TextInput(c.Key("address"), &set.AIBase).Label(locales.AiAddress()).Placeholder(hint).Font(mono()).FillWidth().Changed() {
				a.changed()
			}
		})
	}
	if !v.Local {
		setting(c, locales.AiKey(), func() {
			if h.has {
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().MinHeight(fs(28)).Children(func() {
					ui.Text(c, "✓").TextColor(t.Success)
					ui.Text(c, locales.AiKeyKept()).Grow(1).Shrink(1)
					if unless(c, ui.Button(c, locales.AiKeyRemove()), why(h.loading, locales.OffBusy())).Clicked() {
						a.later(func() { a.aiKeep("") })
					}
				})
				return
			}
			pasted := strings.TrimSpace(h.input) != ""
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.TextInput(c.Key("key"), &h.input).Password().Label(locales.AiKey()).Placeholder(locales.AiKeyPlaceholder()).
					Font(mono()).Grow(1).Shrink(1).Basis(0)
				if unless(c, ui.PrimaryButton(c, locales.AccountSave()), either(why(!pasted, locales.OffEmpty()), why(h.loading, locales.OffBusy()))).Clicked() {
					a.later(func() { a.aiKeep(strings.TrimSpace(h.input)) })
				}
			})
			if v.Keys == "" {
				return
			}
			link := ui.Text(c, locales.AiKeyGet(v.Name)).FontSize(fs(12)).TextColor(a.look.ui.Accent).AlignSelf(ui.Start).
				Role(ui.RoleLink).Label(locales.AiKeyGet(v.Name)).Cursor(ui.CursorPointer)
			if link.Hovered() {
				link.Underline()
			}
			if link.Clicked() {
				a.browse(v.Keys)
			}
			ui.Text(c, locales.AiKeyHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		})
	}
	setting(c, locales.AiModel(), func() {
		switch {
		case h.loading:
			ui.Row(c).Gap(8).AlignItems(ui.Center).MinHeight(fs(28)).Children(func() {
				turning(c, t.TextMuted)
				ui.Text(c, locales.AiModelsReading()).TextColor(t.TextMuted)
			})
			return
		case len(h.models) > 0:
			options, chosen := append([]string{locales.AiModelChoose()}, h.models...), locales.AiModelChoose()
			if slices.Contains(h.models, ai.Named(set.AIModel)) {
				chosen = ai.Named(set.AIModel)
			}
			if unless(c, ui.Combobox(c, &chosen, options).Label(locales.AiModel()).FillWidth(), why(h.trying, locales.OffBusy())).Changed() {
				set.AIModel = chosen
				if chosen == options[0] {
					set.AIModel = ""
				}
				h.tried, h.tryErr = "", ""
				a.changed()
				a.later(a.aiTry)
			}
			// Whether it answers, found here, where another can be chosen.
			switch {
			case h.trying:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					turning(c, t.TextMuted)
					ui.Text(c, locales.AiModelTrying()).FontSize(fs(12)).TextColor(t.TextMuted)
				})
			case h.tryErr != "":
				ui.Text(c, h.tryErr).FontSize(fs(12)).TextColor(t.Danger).Selectable()
			case h.tried != "" && h.tried == set.AIModel:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "✓").FontSize(fs(12)).TextColor(t.Success)
					ui.Text(c, locales.AiModelAnswers()).FontSize(fs(12)).TextColor(t.TextMuted)
				})
			}
		case h.err == "" && !h.has && !v.Local && v.ID != ai.Other:
			ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.AiModelNeedsKey()).TextColor(t.TextMuted)
			})
			return
		default:
			// It would not list them, or has none to list: the name of
			// one, as the vendor writes it.
			if ui.TextInput(c.Key("model"), &set.AIModel).Label(locales.AiModel()).Placeholder(locales.AiModelType()).Font(mono()).FillWidth().Changed() {
				a.changed()
			}
		}
		if h.err != "" {
			ui.Text(c, h.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
		}
		if ui.Button(c, locales.AiModelsAgain()).AlignSelf(ui.Start).Clicked() {
			a.later(func() { h.again++ })
		}
	})
}

// aiReady tells whether a model can be asked: somebody is chosen, and a
// model of theirs.
func (a *App) aiReady() bool {
	return a.AI != nil && a.AI.Ask != nil && a.Settings.AIVendor != "" && a.Settings.AIModel != "" && a.aiBase() != ""
}
