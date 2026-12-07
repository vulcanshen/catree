package app

import (
	"os"
	"path/filepath"
	"strings"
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

// A file that could not be kept resolved stays as the user resolved it,
// with what failed said over it: saved again, nothing is picked anew.
func TestAConflictNotSavedKeepsWhatWasPicked(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	a.resolve.typed[0] = "# Typed by hand"
	tt.Frame()

	// Git stages nothing while something else holds the index.
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	click(t, tt, locales.ConflictSave())
	if os.Remove(lock) != nil {
		t.Fatal("the lock is gone: git staged over it")
	}
	r := a.resolve
	if r == nil || !r.typing[0] || r.typed[0] != "# Typed by hand" {
		t.Fatalf("not saved, resolving %+v", r)
	}
	if r.err == "" || !tt.HasText(r.err) {
		t.Errorf("what failed, %q, is not said: %q", r.err, tt.Texts())
	}
	if a.busy {
		t.Fatal("busy still")
	}

	click(t, tt, locales.ConflictSave())
	if a.resolve != nil {
		t.Fatalf("still resolving: %q", r.err)
	}
	if got := s.Git("show", ":README.md"); got != "# Typed by hand" {
		t.Errorf("README.md is staged as %q", got)
	}
}

// A conflict that could not be saved after the user left it says what
// failed where the commit is written: it is not shown to say it over.
func TestAConflictNotSavedAndLeftSaysSoStill(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	a.resolve.typed[0] = "# Typed by hand"
	tt.Frame()
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(lock)
	// Left before git answers.
	run := a.Go
	a.Go = func(f func()) { a.closeDiff(); run(f) }
	a.saveResolved()
	a.Go = run
	tt.Frame()
	// Which file it was of is said: the one it is told beside is another.
	if !strings.HasPrefix(a.commitErr, "README.md: ") {
		t.Errorf("said %q", a.commitErr)
	}
	if a.resolve != nil || a.commitErr == "" || a.busy {
		t.Errorf("resolving %+v, said %q, busy %v", a.resolve, a.commitErr, a.busy)
	}
}
