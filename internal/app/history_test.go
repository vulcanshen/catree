package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func choose(t *testing.T, tt *ui.Tester, on string, item ...string) {
	t.Helper()
	if err := tt.RightClick(on); err != nil {
		t.Fatalf("right click %q: %v\ntexts: %q", on, err, tt.Texts())
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(item...); err != nil {
		t.Fatalf("%v: the menu has %q", err, tt.Menu())
	}
	tt.Frame()
	tt.Frame()
}

func TestFileHistory(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a fourth", "NOTES.txt", "one\ntwo\nthree\nfour\n")
	a, tt := open(t, s)
	click(t, tt, "Merge feature")

	// From the menu of a file of a commit: the commits that changed it,
	// through its rename, the newest selected and its diff shown.
	click(t, tt, "Add a fourth")
	choose(t, tt, "NOTES.txt", locales.MenuFileHistory())
	h := a.history
	if h == nil || len(h.revs) != 3 {
		t.Fatalf("the history is %+v", h)
	}
	wantTexts(t, tt, locales.HistoryCount(3), "Rename the notes", locales.DiffRenamedFrom("notes.txt"), "Describe the project")
	if tt.HasText("Merge feature") {
		t.Error("the graph still shows under the history")
	}
	if a.diff == nil {
		t.Fatal("no diff of the newest commit")
	}
	if added, deleted := a.diff.Stats(); added != 1 || deleted != 0 {
		t.Errorf("the newest commit adds %d and deletes %d lines", added, deleted)
	}

	// Another commit of the list: its diff, and the commit in the right
	// panel.
	click(t, tt, "Describe the project")
	tt.Frame()
	if added, _ := a.diff.Stats(); added != 3 {
		t.Errorf("the first commit adds %d lines, want 3", added)
	}
	if subject(a) != "Describe the project" {
		t.Errorf("%q is selected in the graph", subject(a))
	}
	wantTexts(t, tt, "A longer explanation,\nover two lines.")

	// Esc goes back to the graph, that commit selected.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.history != nil || a.open != nil || !tt.HasText("Merge feature") || subject(a) != "Describe the project" {
		t.Errorf("after Esc: history %v, diff %v, %q selected", a.history != nil, a.open != nil, subject(a))
	}
}

func TestBlame(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a fourth", "NOTES.txt", "one\ntwo\nthree\nfour\n")
	a, tt := open(t, s)

	// From the diff of a file: the commits that wrote its lines, not the
	// lines themselves, which the diff under them shows.
	click(t, tt, "Add a fourth")
	click(t, tt, "NOTES.txt")
	click(t, tt, locales.BlameButton())
	tt.Frame()
	b := a.blame
	if b == nil || len(b.lines) != 4 {
		t.Fatalf("the blame is %+v", b)
	}
	wantTexts(t, tt, "Ada", locales.BlameAt(b.rev[:7]))
	if b.list.Label(0) != "Add a fourth" || b.list.Label(1) != "Describe the project" {
		t.Error("the rows of the blame are not its commits")
	}
	// Under their commits, the newest first, over what it did to the file.
	if len(b.groups) != 2 || b.groups[0].Subject != "Add a fourth" || len(b.groups[1].lines) != 3 {
		t.Fatalf("the commits of the blame are %+v", b.groups)
	}
	wantTexts(t, tt, locales.BlameLines(1), locales.BlameLines(3), locales.DiffAtCommit(b.groups[0].Hash[:7]))
	if added, deleted := a.diff.Stats(); added != 1 || deleted != 0 {
		t.Errorf("the diff of the newest adds %d and deletes %d lines", added, deleted)
	}

	// A commit of the list is selected, for the right panel.
	click(t, tt, "Describe the project")
	tt.Frame()
	if subject(a) != "Describe the project" || a.open.path != "notes.txt" {
		t.Errorf("the row selected %q, and shows %q", subject(a), a.open.path)
	}

	// And from there the history of the file.
	click(t, tt, locales.HistoryButton())
	tt.Frame()
	if a.blame != nil || a.history == nil || len(a.history.revs) != 3 {
		t.Fatalf("after History: blame %v, history %+v", a.blame != nil, a.history)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// A file with changes not committed: its new lines have no commit.
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\nfive\n")
	a.Refresh()
	tt.Frame()
	click(t, tt, locales.WipTitle())
	choose(t, tt, "NOTES.txt", locales.MenuBlame())
	if b = a.blame; b == nil || len(b.lines) != 5 || b.lines[4].Hash != "" {
		t.Fatalf("the blame of the work tree is %+v", b)
	}
	wantTexts(t, tt, locales.BlameNow(), locales.BlameUncommitted(), locales.DiffWorkFile())
	if b.groups[0].Hash != "" {
		t.Errorf("what is not committed comes after %q", b.groups[0].Subject)
	}

	// A file not committed yet has neither.
	s.Write("new.txt", "new\n")
	a.Refresh()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("new.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.MenuFileHistory()); err == nil {
		t.Error("a new file has a history to show")
	}
}
