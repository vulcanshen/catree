package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// commitAll stages everything and commits it from the window.
func commitAll(t *testing.T, tt *ui.Tester, message string) {
	t.Helper()
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStageAll())
	click(t, tt, locales.CommitMessage())
	tt.Type(message)
	tt.Frame()
	click(t, tt, locales.CommitButton())
}

func TestUndoAndRedoACommit(t *testing.T) {
	s := dirty(t)
	old := s.Git("rev-parse", "HEAD")
	a, tt := open(t, s)
	if a.ops.Last() != nil {
		t.Fatal("a step before anything was done")
	}
	commitAll(t, tt, "Add things")
	made := s.Git("rev-parse", "HEAD")
	if last := a.ops.Last(); last == nil || last.Kind != "commit" || last.Label != "Add things" {
		t.Fatalf("the step recorded: %+v", last)
	}

	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "HEAD"); got != old {
		t.Fatalf("HEAD after undo is %s, want %s", got, old)
	}
	if tt.HasText("Add things") || len(a.commits) != 5 || a.notice != "" {
		t.Errorf("after undo: %d commits, notice %q", len(a.commits), a.notice)
	}
	// What was committed is staged again, its row selected: as it was
	// before Commit was pressed.
	if !a.onWIP() {
		t.Errorf("row %d chosen after undo, want the uncommitted changes", a.chosen)
	}
	wantTexts(t, tt, locales.StagingUnstaged(0), locales.StagingStaged(2), "NOTES.txt", "new.txt")
	if got := s.Git("status", "--porcelain"); got != "M  NOTES.txt\nA  new.txt" {
		t.Errorf("status after undo: %q", got)
	}

	click(t, tt, locales.RedoButton())
	if got := s.Git("rev-parse", "HEAD"); got != made {
		t.Fatalf("HEAD after redo is %s, want %s", got, made)
	}
	wantTexts(t, tt, "Add things")
	if a.ops.Next() != nil {
		t.Error("still a step to redo")
	}
}

func TestUndoKeysStayInTheMessage(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStage("new.txt"))
	click(t, tt, locales.CommitMessage())
	tt.Type("Add new")
	tt.Frame()
	click(t, tt, locales.CommitButton())

	// Typing the next message, Cmd+Z takes back the typing, not the commit.
	click(t, tt, locales.CommitMessage())
	tt.Type("Oops")
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "Add new" {
		t.Fatalf("Cmd+Z in the message undid the commit: HEAD is %q", got)
	}
	if a.message == "Oops" {
		t.Error("Cmd+Z in the message did not take the typing back")
	}
}

func TestUndoKeys(t *testing.T) {
	s := dirty(t)
	_, tt := open(t, s)
	commitAll(t, tt, "Add things")
	click(t, tt, "Add things") // the focus on the graph
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge feature" {
		t.Errorf("after Cmd+Z, HEAD is %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "Add things" {
		t.Errorf("after Shift+Cmd+Z, HEAD is %q", got)
	}
}

func TestUndoRefusedSaysWhy(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "changed\n")
	a, tt := open(t, s)
	commitAll(t, tt, "Change the notes")

	// A commit made elsewhere.
	s.Write("NOTES.txt", "changed again\n")
	s.Git("commit", "-q", "-am", "Made in a terminal")
	a.Refresh()
	tt.Frame()
	click(t, tt, locales.UndoButton())
	wantTexts(t, tt, locales.UndoChangedOutside(), "Made in a terminal")
}

// A button that is off says why under the pointer that rests on it.
func TestWhyAButtonIsOff(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	if got := a.cannotCommit(); got != locales.OffNoMessage() {
		t.Errorf("without a message: %q", got)
	}
	wantTip(t, tt, locales.CommitButton(), locales.OffNoMessage())
	// As large off as on: what is beside it does not move.
	off, _ := tt.Find(locales.CommitButton())
	wantTip(t, tt, locales.RedoButton(), locales.RedoNothing())
	click(t, tt, locales.CommitButton()) // off: nothing is committed
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge feature" {
		t.Errorf("a button that is off committed: HEAD is %q", got)
	}
	click(t, tt, locales.CommitMessage())
	tt.Type("Add new")
	tt.Frame()
	if got := a.cannotCommit(); got != locales.OffNothingStaged() {
		t.Errorf("with nothing staged: %q", got)
	}
	wantTip(t, tt, locales.CommitButton(), locales.OffNothingStaged())
	click(t, tt, locales.StagingStage("new.txt"))
	tt.Frame()
	if got := a.cannotCommit(); got != "" {
		t.Errorf("with a message and a file staged: %q", got)
	}
	if on, _ := tt.Find(locales.CommitButton()); on != off {
		t.Errorf("the button is at %v on, and at %v off", on, off)
	}
	wantTip(t, tt, locales.StagingStage("NOTES.txt"), "")
	click(t, tt, locales.StagingStage("NOTES.txt"))
	tt.Frame()
	wantTip(t, tt, locales.StagingStageAll(), locales.OffNoUnstaged())
	click(t, tt, locales.StagingStageAll()) // heard by nothing
	if got := s.Git("status", "--short"); !strings.Contains(got, "A  new.txt") {
		t.Errorf("status %q", got)
	}
}
