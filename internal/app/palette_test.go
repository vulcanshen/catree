package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestRankCommands(t *testing.T) {
	cmds := []Command{{Name: "Fetch", Detail: "Get what the remotes have"}, {Name: "Check out feature"}, {Name: "Go to feature"},
		{Name: "推送", English: "Push"}}
	names := func(query string) (out []string) {
		for _, cmd := range rank(cmds, query) {
			out = append(out, cmd.Name)
		}
		return out
	}
	for query, want := range map[string][]string{
		"":        {"Fetch", "Check out feature", "Go to feature", "推送"},
		"pu":      {"推送"},                                          // by its name in English
		"fe":      {"Fetch", "Check out feature", "Go to feature"}, // at the start of a word, as they came
		"gtf":     {"Go to feature"},                               // its letters in order
		"remotes": {"Fetch"},                                       // in what it does
		"zzz":     nil,
	} {
		got := names(query)
		if len(got) != len(want) {
			t.Errorf("%q finds %q, want %q", query, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%q finds %q, want %q", query, got, want)
				break
			}
		}
	}
}

func TestCommandPalette(t *testing.T) {
	s := gittest.Sample(t)
	hash := s.Git("rev-parse", "v1")
	a, tt := open(t, s)

	// Cmd+P opens it; what is typed finds a command, and Enter runs it.
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	wantTexts(t, tt, locales.FetchButton(), locales.MenuCheckout("feature"), locales.CmdGoTo("v1"))
	tt.Type("check feat")
	tt.Frame()
	if tt.HasText(locales.FetchTooltip()) {
		t.Error("Fetch still shows for what was typed")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.palette.open {
		t.Fatal("the palette is still open")
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "feature" {
		t.Errorf("on %q after the command, want feature", got)
	}

	// The arrows choose among the commands found.
	a.openPalette()
	tt.Frame()
	tt.Type("go to")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.palette.row != 1 {
		t.Fatalf("Down chose row %d", a.palette.row)
	}
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if a.palette.row != 0 {
		t.Errorf("Up chose row %d", a.palette.row)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.palette.open {
		t.Error("Esc left the palette open")
	}

	// Two letters of a hash are enough to find its commit.
	if cmds := a.commitCommands(hash[:2]); len(cmds) == 0 || a.commitCommands(hash[:1]) != nil {
		t.Errorf("%d commits for two letters of a hash, %d for one", len(cmds), len(a.commitCommands(hash[:1])))
	}

	// The start of a hash goes to its commit; a click runs a command too.
	a.openPalette()
	tt.Frame()
	tt.Type(hash[:6])
	tt.Frame()
	click(t, tt, locales.CmdGoTo(hash[:7]))
	tt.Frame()
	if a.palette.open || subject(a) != "Describe the project" {
		t.Errorf("after the hash: open %v, %q selected", a.palette.open, subject(a))
	}
}

func TestPaletteNamesInEnglish(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hant" })
	defer i18n.SetLocaleFunc(nil)
	a, tt := open(t, gittest.Sample(t))
	a.openPalette()
	tt.Frame()
	tt.Type("check out feat")
	tt.Frame()
	wantTexts(t, tt, locales.MenuCheckout("feature"), locales.In("").MenuCheckout("feature"))
	if locales.MenuCheckout("feature") == locales.In("").MenuCheckout("feature") {
		t.Fatal("the names are not in another language")
	}
}

func TestPaletteCommandsOfTheWindow(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	if err := s.Open(one.Dir); err != nil {
		t.Fatal(err)
	}
	if err := s.Open(two.Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tabs, _ := s.Tabs()
	tabs[1].openPalette()
	tt.Frame()
	tt.Type("switch")
	tt.Frame()
	click(t, tt, locales.CmdSwitchTab(filepath.Base(one.Dir)))
	tt.Frame()
	if _, active := s.Tabs(); active != 0 {
		t.Errorf("tab %d shown after the command", active)
	}
}
