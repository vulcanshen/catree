package app

import (
	"testing"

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
