package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func subject(a *App) string {
	if c := a.commitAt(a.chosen); c != nil {
		return c.Subject
	}
	return ""
}

func TestSearchCommits(t *testing.T) {
	s := gittest.Sample(t)
	hash := s.Git("rev-parse", "v1")
	a, tt := open(t, s)

	// Cmd+F puts the focus in the field; what is typed selects the first
	// commit that has it.
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("the")
	tt.Frame()
	if len(a.search.hits) != 3 {
		t.Fatalf("%d commits found, want 3", len(a.search.hits))
	}
	first := subject(a)
	wantTexts(t, tt, locales.SearchCount("1", "3"))

	// Enter goes to the next, around the end, and Shift+Enter back.
	seen := map[string]bool{first: true}
	for range 2 {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		seen[subject(a)] = true
	}
	if len(seen) != 3 || !seen["Add the parser"] || !seen["Rename the notes"] || !seen["Describe the project"] {
		t.Errorf("Enter went through %v", seen)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if subject(a) != first {
		t.Errorf("after the last comes %q, not the first, %q", subject(a), first)
	}

	// Shift+Enter goes back: from the first, around to the last.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	second := subject(a)
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if subject(a) != first {
		t.Errorf("Shift+Enter went from %q to %q, not back to %q", second, subject(a), first)
	}

	// By the start of a hash, and by author; nothing found says so.
	a.search.query = hash[:6]
	a.findFrom(true, true)
	tt.Frame()
	if subject(a) != "Describe the project" {
		t.Errorf("the hash found %q", subject(a))
	}
	a.search.query = "ADA"
	tt.Frame()
	if len(a.found()) != 5 {
		t.Errorf("%d commits of Ada, want 5", len(a.found()))
	}
	// By the name of a branch or a tag on it.
	a.search.query = "v1"
	if hits := a.found(); len(hits) != 1 || a.commits[hits[0]].Subject != "Describe the project" {
		t.Errorf("the tag found %v", hits)
	}
	a.search.query = "no such thing"
	tt.Frame()
	wantTexts(t, tt, locales.SearchNone())
	if subject(a) != "Describe the project" {
		t.Errorf("finding nothing moved the selection to %q", subject(a))
	}
}

// The search looks in what the commits change when asked to: git is
// asked with Enter, and the commits that added or took away the words
// are found, whatever is said of them.
func TestSearchInWhatCommitsChange(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	click(t, tt, locales.SearchInside())
	tt.Frame()
	if !a.search.inside {
		t.Fatal("it does not look in what they change")
	}
	a.search.query = "package parser"
	tt.Frame()
	if a.searching() || len(a.found()) != 0 {
		t.Errorf("found before git was asked: %v", a.found())
	}
	a.findInside()
	tt.Frame()
	hits := a.found()
	if len(hits) != 1 || a.commits[hits[0]].Subject != "Add the parser" || !a.searching() {
		t.Fatalf("found %v", hits)
	}
	if got := a.commits[a.chosen-a.offset()].Subject; got != "Add the parser" {
		t.Errorf("it went to %q", got)
	}
	// The file in which the commit changes the words says them, and
	// they are to be found in its diff; another file says nothing.
	hash := a.commits[hits[0]].Hash
	if got := a.insideIn(hash, "parser.go"); got != "package parser" {
		t.Errorf("in the file that has them: %q of %v", got, a.search.insideHas)
	}
	if got := a.insideIn(hash, "README.md"); got != "" {
		t.Errorf("in a file without them: %q", got)
	}
	tt.Frame()
	if a.detail == nil || len(a.detail.Files) != 1 {
		t.Fatalf("its files: %+v", a.detail)
	}
	wantTip(t, tt, "package parser", locales.SearchInsideHere("package parser"))
	a.openCommitFile(a.detail.Files[0])
	if a.openFind != "package parser" {
		t.Errorf("to find in its diff: %q", a.openFind)
	}
	tt.Frame()
	tt.Frame()
	if a.diff == nil || a.openFind != "" {
		t.Errorf("found in its diff: %q", a.openFind)
	}
	a.closeDiff()
	tt.Frame()
	// Other words are not found until git is asked for them.
	a.search.query = "Parser"
	tt.Frame()
	if a.searching() || len(a.found()) != 0 {
		t.Errorf("of other words: %v", a.found())
	}
	// Back in what is said of them, the same words find by their names.
	click(t, tt, locales.SearchInside())
	tt.Frame()
	if hits := a.found(); len(hits) != 1 || a.commits[hits[0]].Subject != "Add the parser" {
		t.Errorf("by what is said of them: %v", hits)
	}
}
