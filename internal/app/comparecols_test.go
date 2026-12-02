package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A file chosen among those that differ shows under each commit as it is
// there, with no mark to press: all of it under the base when the base
// has it, how it differs under the others, and that it is the same where
// it is.
func TestTheFileChosenShowsUnderEachCommit(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	hash := func(subject string) string {
		for _, cm := range a.commits {
			if cm.Subject == subject {
				return cm.Hash
			}
		}
		t.Fatalf("no commit %q", subject)
		return ""
	}
	start, parser, merge := hash("Start"), hash("Add the parser"), hash("Merge feature")
	for _, h := range []string{start, parser, merge} {
		a.compareAdd(h)
	}
	a.show(screenCompare)
	tt.Frame()
	tt.Frame()
	cmp := &a.compare
	if cmp.columnsOf != "" || a.compareColumnsShow() {
		t.Fatal("columns show before a file is chosen")
	}
	click(t, tt, "parser.go")
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if !a.compareColumnsShow() || len(cmp.columns) != 3 {
		t.Fatalf("the columns: %q, %d of them", cmp.columnsOf, len(cmp.columns))
	}
	// The newest is the base, and shows all of the file; the one before
	// it has it the same, and Start, which has none yet, is without it.
	if col := cmp.columns[merge]; cmp.base != merge || col.diff == nil || !col.diff.ExpandUnchanged {
		t.Errorf("under the base: %+v", col)
	}
	if col := cmp.columns[parser]; !col.same {
		t.Errorf("under one that has it the same: %+v", col)
	}
	if col := cmp.columns[start]; col.diff == nil || col.same || col.none {
		t.Errorf("under one without it: %+v", col)
	}
	wantTexts(t, tt, locales.CompareSameHere())

	// The sidebar has the names of the files, the base over them, and the
	// words that narrow them: the file chosen is chosen still among those
	// left, and with none left the sidebar is theirs still.
	if !a.compareNamed() {
		t.Fatal("the sidebar does not name the files")
	}
	wantTexts(t, tt, locales.CompareFind(), locales.DetailFiles(len(a.compareAll())))
	cmp.find.query, cmp.find.filter = "PARS", true
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if rows := a.compareRows(); len(rows) != 1 || cmp.at != 0 || rows[0].path != "parser.go" || !a.compareColumnsShow() {
		t.Fatalf("narrowed: %d rows, row %d chosen", len(rows), cmp.at)
	}
	cmp.find.query = "no such file"
	tt.Frame()
	tt.Frame()
	if !a.compareNamed() || len(a.compareRows()) != 0 {
		t.Fatalf("with none left: named %v, %d rows", a.compareNamed(), len(a.compareRows()))
	}
	wantTexts(t, tt, locales.FindNone(), locales.CompareFind())
	// Not leaving out, it finds: the files are all there, the one found
	// is gone to, and the others stand back.
	cmp.find.query, cmp.find.filter = "pars", false
	tt.Frame()
	a.fileStep(true, true)
	tt.Frame()
	rows := a.compareRows()
	if len(rows) != len(a.compareAll()) || !a.fileHit("parser.go") || a.fileHit("NOTES.txt") || cmp.at < 0 || rows[cmp.at].path != "parser.go" {
		t.Fatalf("searched: %d rows, at %d", len(rows), cmp.at)
	}
	wantTexts(t, tt, locales.SearchModeFind(), locales.SearchModeFilter(), locales.SearchCount("1", "1"))
	// Escape lets go of the file chosen before it leaves the screen.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.screen != screenCompare || cmp.at >= 0 {
		t.Fatalf("after Escape: on %q, row %d", a.screen, cmp.at)
	}
	a.fileStep(true, true)
	tt.Frame()
	// In what the files change, git is asked: the file whose changes have
	// the words is found, by no part of its name.
	cmp.findIn, cmp.find.query = true, "func Parse"
	tt.Frame()
	if a.filesSearched() {
		t.Fatal("found before git was asked")
	}
	a.findInFiles()
	tt.Frame()
	tt.Frame()
	if !a.filesSearched() || !a.fileHit("parser.go") || a.fileHit("NOTES.txt") {
		t.Fatalf("in the changes: searched %v, has %v", a.filesSearched(), cmp.findHas)
	}
	cmp.findIn = false
	cmp.find.query, cmp.find.filter = "", false
	tt.Frame()
	tt.Frame()
	click(t, tt, "parser.go")
	tt.Frame()
	tt.Frame()
	tt.Frame()

	// With Start as the base, which has no such file, its column says so.
	a.compareBase(start)
	tt.Frame()
	tt.Frame()
	click(t, tt, "parser.go")
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if col := cmp.columns[start]; col == nil || !col.none {
		t.Errorf("under a base without it: %+v", col)
	}
	if col := cmp.columns[merge]; col == nil || col.diff == nil {
		t.Errorf("under one that adds it: %+v", col)
	}
	wantTexts(t, tt, locales.CompareNoFile())
}
