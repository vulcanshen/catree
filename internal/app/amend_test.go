package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

func TestAmendWithWhatIsStaged(t *testing.T) {
	s := dirty(t)
	old := s.Git("rev-parse", "HEAD")
	parents := s.Git("log", "-1", "--format=%P")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStage("new.txt"))
	click(t, tt, locales.CommitAmend())
	if a.message != "Merge feature" {
		t.Fatalf("the message offered is %q", a.message)
	}
	click(t, tt, locales.CommitButton())
	if a.commitErr != "" {
		t.Fatal(a.commitErr)
	}
	if got := s.Git("log", "-1", "--format=%s|%P"); got != "Merge feature|"+parents {
		t.Fatalf("HEAD is %q", got)
	}
	if got := s.Git("show", "--name-only", "--format=", "HEAD", "--", "new.txt"); got != "new.txt" || a.amend {
		t.Errorf("new.txt in the commit: %q; still amending %v", got, a.amend)
	}
	if last := a.ops.Last(); last == nil || last.Kind != "amend" {
		t.Fatalf("the step recorded: %+v", last)
	}
	// Undone, the old commit is back, with what was added to it staged.
	click(t, tt, locales.UndoButton())
	if got := s.Git("rev-parse", "HEAD"); got != old {
		t.Errorf("after undo HEAD is %s, want %s", got, old)
	}
	if got := s.Git("status", "--porcelain"); got != "M NOTES.txt\nA  new.txt" {
		t.Errorf("after undo: status %q", got)
	}
}

func TestRewordTheLastCommit(t *testing.T) {
	s := gittest.Sample(t)
	tree := s.Git("rev-parse", "HEAD^{tree}")
	a, tt := open(t, s)
	menu(t, tt, "Merge feature", locales.MenuReword())
	if !a.rewording.open || a.rewording.message != "Merge feature" {
		t.Fatalf("the dialog: %+v", a.rewording)
	}
	tt.Type(", at last")
	tt.Frame()
	click(t, tt, locales.RewordSave())
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge feature, at last" || a.notice != "" {
		t.Errorf("HEAD is %q; notice %q", got, a.notice)
	}
	if got := s.Git("rev-parse", "HEAD^{tree}"); got != tree {
		t.Error("the files of the commit changed")
	}
	wantTexts(t, tt, "Merge feature, at last")

	// Only the commit checked out has the item.
	if err := tt.RightClick("Start"); err != nil {
		t.Fatal(err)
	}
	for _, item := range tt.Menu() {
		if item == locales.MenuReword() {
			t.Error("an older commit can be reworded")
		}
	}
}
