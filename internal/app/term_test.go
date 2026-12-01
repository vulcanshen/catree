package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// needTerminal skips a test where the terminal's library is not at hand.
func needTerminal(t *testing.T) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skip("no terminal:", err)
	}
	t.Setenv("SHELL", "/bin/sh")
}

// shut closes the app and waits for the shell of its terminal to end:
// on Windows a program that runs keeps its directory, which the test
// could not then take away.
func shut(a *App) {
	term := a.terminal.term
	a.Close()
	ended(term)
}

func ended(term *terminal.Terminal) {
	if term == nil {
		return
	}
	select {
	case <-term.Done():
	case <-time.After(10 * time.Second):
	}
	if runtime.GOOS == "windows" {
		time.Sleep(3 * time.Second)
	}
}

// until builds frames until ok, for a while.
func until(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); {
		if time.Now().After(end) {
			t.Fatalf("never %s", what)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}

func TestTheTerminalRunsInTheRepository(t *testing.T) {
	needTerminal(t)
	s := gittest.Sample(t)
	a, tt := open(t, s)
	click(t, tt, locales.TerminalButton())
	tt.Frame()
	p := &a.terminal
	if !p.open || p.term == nil {
		t.Fatalf("the terminal is open: %v, with %v: %v", p.open, p.term, p.err)
	}
	defer shut(a)
	until(t, tt, "has the keys", func() bool { return p.focused })

	// What is typed is the shell's, in the repository: a branch made
	// there shows in the sidebar.
	tt.Type("pwd; git branch from-the-terminal")
	tt.Key(0, ui.KeyEnter)
	until(t, tt, "says where it is", func() bool { return strings.Contains(p.term.Text(), real(t, s.Dir)) })
	until(t, tt, "shows the branch", func() bool {
		a.Refresh()
		return tt.HasText("from-the-terminal")
	})

	// Hidden, the shell runs on, and what it showed is there again.
	click(t, tt, locales.TerminalHide())
	tt.Frame()
	if p.open || p.term == nil {
		t.Fatalf("hidden, the terminal is open: %v, with %v", p.open, p.term)
	}
	click(t, tt, locales.TerminalButton())
	tt.Frame()
	if !strings.Contains(p.term.Text(), "git branch from-the-terminal") {
		t.Errorf("shown again, the terminal has %q", p.term.Text())
	}

	// The shell's end closes the pane.
	until(t, tt, "has the keys again", func() bool { return p.focused })
	tt.Type("exit")
	tt.Key(0, ui.KeyEnter)
	until(t, tt, "closes", func() bool { return !p.open && p.term == nil })
}

func TestClosingATabEndsItsTerminal(t *testing.T) {
	needTerminal(t)
	s, tt := shell(t)
	if err := s.Open(gittest.Sample(t).Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a := s.tabs[0]
	click(t, tt, locales.TerminalButton())
	tt.Frame()
	term := a.terminal.term
	if term == nil {
		t.Fatal("no terminal:", a.terminal.err)
	}
	// Once the shell has shown something: ended as it starts, on Windows,
	// it leaves a program that keeps the directory.
	until(t, tt, "shows the shell", func() bool { return strings.TrimSpace(term.Text()) != "" })
	s.Close(0)
	select {
	case <-term.Done():
	case <-time.After(10 * time.Second):
		t.Error("the shell runs on")
	}
	ended(term)
}

func TestTheTerminalOfTheSettings(t *testing.T) {
	needTerminal(t)
	a, tt := open(t, gittest.Sample(t))
	// Its own font and size, before a Nerd Font for the icons.
	a.Settings.TerminalFont, a.Settings.TerminalFontSize = "Menlo", 16
	if f := a.terminalFont(); !strings.HasPrefix(f.Family, "Menlo") || f.Size != 16 {
		t.Errorf("the font is %+v", f)
	}
	if got := nerdFont([]string{"Menlo", "Hack Nerd Font", "Hack Nerd Font Mono"}); got != "Hack Nerd Font Mono" {
		t.Errorf("for the icons, %q", got)
	}
	// Its own program, with arguments.
	a.Settings.TerminalShell = "/bin/sh -c 'echo from-the-settings; sleep 5'"
	if runtime.GOOS == "windows" {
		// Two seconds of it, and no more: the ping outlives the cmd that
		// started it, and keeps the directory until it ends, which the
		// wait of ended must outlast.
		a.Settings.TerminalShell = `cmd /c "echo from-the-settings & ping -n 3 127.0.0.1 > nul"`
	}
	click(t, tt, locales.TerminalButton())
	defer shut(a)
	if a.terminal.term == nil {
		t.Fatal("no terminal:", a.terminal.err)
	}
	until(t, tt, "runs the program", func() bool { return strings.Contains(a.terminal.term.Text(), "from-the-settings") })
}

func TestTheTerminalTakesAllTheRoom(t *testing.T) {
	needTerminal(t)
	a, tt := open(t, gittest.Sample(t))
	click(t, tt, locales.TerminalButton())
	defer shut(a)
	tt.Frame()
	wantTexts(t, tt, "Merge feature")
	_, rows := a.terminal.term.Size()

	// Maximized, the panels make room; the shell is the same.
	term := a.terminal.term
	click(t, tt, locales.TerminalMaximize())
	tt.Frame()
	tt.Frame()
	if tt.HasText("Merge feature") {
		t.Error("the graph shows over the terminal maximized")
	}
	if _, now := a.terminal.term.Size(); now <= rows || a.terminal.term != term {
		t.Errorf("maximized, the terminal has %d rows, after %d", now, rows)
	}
	// And back, by the same button.
	click(t, tt, locales.TerminalRestore())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, "Merge feature")
	if _, now := a.terminal.term.Size(); now != rows {
		t.Errorf("restored, the terminal has %d rows, after %d", now, rows)
	}
}

// real is a path without its symbolic links, as a shell says it.
func real(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
