package app

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// What git refuses is kept in the log, with the command, what it ended
// with and the repository; what the app would not begin, and what the
// user gave up, are no failures.
func TestWhatFailsIsKeptInTheLog(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	a.Go = func(f func()) { f() }
	a.Log = applog.Open("")
	tt.Frame()

	a.checkout("no-such-branch")
	tt.Frame()
	got := a.Log.Entries()
	if len(got) != 1 {
		t.Fatalf("kept %+v", got)
	}
	e := got[0]
	if e.Kind != applog.Git || e.Repo != a.repo.Dir || !strings.HasPrefix(e.Command, "git checkout") || e.Code == 0 ||
		!strings.Contains(e.Detail, "no-such-branch") || e.Summary == "" || strings.Contains(e.Summary, "\n") {
		t.Errorf("kept %+v", e)
	}

	// The branch has no upstream: the app says so, and nothing failed.
	a.pull()
	tt.Frame()
	if a.notice == "" {
		t.Fatal("a pull without an upstream said nothing")
	}
	if n := a.Log.Len(); n != 1 {
		t.Errorf("%d kept after what the app would not begin: %+v", n, a.Log.Entries())
	}
}

// A fetch nobody asked for that fails is kept once, not each time it is
// tried again; one that fails otherwise is kept again.
func TestAFetchInTheBackgroundThatFailsIsKeptOnce(t *testing.T) {
	s := gittest.WithRemote(t)
	s.Git("remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	a, tt := open(t, s)
	a.Go = func(f func()) { f() }
	a.Log = applog.Open("")
	tt.Frame()
	for range 3 {
		a.fetchQuietly()
		tt.Frame()
	}
	got := a.Log.Entries()
	if len(got) != 1 || got[0].Kind != applog.Fetch || !a.fetchFailed {
		t.Fatalf("kept %+v, failed %v", got, a.fetchFailed)
	}
	// Asked for, it is kept each time.
	a.fetch()
	tt.Frame()
	if got := a.Log.Entries(); len(got) != 2 || got[1].Kind != applog.Fetch || !strings.HasPrefix(got[1].Command, "git fetch") {
		t.Errorf("kept %+v", got)
	}
}

// A model that does not answer is kept with who was asked, for which
// model and why, and never with the key; one the user stopped is not.
func TestAModelThatDoesNotAnswerIsKeptWithoutItsKey(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Log = applog.Open("")
	key := "a-key-of-no-known-shape"
	a.Log.Secrets = func() []string { return []string{key} }
	var fails error
	a.AI = &AI{
		Key: func(id string) string { return key },
		Ask: func(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
			if q.Key != key {
				t.Errorf("asked with the key %q", q.Key)
			}
			return "", fails
		},
	}
	tt.Frame()
	a.Settings.AIServices = []settings.AIService{{ID: "one", Vendor: "gemini", Model: "flash", Verified: true}}
	q := a.aiQuestion()
	q.User = "the changes"

	fails = &ai.Error{Kind: ai.ErrQuota, Said: "no quota left for " + key, Status: 429}
	if _, err := a.ask(context.Background(), q, nil); err != fails {
		t.Fatal(err)
	}
	got := a.Log.Entries()
	if len(got) != 1 {
		t.Fatalf("kept %+v", got)
	}
	e := got[0]
	if e.Kind != applog.AI || e.Vendor != "gemini" || e.Model != "flash" || e.Reason != "quota" || e.Code != 429 || e.Repo != a.repo.Dir {
		t.Errorf("kept %+v", e)
	}
	if !strings.HasPrefix(e.Summary, "gemini: ") || !strings.Contains(e.Summary, locales.AiErrQuota()) {
		t.Errorf("it is told as %q", e.Summary)
	}
	if all := e.Summary + e.Detail + e.Command; strings.Contains(all, key) || strings.Contains(all, "the changes") {
		t.Errorf("the key or what was sent is kept: %+v", e)
	}

	// An address the user gave is named by its host.
	a.Settings.AIServices = []settings.AIService{{ID: "two", Vendor: ai.Other, Base: "https://models.example.org/v1", Model: "m", Verified: true}}
	q = a.aiQuestion()
	fails = errors.New("connection refused")
	a.ask(context.Background(), q, nil)
	if e := a.Log.Entries()[1]; e.Vendor != "models.example.org" || e.Reason != "network" {
		t.Errorf("kept %+v", e)
	}

	// Stopped by the user.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fails = ctx.Err()
	a.ask(ctx, q, nil)
	if n := a.Log.Len(); n != 2 {
		t.Errorf("%d kept after one the user stopped", n)
	}
}

// The page of the settings lists what failed, the newest first, shows
// what was said of the one chosen, writes them to a file and forgets
// them once the user said so twice.
func TestThePageOfTheLog(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Go = func(f func()) { f() }
	a.Version = "9.9.9"
	tt.Frame()

	// Without a log there is no page for it.
	a.OpenSettings()
	tt.Frame()
	if tt.HasText(locales.SettingsLog()) {
		t.Fatal("the page is offered without a log")
	}
	a.Log = applog.Open("")
	a.About = func() []string { return []string{"git version 0.0"} }
	tt.Frame()
	click(t, tt, locales.SettingsLog())
	tt.Frame()
	wantTexts(t, tt, locales.LogNote(), locales.LogEmpty(), locales.LogExport(), locales.LogClear())

	a.Log.Add(applog.Entry{Kind: applog.Git, Summary: "the older one", Detail: "fatal: older"})
	a.Log.Add(applog.Entry{Kind: applog.Push, Summary: "the newer one", Detail: "fatal: newer", Command: "git push origin main", Code: 128})
	tt.Frame()
	wantTexts(t, tt, "the older one", "the newer one", locales.LogChoose())
	if tt.HasText("fatal: newer") {
		t.Error("what was said shows before one is chosen")
	}
	click(t, tt, "the newer one")
	tt.Frame()
	if a.logRow != 0 {
		t.Errorf("the newest is row %d", a.logRow)
	}
	if said := logSaid(a.Log.Entries()[1]); !strings.Contains(said, "command: git push origin main") || !strings.Contains(said, "code: 128") || !strings.Contains(said, "fatal: newer") {
		t.Errorf("of the one chosen:\n%s", said)
	}

	// Written to the file chosen, under what the app is.
	file := filepath.Join(t.TempDir(), "log.txt")
	var offered string
	a.SaveLog = func(name string) string { offered = name; return file }
	click(t, tt, locales.LogExport())
	tt.Frame()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(offered, "catree-log-") || !strings.HasSuffix(offered, ".txt") {
		t.Errorf("the name offered is %q", offered)
	}
	for _, want := range []string{"Catree 9.9.9\n", "Installed from ", "git version 0.0\n", "Language: ", "the older one", "command: git push origin main", "| fatal: newer"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%q is not in the file:\n%s", want, data)
		}
	}
	wantTexts(t, tt, locales.LogExported(tilde(file)))

	// Forgotten once asked twice.
	click(t, tt, locales.LogClear())
	tt.Frame()
	wantTexts(t, tt, locales.LogClearAsk(), locales.LogClearNote())
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	if a.Log.Len() != 2 || tt.HasText(locales.LogClearAsk()) {
		t.Fatal("given up, the log was cleared or is still asked of")
	}
	click(t, tt, locales.LogClear())
	tt.Frame()
	click(t, tt, locales.LogClearAll())
	tt.Frame()
	if a.Log.Len() != 0 {
		t.Fatal("the log is not cleared")
	}
	wantTexts(t, tt, locales.LogEmpty())
}

// TestShotsLog draws the page of the log into the directory CATREE_SHOTS
// names, in each language: it is skipped without one.
func TestShotsLog(t *testing.T) {
	dir := os.Getenv("CATREE_SHOTS")
	if dir == "" {
		t.Skip("CATREE_SHOTS names no directory")
	}
	for _, tag := range []string{"en", "zh-Hant"} {
		i18n.SetLocaleFunc(func() string { return tag })
		a, tt := open(t, gittest.Sample(t))
		a.Log = applog.Open("")
		at := time.Date(2026, 12, 5, 10, 42, 7, 0, time.Local)
		repo := "/Users/someone/work/project"
		a.Log.Add(applog.Entry{Time: at, Kind: applog.Fetch, Repo: repo, Command: "git fetch --all --prune --progress", Code: 1, Took: 812,
			Summary: "git fetch: fatal: unable to access the remote",
			Detail:  "git fetch: fatal: unable to access 'https://example.com/a/b.git/': Could not resolve host: example.com\nerror: could not fetch origin"})
		a.Log.Add(applog.Entry{Time: at.Add(3 * time.Minute), Kind: applog.Git, Repo: repo, Command: "git checkout no-such-branch", Code: 1, Took: 14,
			Summary: "git checkout: error: pathspec 'no-such-branch' did not match any file(s) known to git",
			Detail:  "git checkout: error: pathspec 'no-such-branch' did not match any file(s) known to git"})
		a.Log.Add(applog.Entry{Time: at.Add(9 * time.Minute), Kind: applog.AI, Repo: repo, Vendor: "gemini", Model: "gemini-3.5-flash-lite", Reason: "quota", Code: 429, Took: 640,
			Summary: "gemini: " + locales.AiErrQuota(),
			Detail:  "You exceeded your current quota, please check your plan and billing details."})
		a.Log.Add(applog.Entry{Time: at.Add(20 * time.Minute), Kind: applog.Push, Repo: repo, Command: "git push origin main", Code: 128, Took: 1320,
			Summary: "git push: remote: Permission to a/b.git denied",
			Detail:  "git push: remote: Permission to a/b.git denied to someone.\nfatal: unable to access 'https://github.com/a/b.git/': The requested URL returned error: 403"})
		a.OpenSettings()
		a.settingsTab = settingsLog
		tt.Frame()
		shot := func(name string) {
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, name+"-"+tag+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, tt.Image())
		}
		shot("log")
		click(t, tt, "gemini: "+locales.AiErrQuota())
		shot("log-chosen")
		click(t, tt, locales.LogClear())
		shot("log-clearing")
		a.Log.Clear()
		a.logClearing = false
		shot("log-empty")
	}
	i18n.SetLocaleFunc(nil)
}

// Settings that could not be saved are told in the log: the user sees
// them changed all the same.
func TestSettingsNotSavedAreInTheLog(t *testing.T) {
	s := &Shell{Log: applog.Open("")}
	s.NotSaved(errors.New("open settings.json: permission denied"))
	got := s.Log.Entries()
	if len(got) != 1 || got[0].Kind != applog.Config || got[0].Summary != locales.LogNotSaved() || got[0].Detail != "open settings.json: permission denied" {
		t.Errorf("the log has %+v", got)
	}
}
