package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// TestShots draws what the others cannot check, how things look, into
// the directory CATREE_SHOTS names: it is skipped without one.
func TestShots(t *testing.T) {
	dir := os.Getenv("CATREE_SHOTS")
	if dir == "" {
		t.Skip("CATREE_SHOTS names no directory")
	}
	shot := func(tt *ui.Tester, name string) {
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, tt.Image())
	}

	// A narrow window.
	repo, err := git.Open(gittest.Sample(t).Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.Load()
	narrow := ui.NewTester(a.View, 760, 500)
	narrow.Frame()
	shot(narrow, "narrow")
	narrower := ui.NewTester(a.View, 640, 500)
	narrower.Frame()
	shot(narrower, "narrower")

	// A small window with the largest text, and changes not committed.
	ds := dirty(t)
	ds.Git("branch", "a-branch-with-a-long-name")
	ds.Git("tag", "v2.0.0")
	drepo, err := git.Open(ds.Dir)
	if err != nil {
		t.Fatal(err)
	}
	big := New(drepo)
	big.Settings.FontSize = 20
	big.Load()
	small := ui.NewTester(big.View, 800, 900)
	small.Frame()
	small.Frame()
	click(t, small, locales.WipTitle())
	shot(small, "small")
	big.Settings.FontSize = 0
	small.Frame()

	// What a commit is, in a panel that is narrow.
	da, dt := open(t, gittest.Sample(t))
	thin := ui.NewTester(da.View, 800, 600)
	thin.Frame()
	click(t, thin, "Merge feature")
	thin.Frame()
	shot(thin, "detail")
	dt.Frame()
	dt.Frame()
	shot(dt, "detail-wide")

	// A request to merge, in the right panel.
	pa, pt := open(t, gittest.Sample(t))
	pa.forge = forge.Repo{Kind: forge.GitHub, Host: "github.com", Owner: "ada", Name: "engine"}
	pa.Accounts = &Accounts{Merge: func(forge.Repo, int, string) error { return nil },
		Comments: func(forge.Repo, int) ([]forge.Comment, error) { return nil, nil },
		Say:      func(forge.Repo, int, string, string) error { return nil },
		SetDraft: func(forge.Repo, *forge.PullDetail, bool) error { return nil }}
	pa.OpenURL = func(string) {}
	pull := forge.Pull{Number: 12, Title: "Parse the whole file, not its first line alone", Author: "grace", Branch: "feature", Base: "main"}
	pa.viewing = &viewing{pull: pull, row: -1, filesOf: true,
		detail: &forge.PullDetail{Pull: pull, State: "open", Merge: forge.MergeReady,
			Body: "The parser stopped at the **first line**.\nIt reads them all now, and says where it gave up when it does.\n\n## What changed\n\n- `Parse` loops over the lines\n- Errors carry the line\n- [x] tests\n\nSee [the notes](https://example.com).",
			Checks: []forge.Check{{Name: "unit tests", State: forge.CheckPassed, URL: "u"}, {Name: "lint", State: forge.CheckFailed, URL: "u"},
				{Name: "build (macos)", State: forge.CheckRunning, URL: "u"}, {Name: "docs", State: forge.CheckSkipped}},
			Reviews: []forge.Review{{User: "ada", State: forge.ReviewApproved}, {User: "bob", State: forge.ReviewChanges}}},
		files: []git.FileChange{{Status: 'M', Path: "parser.go"}, {Status: 'A', Path: "parser_test.go"}, {Status: 'D', Path: "old/reader.go"}}}
	pa.pulls = []forge.Pull{pull, {Number: 9, Title: "Draw the lanes of a merge", Author: "ada", Branch: "lanes", Base: "main", Draft: true},
		{Number: 7, Title: "Say why a push was refused", Author: "bob", Branch: "push-errors", Base: "release/1.2"}}
	pa.pullsAt = time.Now()
	pa.screen, pa.pullAt = screenPulls, 0
	pt.Frame()
	pt.Frame()
	shot(pt, "request")
	// What was written on it, in place of its files.
	pa.viewing.tab, pa.viewing.talkOf = tabTalk, true
	pa.viewing.saying = newWriter("## It does\n\n- reads **empty** files\n- see `Parse` and [the notes](https://example.com)")
	pa.viewing.talk = []forge.Comment{
		{Author: "ada", Body: "Does it read **empty** files too?", When: time.Date(2026, 1, 2, 10, 4, 0, 0, time.Local)},
		{Author: "bob", State: forge.ReviewChanges, Body: "`Parse` returns early on a blank line:\n\n- see line 42", When: time.Date(2026, 1, 2, 11, 30, 0, 0, time.Local)},
		{Author: "ada", State: forge.ReviewApproved, When: time.Date(2026, 1, 3, 9, 0, 0, 0, time.Local)},
	}
	pt.Frame()
	shot(pt, "request-talk")
	pa.viewing.tab = tabFiles
	pa.viewing.pull.Draft, pa.viewing.detail.Draft = true, true
	pt.Frame()
	shot(pt, "request-draft")
	pa.pulls[0].Fork, pa.pullFind.query = true, "fork"
	pt.Frame()
	shot(pt, "request-find")
	pa.pullFind.query = ""

	// Where HEAD has been.
	fa, ft := open(t, gittest.Sample(t))
	fa.show(screenReflog)
	ft.Frame()
	ft.Frame()
	shot(ft, "reflog")

	// The pages of the settings.
	sa, st := open(t, gittest.Sample(t))
	sa.settingsUI = true
	sa.OpenURL = func(string) {}
	sa.Accounts = &Accounts{
		ClientIDs: map[string]string{"github.com": "hub", "gitlab.com": "lab"},
		Token:     func(host string) string { return map[string]string{"github.com": "token"}[host] },
		Login:     func(forge.Kind, string, string) (string, error) { return "ada", nil },
	}
	for i, name := range []string{"settings-general", "settings-appearance", "settings-terminal", "settings-accounts"} {
		sa.settingsTab = i
		st.Frame()
		shot(st, name)
	}
	// A sign-in waiting for the user.
	waiting := sa.account("gitlab.com")
	waiting.busy, waiting.code, waiting.address = true, "WDJB-MJHT", "https://gitlab.com/oauth/device"
	st.Frame()
	shot(st, "settings-signin")
	waiting.busy, waiting.code = false, ""
	sa.Settings.Hosts = map[string]string{"git.example.org": "gitlab"}
	st.Frame()
	st.Frame()
	shot(st, "settings-token")

	// A tab held by the pointer.
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	s.Open(one.Dir)
	s.Open(two.Dir)
	tt.Frame()
	tt.Frame()
	r, _ := tt.Find(filepath.Base(one.Dir))
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	for dx := float32(5); dx <= 40; dx += 5 {
		tt.Move(r.X+r.W/2+dx, r.Y+r.H/2)
		tt.Frame()
	}
	shot(tt, "tab")
	tt.Release(r.X+r.W/2+40, r.Y+r.H/2)

	// The dialog that clones a repository, with those of the account.
	s.Accounts.Repos = func(kind forge.Kind, host string, sofar func([]forge.Listed)) ([]forge.Listed, error) {
		if host != "github.com" {
			return nil, nil
		}
		return []forge.Listed{
			{Path: "ada/engine", Clone: "https://github.com/ada/engine.git"},
			{Path: "ada/notes", Clone: "https://github.com/ada/notes.git", Private: true},
			{Path: "analytical/difference-engine", Clone: "https://github.com/analytical/difference-engine.git"},
		}, nil
	}
	s.AskClone()
	s.cloning.address, s.cloning.parent = "https://github.com/ada/engine.git", "/Users/ada/code"
	tt.Frame()
	tt.Frame()
	shot(tt, "clone")
	s.cloning.open = false
	tt.Frame()

	// A commit of a rework held by the pointer.
	rs := gittest.Sample(t)
	rs.Commit("One", "one.txt", "1\n")
	rs.Commit("Two", "two.txt", "2\n")
	rs.Commit("Three", "three.txt", "3\n")
	ra, rt := open(t, rs)
	choose(t, rt, "One", locales.MenuRework())
	rt.Frame()
	g, _ := rt.Find(locales.ReworkDrag())
	rt.Press(g.X+g.W/2, g.Y+g.H/2)
	rt.Frame()
	for dy := float32(3); dy <= 12; dy += 3 {
		rt.Move(g.X+g.W/2, g.Y+g.H/2+dy)
		rt.Frame()
	}
	shot(rt, "rework")
	_ = ra

	// The terminal under the panels, after a command.
	if terminal.Load() == nil {
		t.Setenv("SHELL", "/bin/sh")
		ta, tt := open(t, gittest.Sample(t))
		click(t, tt, locales.TerminalButton())
		defer ta.Close()
		until(t, tt, "has the keys", func() bool { return ta.terminal.focused })
		tt.Type("git log --oneline --graph --color")
		tt.Key(0, ui.KeyEnter)
		until(t, tt, "shows the log", func() bool { return strings.Contains(ta.terminal.term.Text(), "Start") })
		shot(tt, "terminal")
		click(t, tt, locales.TerminalMaximize())
		tt.Frame()
		shot(tt, "terminal-max")
	}
}
