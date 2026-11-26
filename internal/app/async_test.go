package app

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A window runs its work on other goroutines and applies what they found
// one piece at a time, drawing frames in between: frames that show the
// repository half read. An asyncApp does the same, with a frame after
// every piece.
type asyncApp struct {
	t  *testing.T
	a  *App
	tt *ui.Tester

	mu      sync.Mutex
	queue   []func()
	working sync.WaitGroup
}

func openAsync(t *testing.T, s *gittest.Repo) *asyncApp {
	t.Helper()
	repo, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	x := &asyncApp{t: t, a: New(repo)}
	x.a.Go = func(f func()) {
		x.working.Add(1)
		go func() { defer x.working.Done(); f() }()
	}
	x.a.Post = func(f func()) {
		x.mu.Lock()
		x.queue = append(x.queue, f)
		x.mu.Unlock()
	}
	x.a.Load()
	x.tt = ui.NewTester(x.a.View, 1400, 860)
	x.settle()
	return x
}

// settle waits for the work to end, with a frame after each piece posted.
func (x *asyncApp) settle() {
	x.t.Helper()
	for {
		x.tt.Frame() // a frame before the work says anything
		x.working.Wait()
		x.mu.Lock()
		queue := x.queue
		x.queue = nil
		x.mu.Unlock()
		if len(queue) == 0 {
			return
		}
		for _, f := range queue {
			f()
			x.tt.Frame()
		}
	}
}

func (x *asyncApp) click(text string) {
	x.t.Helper()
	if err := x.tt.Click(text); err != nil {
		x.t.Fatalf("click %q: %v\ntexts: %q", text, err, x.tt.Texts())
	}
	x.settle()
}

func (x *asyncApp) commitAll(message string) {
	x.t.Helper()
	x.click(locales.WipTitle())
	x.click(locales.StagingStageAll())
	x.click(locales.CommitMessage())
	x.tt.Type(message)
	x.settle()
	x.click(locales.CommitButton())
}

func TestAsyncCommitUndoRedo(t *testing.T) {
	s := dirty(t)
	x := openAsync(t, s)
	x.commitAll("Add things")
	if got := s.Git("log", "-1", "--format=%s"); got != "Add things" {
		t.Fatalf("HEAD is %q", got)
	}
	x.click(locales.UndoButton())
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge feature" {
		t.Fatalf("after undo, HEAD is %q", got)
	}
	x.click(locales.RedoButton())
	if got := s.Git("log", "-1", "--format=%s"); got != "Add things" {
		t.Fatalf("after redo, HEAD is %q", got)
	}
}

// With changes left after the commit, and a commit selected further down.
func TestAsyncUndoWithChangesLeft(t *testing.T) {
	s := dirty(t)
	x := openAsync(t, s)
	x.click(locales.WipTitle())
	x.click(locales.StagingStage("new.txt"))
	x.click(locales.CommitMessage())
	x.tt.Type("Add new")
	x.settle()
	x.click(locales.CommitButton())
	x.click("Start") // the last row
	x.click(locales.UndoButton())
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge feature" {
		t.Fatalf("after undo, HEAD is %q", got)
	}
	// What the commit had is staged again, beside what was never staged
	// (" M", whose first space the helper trims).
	if got := s.Git("status", "--porcelain"); got != "M NOTES.txt\nA  new.txt" {
		t.Fatalf("status after undo: %q", got)
	}
	x.click(locales.RedoButton())
	x.click("Describe the project")
	x.click("notes.txt")
	x.click(locales.UndoButton())
}

func (x *asyncApp) menu(text, item string) {
	x.t.Helper()
	if err := x.tt.RightClick(text); err != nil {
		x.t.Fatalf("right-click %q: %v", text, err)
	}
	if err := x.tt.ChooseMenuItem(item); err != nil {
		x.t.Fatalf("choose %q: %v", item, err)
	}
	x.settle()
}

func TestAsyncBranches(t *testing.T) {
	s := gittest.Sample(t)
	x := openAsync(t, s)
	x.menu("feature", locales.MenuCheckout("feature"))
	if current(s) != "feature" {
		t.Fatalf("on %s", current(s))
	}
	x.menu("Start", locales.MenuCreateBranch())
	x.tt.Type("topic")
	x.settle()
	x.click(locales.BranchCreate())
	if current(s) != "topic" {
		t.Fatalf("on %s", current(s))
	}
	x.menu("feature", locales.MenuDelete("feature"))
	x.click(locales.UndoButton())
	x.click(locales.UndoButton())
	x.click(locales.UndoButton())
	if current(s) != "main" || branches(s) != "feature main" {
		t.Errorf("on %s, branches %q", current(s), branches(s))
	}
}

func TestAsyncRefresh(t *testing.T) {
	s := gittest.Sample(t)
	x := openAsync(t, s)
	x.click("Start")
	s.Write("new.txt", "new\n")
	x.a.Refresh()
	x.settle()
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "Made outside")
	x.a.Refresh()
	x.settle()
	if !x.tt.HasText("Made outside") {
		t.Errorf("texts %q", x.tt.Texts())
	}
}
