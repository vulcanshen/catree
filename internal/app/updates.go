package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/internal/update"
	"github.com/vulcanshen/catree/locales"
)

// Updates is what the app knows of the versions published: it asks which
// is the latest, by itself once a day or when told to, and says so when
// that one is newer than the one running. It fetches and installs
// nothing: the user does.
type Updates struct {
	// Latest asks which version is the latest, and returns it with the
	// address of its page. Nothing is asked without it.
	Latest func() (version, page string, err error)
	// Check asks now; the shell sets it.
	Check func()
	// Store is whether the app came from a store that brings its updates
	// itself: none is asked for, and none is told.
	Store bool

	checking bool
	asked    bool  // by hand, in this run: the answer is said
	err      error // why asking by hand failed
}

// updatesEvery is how long the app waits before it asks again by itself.
const updatesEvery = 24 * time.Hour

// checkUpdates asks which version is the latest: byHand when the user
// told it to, whose answer is said whatever it is. What it is told is
// kept with the settings, so that the next run knows it without asking.
func (s *Shell) checkUpdates(byHand bool) {
	u := &s.Updates
	if u.Latest == nil || u.checking {
		return
	}
	u.checking = true
	if byHand {
		u.asked, u.err = true, nil
	}
	s.Settings.UpdateAt = s.Now().Unix()
	s.keep()
	s.Go(func() {
		version, page, err := u.Latest()
		s.Post(func() {
			u.checking = false
			if err != nil {
				if byHand {
					u.err = err
				}
				return
			}
			s.Settings.UpdateLatest, s.Settings.UpdatePage = version, page
			s.keep()
		})
	})
}

// updatesDue asks by itself when it may and a day has gone since it did.
func (s *Shell) updatesDue() {
	if s.Updates.Latest == nil || s.Settings.Updates == settings.UpdatesOff {
		return
	}
	if s.Now().Sub(time.Unix(s.Settings.UpdateAt, 0)) >= updatesEvery {
		s.checkUpdates(false)
	}
}

// newerVersion is the version published that is newer than the one
// running, "" when there is none known.
func newerVersion(running string, set settings.Settings) string {
	if update.Newer(running, set.UpdateLatest) {
		return set.UpdateLatest
	}
	return ""
}

// updatePill is the mark at the end of the tab bar that a newer version
// is published: it opens the page that says how to get it.
func (s *Shell) updatePill(c *ui.Context, themed *App, bar ui.Color) {
	version := newerVersion(s.Version, s.Settings)
	if version == "" || s.Updates.Store {
		return
	}
	t := c.Theme()
	// As high as the button of the settings beside it, the mark in the
	// middle: the bar sets what is in it at its foot, as the tabs are.
	ui.Row(c).AlignItems(ui.Center).Height(fs(24)).Margin(4, 6, 5, 0).Shrink(0).Children(func() {
		pill := ui.Row(c.Key("update")).Role(ui.RoleButton).Label(locales.UpdatePill()).Tooltip(locales.UpdatePillTooltip(version)).
			Padding(2, 9).Radius(999).Shrink(0).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Background(theme.Mix(bar, t.Accent, 0.22))
		if pill.Hovered() {
			pill.Background(theme.Mix(bar, t.Accent, 0.36))
		}
		pill.Children(func() {
			ui.Text(c, locales.UpdatePill()).FontSize(fs(11)).Bold().TextColor(t.Accent).SingleLine()
		})
		if pill.Clicked() {
			themed.OpenAbout()
		}
	})
}

// updateSaidW is the room what asking for updates came to has after the
// button, and the button before it, to stand in the middle.
func updateSaidW() float32 { return fs(215) }

// OpenAbout shows the page of the preferences that says what the app is.
func (a *App) OpenAbout() { a.settingsUI, a.settingsTab = true, settingsAbout }

// aboutUpdates is, in that page, what is known of the versions published:
// whether the one running is the latest, the button that asks, and
// whether the app asks by itself.
func (a *App) aboutUpdates(c *ui.Context) {
	u := a.Updates
	t := c.Theme()
	if u != nil && u.Store {
		ui.Text(c, locales.UpdateStore()).FontSize(fs(12)).TextColor(t.TextMuted).TextAlign(ui.Center).Margin(8, 0, 0, 0)
		return
	}
	if u == nil || u.Latest == nil {
		return
	}
	ui.Column(c.Key("updates")).AlignItems(ui.Center).Gap(6).Margin(8, 0, 0, 0).Children(func() {
		newer := newerVersion(a.Version, a.Settings)
		if newer != "" {
			// On a line: that there is one, what is new in it, and where to
			// have it. It stays while the app asks again: the page keeps its
			// height.
			ui.Row(c).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, locales.UpdateNewer(newer)).Bold().TextColor(t.Accent)
				if a.Settings.UpdatePage != "" {
					a.aboutLink(c, locales.UpdateNotes(), a.Settings.UpdatePage)
				}
				if ui.PrimaryButton(c, locales.UpdateDownload()).Clicked() {
					a.browse(update.Releases + "/latest")
				}
			})
			ui.Text(c, locales.UpdateHow()).FontSize(fs(11)).TextColor(t.TextMuted).TextAlign(ui.Center).Selectable()
		}
		// What asking came to, said after the button that asks.
		said, color := "", t.TextMuted
		switch {
		case u.checking:
			said = locales.UpdateChecking()
		case newer != "":
		case u.err != nil:
			said, color = locales.UpdateFailed(), t.Danger
		case u.asked:
			said, color = locales.UpdateCurrent(), t.Success
		}
		// The button that asks, in the middle of a line, and what asking
		// came to after it: with as much room before it as after, it stays
		// where it is when the answer comes.
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("before")).Width(updateSaidW()).Shrink(1)
			if unless(c, ui.Button(c, locales.UpdateCheck()).Shrink(0), why(u.checking, locales.OffBusy())).Clicked() && u.Check != nil {
				a.later(u.Check)
			}
			ui.Row(c.Key("said")).Width(updateSaidW()).Shrink(1).AlignItems(ui.Center).Children(func() {
				if said != "" {
					ui.Text(c, said).FontSize(fs(12)).TextColor(color).MaxLines(2).Shrink(1).Tooltip(said)
				}
			})
		})
		// Whether the app asks by itself, under it.
		auto := a.Settings.Updates != settings.UpdatesOff
		if ui.Checkbox(c, &auto, locales.UpdateAuto()).Tooltip(locales.UpdateAutoHint()).Changed() {
			a.Settings.Updates = ""
			if !auto {
				a.Settings.Updates = settings.UpdatesOff
			}
			a.changed()
		}
	})
}
