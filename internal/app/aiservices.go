package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// Whether a model can be asked: not at all, since the user said none is
// to be; not yet, since none that answered is set; or it can.
const (
	aiOff = iota
	aiUnset
	aiOn
)

// aiShown tells whether what asks a model shows at all: where there is
// a way to ask one.
func (a *App) aiShown() bool { return a.AI != nil && a.AI.Ask != nil }

// serviceBase is where one asked answers: its vendor's address, or the
// one the user gave for a vendor that has none of its own, or runs here.
func serviceBase(s settings.AIService) string {
	v, _ := ai.VendorOf(s.Vendor)
	if at := strings.TrimSpace(s.Base); at != "" && (v.Local || v.ID == ai.Other) {
		return at
	}
	return v.Base
}

// aiUsable are those a question is asked of, in order: who answered when
// tried, and has all it takes to be asked.
func (a *App) aiUsable() []settings.AIService {
	var usable []settings.AIService
	for _, s := range a.Settings.AIAsked() {
		if _, ok := ai.VendorOf(s.Vendor); ok && s.Verified && s.Model != "" && serviceBase(s) != "" {
			usable = append(usable, s)
		}
	}
	return usable
}

// aiState is whether a model can be asked.
func (a *App) aiState() int {
	switch {
	case !a.aiShown() || a.Settings.AIOff:
		return aiOff
	case len(a.aiUsable()) == 0:
		return aiUnset
	}
	return aiOn
}

// aiReady tells whether a model can be asked: none is said not to be,
// and one that answered is set.
func (a *App) aiReady() bool { return a.aiState() == aiOn }

// aiVendor is who is asked, for the words that name them: all of those
// a question may go to, in the order they are tried in, and local when
// none of them leaves the computer.
func (a *App) aiVendor() ai.Vendor {
	var names []string
	all := ai.Vendor{Local: true}
	for _, s := range a.aiUsable() {
		v, _ := ai.VendorOf(s.Vendor)
		if name := aiName(v); !slices.Contains(names, name) {
			names = append(names, name)
		}
		all.Local = all.Local && v.Local
	}
	if len(names) == 0 {
		all.Local = false
	}
	all.Name = strings.Join(names, ", ")
	return all
}

// An asking is a question with those it is asked of, in order, and how
// long each may say nothing: read on the UI thread, where the settings
// are, for the asking itself, which is not there.
type asking struct {
	ai.Question
	plan    []settings.AIService
	silence time.Duration
}

// aiQuestion is a question for those set to be asked, yet to be written.
func (a *App) aiQuestion() asking {
	return asking{plan: a.aiUsable(), silence: time.Duration(a.Settings.AISilence()) * time.Second}
}

// errAISilent is a model that said nothing for too long.
var errAISilent = aiSilent{}

type aiSilent struct{}

func (aiSilent) Error() string   { return "the model stopped answering" }
func (aiSilent) Is(e error) bool { return e == context.DeadlineExceeded }

// goesOn tells whether the next is asked after one failed so: not when
// what was sent is more than a model reads, which the next would refuse
// as well.
func goesOn(err error) bool { return !errors.Is(err, ai.ErrLarge) }

// ask asks those of a question in order, and returns what the first that
// answers wrote: one that does not is kept in the log, with why, and the
// next is asked, from the start. Stopped by the user, nobody else is
// asked. It is called off the UI thread.
func (a *App) ask(ctx context.Context, q asking, sofar func(string)) (string, error) {
	var last error = errors.New("nobody is set to be asked")
	for i, s := range q.plan {
		one := q.Question
		one.Base, one.Model = serviceBase(s), s.Model
		v, _ := ai.VendorOf(s.Vendor)
		if !v.Local && a.AI.Key != nil {
			one.Key = a.AI.Key(s.ID)
		}
		began := time.Now()
		text, err := a.askOne(ctx, one, q.silence, sofar)
		if err == nil {
			// Somebody else answered than the first: said, with the
			// way to why.
			name := aiName(v)
			a.Post(func() {
				a.aiSwitched = ""
				if i > 0 {
					a.aiSwitched = locales.AiSwitched(name)
				}
				a.Refresh()
			})
			return text, nil
		}
		// Given up by the user: no failure, and nobody else to ask.
		if ctx.Err() != nil {
			return "", err
		}
		a.aiFailed(s, err, time.Since(began))
		last = err
		if !goesOn(err) {
			break
		}
		// What it wrote before it failed is not what is kept.
		if sofar != nil && i+1 < len(q.plan) {
			sofar("")
		}
	}
	return "", last
}

// askOne asks one model, and gives it up, with errAISilent, once it has
// said nothing for as long as silence.
func (a *App) askOne(ctx context.Context, q ai.Question, silence time.Duration, sofar func(string)) (string, error) {
	if silence <= 0 {
		return a.AI.Ask(ctx, q, sofar)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var gave atomic.Bool
	wait := time.AfterFunc(silence, func() {
		gave.Store(true)
		cancel()
	})
	defer wait.Stop()
	text, err := a.AI.Ask(ctx, q, func(all string) {
		wait.Reset(silence)
		if sofar != nil {
			sofar(all)
		}
	})
	if err != nil && gave.Load() {
		return "", errAISilent
	}
	return text, err
}

// aiFailed keeps in the log that one asked did not answer: who, for
// which model, and why.
func (a *App) aiFailed(s settings.AIService, err error, took time.Duration) {
	if a.Log == nil {
		return
	}
	e, ok := entryOf(applog.AI, "", err, "")
	if !ok {
		return
	}
	if a.repo != nil {
		e.Repo = a.repo.Dir
	}
	e.Vendor, e.Model, e.Reason, e.Took = s.Vendor, s.Model, aiReason(err), took.Milliseconds()
	if v, _ := ai.VendorOf(s.Vendor); v.Local || v.ID == ai.Other {
		e.Vendor = vendorAt(serviceBase(s))
	}
	e.Summary = e.Vendor + ": " + aiError(err)
	var said *ai.Error
	if errors.As(err, &said) {
		e.Code = said.Status
	}
	a.Log.Add(e)
}

// aiOpenSettings opens the page of the settings where who is asked is
// set.
func (a *App) aiOpenSettings() {
	a.settingsUI, a.settingsTab = true, settingsAI
}

// aiOpenLog opens the page of the settings that says what failed.
func (a *App) aiOpenLog() {
	a.aiSwitched = ""
	a.settingsUI, a.settingsTab = true, settingsLog
}

// aiItem is the item of a menu that asks a model: off while none is to
// be asked, and leading to where one is set while none is. It reports
// whether it was chosen with one to ask.
func (a *App) aiItem(m *ui.Menu, label, off string) bool {
	switch a.aiState() {
	case aiOff:
		unlessItem(m.Item(label), locales.AiOffHint())
		return false
	case aiUnset:
		if m.Item(label).Tooltip(locales.AiUnsetHint()).Chosen() {
			a.later(a.aiOpenSettings)
		}
		return false
	}
	return unlessItem(m.Item(label), off).Chosen()
}

// newServiceID names one more to be asked, for its key to be kept under.
func newServiceID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return "s" + hex.EncodeToString(b)
}
