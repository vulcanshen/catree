package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vulcanshen/catree/locales"
)

func TestResolveAConflictSideBySide(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))

	click(t, tt, "README.md")
	if a.resolve == nil || len(a.resolve.picks) != 1 {
		t.Fatalf("resolving %+v", a.resolve)
	}
	wantTexts(t, tt, locales.ConflictOurs(), locales.ConflictTheirs("clash"),
		"# Sample, and more", "# Other", locales.ConflictProgress(0, 1))

	// Nothing is saved until every conflict has its side.
	click(t, tt, locales.ConflictSave())
	if a.resolve == nil || s.Git("diff", "--name-only", "--diff-filter=U") != "README.md" {
		t.Fatal("saved with a conflict left")
	}
	click(t, tt, locales.ConflictUseBoth())
	wantTexts(t, tt, locales.ConflictProgress(1, 1))
	click(t, tt, locales.ConflictSave())
	if a.resolve != nil || a.commitErr != "" {
		t.Fatalf("still resolving; error %q", a.commitErr)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Dir, "README.md")); string(got) != "# Sample, and more\n# Other\n" {
		t.Errorf("README.md holds %q", got)
	}
	if got := s.Git("status", "--porcelain"); got != "M  README.md" {
		t.Errorf("status %q", got)
	}
	wantTexts(t, tt, locales.ProgressResolved())
}
