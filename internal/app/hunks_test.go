package app

import (
	"testing"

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
