package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// How long a model may be given to say nothing, in seconds, as offered.
var aiTimeouts = []int{15, 30, 60, 120, 300}

// aiService returns one of those set to be asked, to read and to change,
// nil when there is none of that ID.
func (a *App) aiService(id string) *settings.AIService {
	for i := range a.Settings.AIServices {
		if a.Settings.AIServices[i].ID == id {
			return &a.Settings.AIServices[i]
		}
	}
	return nil
}

// aiListed makes the one the app kept when it asked one only the first
// of the list, which is what is set from then on.
func (a *App) aiListed() {
	set := &a.Settings
	if len(set.AIServices) == 0 && set.AIVendor != "" {
		set.AIServices = set.AIAsked()
	}
	if set.AIVendor != "" || set.AIModel != "" || set.AIBase != "" {
		set.AIVendor, set.AIModel, set.AIBase = "", "", ""
		a.changed()
	}
}

// aiRead reads whether a key is kept for the one being set, and the
// models it has.
func (a *App) aiRead(want string) {
	h := a.AI
	h.loaded, h.err, h.models = want, "", nil
	s := a.aiService(h.edit)
	if s == nil {
		h.has = false
		return
	}
	v, ok := ai.VendorOf(s.Vendor)
	if !ok {
		h.has = false
		return
	}
	h.loading = true
	id, base := s.ID, serviceBase(*s)
	a.Go(func() {
		key := ""
		if !v.Local && h.Key != nil {
			key = h.Key(id)
		}
		var models []string
		var err error
		// One whose address the user gives may want no key.
		if h.Models != nil && base != "" && (key != "" || v.Local || v.ID == ai.Other) {
			models, err = h.Models(base, key)
		}
		a.Post(func() {
			if h.loaded != want {
				// Of one shut since: nothing is read now, and what is
				// open reads its own.
				h.loading = false
				return
			}
			h.loading, h.has, h.models, h.err = false, key != "", models, aiError(err)
		})
	})
}

// aiKeep keeps the key pasted for the one being set, or forgets the one
// kept when there is none, then reads the models again.
func (a *App) aiKeep(key string) {
	h := a.AI
	if h.Save == nil || h.loading || h.edit == "" {
		return
	}
	id := h.edit
	base := ""
	if s := a.aiService(id); s != nil {
		base = serviceBase(*s)
	}
	h.loading, h.err, h.keyErr = true, "", ""
	a.Go(func() {
		// A key its vendor refuses is not kept: it is said, and what
		// was pasted stays there to be put right. Whatever else goes
		// wrong, as no network, says nothing of the key.
		if key != "" && base != "" && h.Models != nil {
			if _, err := h.Models(base, key); errors.Is(err, ai.ErrKey) {
				a.Post(func() { h.loading, h.keyErr, h.keyTried = false, aiError(err), h.input })
				return
			}
		}
		err := h.Save(id, key)
		a.Post(func() {
			h.loading = false
			if err != nil {
				h.err = err.Error()
				return
			}
			a.renew()
			h.input = ""
			h.again++
			// Another key is another to try.
			if s := a.aiService(id); s != nil && s.Verified {
				s.Verified = false
				a.changed()
			}
			h.tried, h.tryErr = "", ""
		})
	})
}

// aiTry asks the model of the one being set for a word, to find whether
// it answers at all: the vendors list models they then refuse, and where
// the user chooses one is where they can choose another. One that
// answers is asked from then on; one that is refused stays on the list,
// with what the vendor said of it, and may answer another time.
func (a *App) aiTry() {
	h := a.AI
	s := a.aiService(h.edit)
	if s == nil || h.Ask == nil || s.Model == "" || h.trying {
		return
	}
	if _, ok := ai.VendorOf(s.Vendor); !ok {
		return
	}
	id, model := s.ID, s.Model
	h.trying, h.tried, h.tryErr = true, "", ""
	q := a.aiQuestion()
	q.plan = []settings.AIService{*s}
	q.User = "Reply with the single word OK."
	a.Go(func() {
		_, err := a.ask(context.Background(), q, nil)
		a.Post(func() {
			h.trying = false
			a.renew()
			s := a.aiService(id)
			if s == nil || s.Model != model {
				return
			}
			if s.Verified != (err == nil) {
				s.Verified = err == nil
				a.changed()
			}
			if h.edit != id {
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

// aiAdd sets one more to be asked, after the others, and opens it.
func (a *App) aiAdd() {
	set := &a.Settings
	if len(set.AIServices) >= settings.MaxAIServices {
		return
	}
	s := settings.AIService{ID: newServiceID()}
	set.AIServices = append(slices.Clone(set.AIServices), s)
	a.changed()
	a.aiEdit(s.ID)
}

// aiEdit opens one of those set, to change it, or shuts the one open.
func (a *App) aiEdit(id string) {
	h := a.AI
	if h.edit == id {
		id = ""
	}
	h.edit, h.input, h.loaded, h.models, h.err, h.has = id, "", "", nil, "", false
	h.keyErr = ""
	h.tried, h.tryErr = "", ""
}

// aiRemove takes one from those set, and has its key forgotten.
func (a *App) aiRemove(id string) {
	h, set := a.AI, &a.Settings
	i := slices.IndexFunc(set.AIServices, func(s settings.AIService) bool { return s.ID == id })
	if i < 0 {
		return
	}
	set.AIServices = slices.Delete(slices.Clone(set.AIServices), i, i+1)
	a.changed()
	if h.edit == id {
		a.aiEdit(id)
	}
	if h.Save != nil {
		a.Go(func() { h.Save(id, "") })
	}
}

// aiMove gives one of those set the place of another, which takes its.
func (a *App) aiMove(i, to int) {
	set := &a.Settings
	if i < 0 || to < 0 || i >= len(set.AIServices) || to >= len(set.AIServices) || i == to {
		return
	}
	all := slices.Clone(set.AIServices)
	all[i], all[to] = all[to], all[i]
	set.AIServices = all
	a.changed()
}

// aiSettings is the page of who is asked: whether anybody is, those set
// in the order they are tried in, and the one of them being set, with
// the key its vendor gave the user and its model.
func (a *App) aiSettings(c *ui.Context) {
	h, t, set := a.AI, c.Theme(), &a.Settings
	a.aiListed()
	if s := a.aiService(h.edit); s != nil {
		// The one being set, alone: all of it shows without the page
		// being scrolled, and the way back is over it.
		i := slices.IndexFunc(set.AIServices, func(o settings.AIService) bool { return o.ID == s.ID })
		ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
			if ui.Button(c.Key("ai back"), "‹ "+locales.AiServiceShut()).Clicked() {
				a.later(func() { a.aiEdit(s.ID) })
			}
			ui.Text(c, locales.AiServiceNth(strconv.Itoa(i+1))).Bold()
		})
		a.aiForm(c, s)
		return
	}
	ui.Text(c, locales.AiAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	setting(c, "", func() {
		on := !set.AIOff
		if ui.Checkbox(c.Key("ai on"), &on, locales.AiOn()).Changed() {
			set.AIOff = !on
			a.changed()
		}
		ui.Text(c, locales.AiOnHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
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
	group(c)
	ui.Text(c, locales.AiServicesAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	full := why(len(set.AIServices) >= settings.MaxAIServices, locales.AiServicesFull(strconv.Itoa(settings.MaxAIServices)))
	if unless(c, ui.Button(c.Key("ai add"), locales.AiServiceAdd()).AlignSelf(ui.Start), full).Clicked() {
		a.later(a.aiAdd)
	}
	ui.Column(c.Key("services")).Gap(4).FillWidth().Children(func() {
		for i, s := range set.AIServices {
			a.aiRow(c.Key(s.ID), i, s)
		}
	})
}

// aiRow is one of those set, in the list of them: the grip that moves
// it, who it is and for which model, whether it answered, and the
// buttons that move it, open it and take it away.
func (a *App) aiRow(c *ui.Context, i int, s settings.AIService) {
	h, t := a.AI, c.Theme()
	v, known := ai.VendorOf(s.Vendor)
	line := ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Padding(4, 8).Radius(6).Border(1, t.Border)
	if h.dragged == s.ID {
		// Held by the pointer: it goes where the pointer does, over the
		// others.
		line.Translate(0, h.dragY).ZIndex(1).Background(theme.Mix(t.Background, t.Text, 0.12)).
			Shadow(0, fs(2), fs(10), 0, ui.RGBA(0, 0, 0, 110))
	}
	if h.heights == nil {
		h.heights = map[string]float32{}
	}
	h.heights[s.ID] = line.Bounds().H + 4 // with the room between two rows
	n := len(a.Settings.AIServices)
	line.Children(func() {
		// The grip: dragged up or down, the row changes places with the
		// one it passes the middle of.
		grip := ui.Text(c.Key("grip"), "⠿").Role(ui.RoleButton).Label(locales.ReworkDrag()).Tooltip(locales.ReworkDrag()).
			TextColor(t.TextMuted).Padding(2, 4).Radius(4).Cursor(ui.CursorGrab)
		if grip.Hovered() || h.dragged == s.ID {
			grip.Background(theme.Mix(t.Background, t.Text, 0.12))
		}
		if _, dy, ok := grip.Dragged(); ok {
			if h.dragged != s.ID {
				h.dragged, h.dragY = s.ID, 0
			}
			h.dragY += dy
			to := i + 1
			if h.dragY < 0 {
				to = i - 1
			}
			height := float32(0)
			if to >= 0 && to < n {
				height = h.heights[a.Settings.AIServices[to].ID]
			}
			if height > 2 && max(h.dragY, -h.dragY) > height/2 {
				if h.dragY > 0 {
					h.dragY -= height
				} else {
					h.dragY += height
				}
				a.later(func() { a.aiMove(i, to) })
			}
		} else if h.dragged == s.ID && !grip.Pressed() {
			h.dragged = ""
		}
		ui.Text(c, strconv.Itoa(i+1)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted)
		name := locales.AiServiceNew()
		if known {
			name = aiName(v)
		}
		ui.Text(c, name).Bold().Shrink(1).SingleLine()
		model := s.Model
		if model == "" {
			model = locales.AiServiceNoModel()
		}
		ui.Text(c, model).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Grow(1).Shrink(1).Basis(0).SingleLine()
		if s.Verified {
			ui.Text(c, "✓ "+locales.AiServiceVerified()).FontSize(fs(11)).TextColor(t.Success).Shrink(0)
		} else {
			ui.Text(c, locales.AiServiceUnverified()).FontSize(fs(11)).TextColor(t.Warning).Shrink(0)
		}
		move := func(label, tip string, to int) {
			if unlessTip(c, ui.Button(c.Key(label), label).Label(tip), tip, either(why(to < 0, locales.OffTop()), why(to >= n, locales.OffBottom()))).Clicked() {
				a.later(func() { a.aiMove(i, to) })
			}
		}
		move("↑", locales.ReworkUp(), i-1)
		move("↓", locales.ReworkDown(), i+1)
		if ui.Button(c.Key("edit"), locales.AiServiceEdit()).Label(locales.AiServiceEditOf(name)).Clicked() {
			a.later(func() { a.aiEdit(s.ID) })
		}
		if ui.Button(c.Key("remove"), locales.AiKeyRemove()).Label(locales.AiServiceRemove(name)).Clicked() {
			a.later(func() { a.aiRemove(s.ID) })
		}
	})
}

// aiOf makes the one being set one of another vendor.
func (a *App) aiOf(s *settings.AIService, vendor string) {
	h := a.AI
	s.Vendor, s.Model, s.Base, h.input = vendor, "", "", ""
	s.Verified = false
	h.tried, h.tryErr = "", ""
	a.changed()
	// The key of one is not that of another: forgotten first, and the
	// models read once it is. Read meanwhile, they would be asked of the
	// new vendor with the key of the old.
	if h.has {
		h.loaded = s.ID + " " + s.Vendor + " " + strconv.Itoa(h.again)
		a.later(func() { a.aiKeep("") })
	}
}

// aiLoad has the key and the models of the one being set read, when
// those read are not its own.
func (a *App) aiLoad(s *settings.AIService) {
	h := a.AI
	if want := s.ID + " " + s.Vendor + " " + strconv.Itoa(h.again); h.loaded != want && !h.loading {
		a.later(func() { a.aiRead(want) })
	}
}

// aiForm is where one of those set is set: which of those people use,
// the address of one that has none of its own, the key it gave the
// user, and the model, tried once chosen.
func (a *App) aiForm(c *ui.Context, s *settings.AIService) {
	h, t := a.AI, c.Theme()
	unverify := func() {
		s.Verified = false
		h.tried, h.tryErr = "", ""
	}
	setting(c, locales.AiVendor(), func() {
		options, chosen := []string{locales.AiVendorChoose()}, locales.AiVendorChoose()
		for _, v := range ai.Vendors {
			options = append(options, aiName(v))
			if v.ID == s.Vendor {
				chosen = aiName(v)
			}
		}
		if ui.Select(c.Key("vendor "+s.ID), &chosen, options).Label(locales.AiVendor()).Width(fs(300)).Disabled(h.loading).Changed() {
			vendor := ""
			if i := slices.Index(options, chosen); i > 0 {
				vendor = ai.Vendors[i-1].ID
			}
			a.aiOf(s, vendor)
		}
	})
	v, ok := ai.VendorOf(s.Vendor)
	if !ok {
		return
	}
	a.aiLoad(s)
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
			if ui.TextInput(c.Key("address "+s.ID), &s.Base).Label(locales.AiAddress()).Placeholder(hint).Font(mono()).FillWidth().Changed() {
				unverify()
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
					if unless(c, ui.Button(c.Key("forget key"), locales.AiKeyRemove()), why(h.loading, locales.OffBusy())).Clicked() {
						a.later(func() { a.aiKeep("") })
					}
				})
				return
			}
			pasted := strings.TrimSpace(h.input) != ""
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.TextInput(c.Key("key "+s.ID), &h.input).Password().Label(locales.AiKey()).Placeholder(locales.AiKeyPlaceholder()).
					Font(mono()).Grow(1).Shrink(1).Basis(0)
				if unless(c, ui.PrimaryButton(c, locales.AccountSave()), either(why(!pasted, locales.OffEmpty()), why(h.loading, locales.OffBusy()))).Clicked() {
					a.later(func() { a.aiKeep(strings.TrimSpace(h.input)) })
				}
			})
			// Refused, the key is not kept: said here, where it is put
			// right, for as long as it is the one typed.
			if h.keyErr != "" && h.input != h.keyTried {
				h.keyErr = ""
			}
			if h.keyErr != "" {
				ui.Text(c, h.keyErr).FontSize(fs(12)).TextColor(t.Danger).Selectable()
			}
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
			if slices.Contains(h.models, ai.Named(s.Model)) {
				chosen = ai.Named(s.Model)
			}
			if unless(c, ui.Combobox(c.Key("model "+s.ID), &chosen, options).Label(locales.AiModel()).FillWidth(), why(h.trying, locales.OffBusy())).Changed() {
				s.Model = chosen
				if chosen == options[0] {
					s.Model = ""
				}
				unverify()
				a.changed()
				a.later(a.aiTry)
			}
		case h.err == "" && !h.has && !v.Local && v.ID != ai.Other:
			ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.AiModelNeedsKey()).TextColor(t.TextMuted)
			})
			return
		default:
			// It would not list them, or has none to list: the name of
			// one, as the vendor writes it.
			if ui.TextInput(c.Key("model "+s.ID), &s.Model).Label(locales.AiModel()).Placeholder(locales.AiModelType()).Font(mono()).FillWidth().Changed() {
				unverify()
				a.changed()
			}
		}
		// Whether it answers, found here, where another can be chosen:
		// one that did not is not asked.
		switch {
		case h.trying:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				turning(c, t.TextMuted)
				ui.Text(c, locales.AiModelTrying()).FontSize(fs(12)).TextColor(t.TextMuted)
			})
		case h.tryErr != "":
			ui.Text(c, h.tryErr).FontSize(fs(12)).TextColor(t.Danger).Selectable()
		case s.Verified:
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "✓").FontSize(fs(12)).TextColor(t.Success)
				ui.Text(c, locales.AiModelAnswers()).FontSize(fs(12)).TextColor(t.TextMuted)
			})
		}
		// What the vendor said of the list of its models, unless it said
		// the same of the model tried: once is enough.
		if h.err != "" && h.err != h.tryErr {
			ui.Text(c, h.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(8).Children(func() {
			if !s.Verified && !h.trying && s.Model != "" {
				if ui.Button(c.Key("try"), locales.AiModelTry()).Clicked() {
					a.later(a.aiTry)
				}
			}
			if ui.Button(c.Key("again"), locales.AiModelsAgain()).Clicked() {
				a.later(func() { h.again++ })
			}
		})
	})
	setting(c, locales.AiTimeout(), func() {
		var options []string
		chosen := ""
		for _, n := range aiTimeouts {
			options = append(options, locales.AiTimeoutSeconds(strconv.Itoa(n)))
			if n == s.Silence() {
				chosen = options[len(options)-1]
			}
		}
		if chosen == "" {
			chosen = locales.AiTimeoutSeconds(strconv.Itoa(s.Silence()))
			options = append(options, chosen)
		}
		// How long it is waited for is not who it is: it stays checked.
		if ui.Select(c.Key("timeout "+s.ID), &chosen, options).Label(locales.AiTimeout()).Width(fs(300)).Changed() {
			if i := slices.Index(options, chosen); i >= 0 && i < len(aiTimeouts) {
				s.Timeout = aiTimeouts[i]
				a.changed()
			}
		}
		ui.Text(c, locales.AiTimeoutHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
}
