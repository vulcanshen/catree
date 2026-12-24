package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/i18n"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// AI is how the app asks a model, of whoever the user chose in the
// preferences: its key is the system's to keep, and all of it may be
// slow, and is called off the UI thread. The tabs share it.
type AI struct {
	// Key returns the key kept for one of those set to be asked, by its
	// ID, "" for none, and Save keeps one, or forgets it when given "".
	Key  func(id string) string
	Save func(id, key string) error
	// Models returns the models a vendor has for a key.
	Models func(base, key string) ([]string, error)
	// Ask asks a model, and tells sofar what it wrote so far as it
	// comes. Ending ctx gives up.
	Ask func(ctx context.Context, q ai.Question, sofar func(string)) (string, error)

	// The page of the preferences: which of those set is being set, by
	// its ID, "" for none; the key being pasted; whether one is kept,
	// and the models there are, as read for loaded, which names who and
	// how many times it was asked again.
	edit  string
	input string
	// What the vendor said of the key pasted, which is not kept, and
	// the key it said it of: told under it until another is typed.
	keyErr   string
	keyTried string
	has      bool
	models   []string
	err      string
	loading  bool
	loaded   string
	again    int
	// The model chosen is tried, to find here whether it answers: trying
	// while it is, tried the one that did, and tryErr why one did not.
	trying bool
	tried  string
	tryErr string
	// The one of those set that the pointer drags by its grip, how far
	// since it last changed places, and how high the rows were.
	dragged string
	dragY   float32
	heights map[string]float32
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
	case errors.Is(err, ai.ErrSilent):
		return locales.AiErrSilent()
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
