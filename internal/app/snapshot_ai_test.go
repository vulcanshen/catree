package app

import (
	"context"
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// TestSnapshotAISplit draws the dialog that parts changes into commits to
// CATREE_SNAPSHOT, for the README: of the repository CATREE_SNAPSHOT_REPO,
// which scripts/demo.py makes with --changes, and of the answer below,
// written for those changes. No model is asked.
func TestSnapshotAISplit(t *testing.T) {
	out, dir := os.Getenv("CATREE_SNAPSHOT"), os.Getenv("CATREE_SNAPSHOT_REPO")
	if out == "" || dir == "" {
		t.Skip("set CATREE_SNAPSHOT to a png path and CATREE_SNAPSHOT_REPO to the repository of scripts/demo.py --changes")
	}
	snapshotLocale(t)
	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.Settings.Theme = os.Getenv("CATREE_SNAPSHOT_THEME")
	a.ops = nil // leave no log in the repository
	a.Go = func(f func()) { f() }
	// The pieces are told by path: README.md, harbor/harbors.csv, main.go
	// and todo.txt, which no commit takes.
	answer := `[{"message": "Tell the phase of the moon with --moon\n\nThe flag prints it after the next tide, and the README says so.", "pieces": [3, 1]},` +
		` {"message": "Add the harbors of Kaohsiung and Saint-Malo", "pieces": [2]}]`
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) { return answer, nil },
	}
	// A model on this computer: the picture names nobody's service.
	a.Settings.AIVendor, a.Settings.AIModel = ai.Local, "local"
	a.Load()
	tt := ui.NewTester(a.View, 1200, 700)
	tt.SetScale(2)
	tt.Frame()
	click(t, tt, locales.WipTitle())
	tt.Frame()
	click(t, tt, locales.AiSplit())
	tt.Frame()
	click(t, tt, locales.AiSplitAsk())
	tt.Frame()
	tt.Frame()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
