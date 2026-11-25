package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A file with a change near its top and another near its end.
func twoChanges(t *testing.T) *gittest.Repo {
	s := gittest.Sample(t)
	s.Commit("Add a list", "list.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n")
	s.Write("list.txt", "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\n")
	return s
}

func TestStageAndUnstageOneChangeOfAFile(t *testing.T) {
	s := twoChanges(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")
	if a.diff == nil || len(a.diff.Hunks()) != 2 || !a.diff.HunkActions {
		t.Fatalf("the diff: %+v", a.diff)
	}

	// The second change alone is staged; the first is left.
	a.applyHunk(1)
	tt.Frame()
	if got := s.Git("show", ":list.txt"); got != "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12" {
		t.Fatalf("the index has %q", got)
	}
	if got := s.Git("status", "--porcelain"); got != "MM list.txt" {
		t.Fatalf("status %q", got)
	}
	wantTexts(t, tt, locales.StagingUnstaged(1), locales.StagingStaged(1))
	// The file is still shown, with the change that is left.
	if a.diff == nil || len(a.diff.Hunks()) != 1 || a.openStaged {
		t.Fatalf("after staging: diff %v, staged side %v", a.diff, a.openStaged)
	}

	// From the staged side, it is taken out again.
	a.stagedRow = 0
	a.openChange(a.status[0], true)
	tt.Frame()
	a.applyHunk(0)
	tt.Frame()
	if got := s.Git("status", "--porcelain"); got != "M list.txt" {
		t.Errorf("after unstaging: status %q", got)
	}
	// Nothing is lost of the file.
	if got := s.Git("diff", "--stat"); got == "" {
		t.Error("the work tree lost its changes")
	}
}

// A file added whole has no part to stage alone.
func TestNoPartsOfANewFile(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "new.txt")
	if a.diff == nil || a.diff.HunkActions {
		t.Errorf("the diff of a new file offers its parts: %+v", a.diff)
	}
}

func TestDiscardOneChangeOfAFileAndUndo(t *testing.T) {
	s := twoChanges(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")

	// The first change is thrown away; the second is left, and shown.
	a.discardPart(inHunk(a.diff, 0))
	tt.Frame()
	if got := read(t, s, "list.txt"); got != "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\n" {
		t.Fatalf("the file has %q", got)
	}
	if a.diff == nil || len(a.diff.Hunks()) != 1 {
		t.Fatalf("after the discard the diff is %+v", a.diff)
	}
	// Undo puts it back, and redo throws it away again.
	a.Undo()
	tt.Frame()
	if got := read(t, s, "list.txt"); got != "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\n" || a.notice != "" {
		t.Fatalf("after undo the file has %q, notice %q", got, a.notice)
	}
	a.Redo()
	tt.Frame()
	if got := read(t, s, "list.txt"); got != "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\n" || a.notice != "" {
		t.Fatalf("after redo the file has %q, notice %q", got, a.notice)
	}
}

func read(t *testing.T, s *gittest.Repo, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.Dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStageAndDiscardSingleLines(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a list", "list.txt", "1\n2\n3\n")
	s.Write("list.txt", "1\na\nb\nc\n3\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")
	wantTexts(t, tt, locales.LinesHint())

	// One of the three lines added is staged: the line deleted stays.
	a.diff.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 2, End: 2}, true)
	tt.Frame()
	wantTexts(t, tt, locales.LinesSelected(1))
	click(t, tt, locales.LinesStage())
	if got := s.Git("show", ":list.txt"); got != "1\n2\nb\n3" {
		t.Fatalf("the index has %q", got)
	}
	// The deletion alone, then: the line of the old side.
	a.diff.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1}, true)
	tt.Frame()
	click(t, tt, locales.LinesStage())
	if got := s.Git("show", ":list.txt"); got != "1\nb\n3" {
		t.Fatalf("after the deletion the index has %q", got)
	}

	// A line of what is left is thrown away, of the file.
	a.diff.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 3, End: 3}, true)
	tt.Frame()
	click(t, tt, locales.LinesDiscard())
	if got := read(t, s, "list.txt"); got != "1\na\nb\n3\n" {
		t.Fatalf("the file has %q", got)
	}

	// And one staged is taken out again.
	a.openChange(a.status[0], true)
	tt.Frame()
	tt.Frame()
	a.diff.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, true)
	tt.Frame()
	click(t, tt, locales.LinesUnstage())
	if got := s.Git("show", ":list.txt"); got != "1\n3" {
		t.Fatalf("after unstaging the line the index has %q", got)
	}
}

func TestChooseLinesWithThePointer(t *testing.T) {
	s := twoChanges(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")

	// A press that takes the caret to a line chooses it.
	a.observeDiff(ui.InputEvent{Kind: ui.InputPointerDown})
	a.diff.GoToHunk(0)
	tt.Frame()
	r, ok := a.diff.SelectedLines()
	if !ok || r.Start != 1 || r.End != 1 {
		t.Fatalf("the press chose %+v, %v", r, ok)
	}
	wantTexts(t, tt, locales.LinesSelected(1))
	// Held, it chooses to where the caret goes.
	a.diff.GoToHunk(1)
	tt.Frame()
	if r, _ = a.diff.SelectedLines(); r.Start != 1 || r.End != 10 {
		t.Fatalf("the drag chose %+v", r)
	}
	wantTexts(t, tt, locales.LinesSelected(2))
	// Let go, the caret moving chooses nothing more.
	a.observeDiff(ui.InputEvent{Kind: ui.InputPointerUp})
	a.diff.GoToHunk(0)
	tt.Frame()
	if r, _ = a.diff.SelectedLines(); r.Start != 1 || r.End != 10 {
		t.Fatalf("the caret alone chose %+v", r)
	}

	// The Undo of the menus, which comes to the diff, is the window's.
	a.discardPart(inHunk(a.diff, 0))
	tt.Frame()
	a.observeDiff(ui.InputEvent{Kind: ui.InputCommand, Text: "undo"})
	tt.Frame()
	if got := read(t, s, "list.txt"); got != "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\n" {
		t.Fatalf("after the menu's undo the file has %q", got)
	}
}
