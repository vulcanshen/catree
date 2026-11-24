package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/locales"
)

func TestDiscardAFileAndUndo(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())

	// A file git knows goes back to what it was.
	menu(t, tt, "NOTES.txt", locales.MenuDiscard("NOTES.txt"))
	if got := s.Git("status", "--porcelain"); got != "?? new.txt" || a.notice != "" {
		t.Fatalf("after the discard: status %q, notice %q", got, a.notice)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "discard" || last.Label != "NOTES.txt" {
		t.Fatalf("the step recorded: %+v", last)
	}
	// One it does not know is deleted.
	menu(t, tt, "new.txt", locales.MenuDiscard("new.txt"))
	if got := s.Git("status", "--porcelain"); got != "" || a.wip {
		t.Fatalf("after the second discard: status %q", got)
	}

	click(t, tt, locales.UndoButton())
	click(t, tt, locales.UndoButton())
	if got := s.Git("status", "--porcelain"); got != dirtyStatus || a.notice != "" {
		t.Fatalf("after undoing both: status %q, notice %q", got, a.notice)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Dir, "NOTES.txt")); string(got) != "one\ntwo\nthree\nfour\n" {
		t.Errorf("NOTES.txt holds %q", got)
	}
	click(t, tt, locales.RedoButton())
	if got := s.Git("status", "--porcelain"); got != "?? new.txt" {
		t.Errorf("after redo: status %q", got)
	}
}

func TestDiscardAll(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	// Of the panel, not of a file: a file's menu is about that file.
	if err := tt.RightClick("NOTES.txt"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), locales.MenuDiscardAll()) {
		t.Fatalf("the menu of a file has %q", tt.Menu())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	menu(t, tt, locales.StagingUnstaged(2), locales.MenuDiscardAll())
	if got := s.Git("status", "--porcelain"); got != "" || a.notice != "" {
		t.Fatalf("status %q, notice %q", got, a.notice)
	}
	click(t, tt, locales.UndoButton())
	if got := s.Git("status", "--porcelain"); got != dirtyStatus {
		t.Errorf("after undo: status %q", got)
	}
}

// Undo does not write over what was changed since the discard.
func TestUndoOfADiscardKeepsLaterChanges(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	menu(t, tt, "NOTES.txt", locales.MenuDiscard("NOTES.txt"))
	s.Write("NOTES.txt", "something new\n")
	a.Refresh()
	tt.Frame()
	click(t, tt, locales.UndoButton())
	if a.notice != locales.UndoLocalChanges() {
		t.Errorf("notice %q", a.notice)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Dir, "NOTES.txt")); string(got) != "something new\n" {
		t.Errorf("NOTES.txt holds %q", got)
	}
}
