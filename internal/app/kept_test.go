package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// What was written of a request to be opened is there when its dialog,
// closed by a key or a click beside it, is opened again for the branch.
func TestWhatWasWrittenOfARequestIsThereWhenItsDialogIsOpenedAgain(t *testing.T) {
	s := gittest.WithRemote(t)
	a, _ := open(t, s)
	a.askPull("feature", false)
	a.drafting.title = "My own title"
	a.drafting.body.set("A long description, written by hand")
	a.drafting.open = false // Escape, or a click beside the dialog
	a.askPull("feature", false)
	if d := a.drafting; !d.open || d.title != "My own title" || d.body.text() != "A long description, written by hand" {
		t.Errorf("opened again: open %v, title %q, says %q", d.open, d.title, d.body.text())
	}
	// For another branch, it is another.
	a.drafting.open = false
	a.askPull("main", false)
	if d := a.drafting; d.body.text() != "" {
		t.Errorf("for another branch it says %q", d.body.text())
	}
}

// A rebase that ended elsewhere, as given up in a terminal, is not the
// one a later rebase is taken for.
func TestARebaseThatEndedElsewhereIsForgotten(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	a.rebasing = &rebaseStep{label: "of before"}
	a.Refresh()
	tt.Frame()
	if a.rebasing != nil {
		t.Errorf("with no rebase under way, one is remembered: %+v", a.rebasing)
	}
}

// A file of what is kept that could not be written is written a while
// later, and what is kept is not taken for written meanwhile.
func TestWhatCouldNotBeKeptInTheFileIsWrittenLater(t *testing.T) {
	a, tt, _, _ := underReview(t)
	file := filepath.Join(a.repo.Dir, ".catree", "drafts.json")
	os.MkdirAll(filepath.Join(file, "in the way"), 0o755)
	keepOn(a, a.viewing, 1, "Kept while the file cannot be written")
	tt.Frame()
	os.Rename(file, file+".aside")
	tt.Frame()
	if _, err := os.Stat(file); err == nil {
		t.Fatal("written again at once, at every frame")
	}
	a.draftsRetry = time.Now().Add(-time.Second)
	tt.Frame()
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "Kept while the file cannot be written") {
		t.Errorf("a while later the file has %q", data)
	}
}

var _ = forge.Pull{}

// Given up with its button, what was written of a request is given up:
// opened again, the dialog is as for a request not begun.
func TestWhatWasWrittenOfARequestGivenUpIsGone(t *testing.T) {
	s := gittest.WithRemote(t)
	a, tt := open(t, s)
	a.askPull("feature", false)
	a.drafting.body.set("A long description, written by hand")
	tt.Frame()
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	a.askPull("feature", false)
	if d := a.drafting; d.body.text() != "" {
		t.Errorf("opened again it says %q", d.body.text())
	}
}

// A rebase stopped at what git tells as something else under way, as a
// merge it makes again, is the app's still.
func TestARebaseStoppedAtAMergeIsRememberedStill(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	a.rebasing = &rebaseStep{label: "under way"}
	a.setDoing(git.Progress{Kind: "merge"})
	if a.rebasing == nil {
		t.Error("forgotten")
	}
}
