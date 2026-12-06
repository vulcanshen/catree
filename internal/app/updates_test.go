package app

import (
	"errors"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// The app asks by itself which version is the latest, once a day and not
// when told not to, and marks the tab bar when that one is newer: the
// mark opens the page that says how to get it. Asked by hand, it says
// what it was told whatever that is, and why when it could not ask. It
// opens pages, and installs nothing.
func TestTheAppTellsOfANewerVersion(t *testing.T) {
	s, tt := shell(t)
	if err := s.Open(gittest.Sample(t).Dir); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.Version = "0.1.0-beta.4"
	latest, fails, asked := "0.1.0-beta.4", error(nil), 0
	s.Updates.Latest = func() (string, string, error) {
		asked++
		return latest, "https://example.com/releases/tag/v" + latest, fails
	}
	var opened []string
	s.OpenURL = func(address string) { opened = append(opened, address) }
	var saved settings.Settings
	s.OnSettings = func(set settings.Settings) { saved = set }

	// The first tick asks; the next do not, until a day has gone.
	s.Tick()
	s.Tick()
	tt.Frame()
	if asked != 1 || saved.UpdateLatest != "0.1.0-beta.4" || saved.UpdateAt != now.Unix() {
		t.Fatalf("asked %d times, kept %q at %d", asked, saved.UpdateLatest, saved.UpdateAt)
	}
	if tt.HasText(locales.UpdatePill()) {
		t.Error("the bar marks a version that is not newer")
	}
	now = now.Add(23 * time.Hour)
	s.Tick()
	if asked != 1 {
		t.Fatalf("asked again within the day: %d", asked)
	}

	// A day on, a newer one is published: the bar says so.
	now = now.Add(2 * time.Hour)
	latest = "0.1.0-beta.5"
	s.Tick()
	tt.Frame()
	if asked != 2 {
		t.Fatalf("a day on, asked %d times", asked)
	}
	wantTexts(t, tt, locales.UpdatePill())
	click(t, tt, locales.UpdatePill())
	tt.Frame()
	wantTexts(t, tt, locales.UpdateNewer("0.1.0-beta.5"), locales.UpdateNotes(), locales.UpdateDownload(), locales.UpdateAuto())
	click(t, tt, locales.UpdateNotes())
	click(t, tt, locales.UpdateDownload())
	tt.Frame()
	if len(opened) != 2 || opened[0] != "https://example.com/releases/tag/v0.1.0-beta.5" || opened[1] != "https://github.com/vulcanshen/catree/releases/latest" {
		t.Errorf("opened %q", opened)
	}

	// By hand, it asks at once, and says when it cannot.
	fails = errors.New("no network")
	click(t, tt, locales.UpdateCheck())
	tt.Frame()
	tt.Frame()
	if asked != 3 {
		t.Fatalf("by hand, asked %d times", asked)
	}
	wantTexts(t, tt, locales.UpdateNewer("0.1.0-beta.5")) // what it knew stays
	s.Settings.UpdateLatest = ""
	tt.Frame()
	wantTexts(t, tt, locales.UpdateFailed())
	// What asking comes to has its line already: the button stays where
	// it is as the answer comes.
	was, _ := tt.Find(locales.UpdateCheck())
	fails, latest = nil, "0.1.0-beta.4"
	click(t, tt, locales.UpdateCheck())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.UpdateCurrent())
	// Said after the button, on its line: the button is where it was.
	at, _ := tt.Find(locales.UpdateCheck())
	if said, _ := tt.Find(locales.UpdateCurrent()); at != was || said.X <= at.X || said.Y > at.Y+at.H || said.Y+said.H < at.Y {
		t.Errorf("the button to ask was at %+v and is at %+v, and what came of it at %+v", was, at, said)
	}
	if tt.HasText(locales.UpdateFailed()) {
		t.Error("it says still that it could not ask")
	}

	// Told not to, it asks no more by itself, and still does by hand.
	click(t, tt, locales.UpdateAuto())
	tt.Frame()
	if s.Settings.Updates != settings.UpdatesOff {
		t.Fatalf("the setting is %q", s.Settings.Updates)
	}
	now = now.Add(72 * time.Hour)
	before := asked
	s.Tick()
	if asked != before {
		t.Errorf("told not to, it asked: %d times after %d", asked, before)
	}
	click(t, tt, locales.UpdateCheck())
	tt.Frame()
	if asked != before+1 {
		t.Errorf("by hand, asked %d times after %d", asked, before)
	}
}

// From a store that brings the updates itself, the app asks for none and
// tells of none: the page says where they come from, in place of the
// button that asks.
func TestFromAStoreNoUpdateIsAskedFor(t *testing.T) {
	s, tt := shell(t)
	if err := s.Open(gittest.Sample(t).Dir); err != nil {
		t.Fatal(err)
	}
	s.Version = "0.1.0-beta.4"
	s.Updates.Store = true
	// Known from a run before it came from the store.
	s.Settings.UpdateLatest = "0.1.0-beta.6"
	s.Tick()
	tt.Frame()
	if tt.HasText(locales.UpdatePill()) {
		t.Error("the bar marks a newer version")
	}
	s.tabs[s.active].OpenAbout()
	tt.Frame()
	wantTexts(t, tt, locales.UpdateStore())
	if tt.HasText(locales.UpdateCheck()) || tt.HasText(locales.UpdateAuto()) {
		t.Error("the page offers to ask")
	}
	// Its page in the Store is a click away.
	var opened []string
	s.OpenURL = func(address string) { opened = append(opened, address) }
	click(t, tt, locales.UpdateStoreOpen())
	tt.Frame()
	if len(opened) != 1 || opened[0] != "ms-windows-store://pdp/?ProductId=9MVDLGBWCM2C" {
		t.Errorf("opened %q", opened)
	}
}

// Installed by a tool, a newer version is had with the tool's command:
// the page shows it with a button that copies it, in place of the button
// that opens the page of the downloads.
func TestInstalledByAToolTheCommandIsGiven(t *testing.T) {
	s, tt := shell(t)
	if err := s.Open(gittest.Sample(t).Dir); err != nil {
		t.Fatal(err)
	}
	s.Version = "0.1.0-beta.4"
	s.Updates.Latest = func() (string, string, error) { return "0.1.0-beta.6", "https://example.com/v", nil }
	s.Updates.Command = "brew upgrade --cask catree"
	s.Settings.UpdateLatest, s.Settings.UpdatePage = "0.1.0-beta.6", "https://example.com/v"
	s.Settings.UpdateAt = s.Now().Unix()
	tt.Frame()
	click(t, tt, locales.UpdatePill())
	tt.Frame()
	wantTexts(t, tt, locales.UpdateNewer("0.1.0-beta.6"), locales.UpdateNotes(), locales.UpdateRun(), "brew upgrade --cask catree", locales.UpdateCopy())
	if tt.HasText(locales.UpdateDownload()) {
		t.Error("the page offers the downloads too")
	}
	click(t, tt, locales.UpdateCopy())
	tt.Frame()
	if got := tt.Clipboard(); got != "brew upgrade --cask catree" {
		t.Errorf("copied %q", got)
	}
	wantTexts(t, tt, locales.UpdateCopied())
}

// Without a repository open the preferences do what they do with one:
// asked by hand, the app asks which version is the latest and says what
// it was told, and the log is forgotten once the user said so twice.
// Neither did anything there in 0.1.0-beta.10.
func TestThePreferencesWorkWithoutARepository(t *testing.T) {
	s, tt := shell(t)
	s.Version = "0.1.0-beta.4"
	asked := 0
	s.Updates.Latest = func() (string, string, error) {
		asked++
		return "0.1.0-beta.4", "https://example.com/releases/tag/v0.1.0-beta.4", nil
	}
	s.Log = applog.Open("")
	s.Log.Add(applog.Entry{Kind: applog.Push, Summary: "git push: denied"})
	click(t, tt, locales.SettingsButton())
	click(t, tt, locales.SettingsAbout())
	click(t, tt, locales.UpdateCheck())
	tt.Frame()
	tt.Frame()
	if asked != 1 {
		t.Fatalf("by hand, asked %d times", asked)
	}
	wantTexts(t, tt, locales.UpdateCurrent())

	click(t, tt, locales.SettingsLog())
	click(t, tt, locales.LogClear())
	tt.Frame()
	wantTexts(t, tt, locales.LogClearAsk())
	click(t, tt, locales.LogClearAll())
	tt.Frame()
	if s.Log.Len() != 0 {
		t.Errorf("the log keeps %d", s.Log.Len())
	}
}
