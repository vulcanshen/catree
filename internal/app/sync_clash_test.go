package app

import (
	"errors"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// A branch that cannot be because another has the start of its name is
// said so in plain words, not in git's.
func TestANameThatClashesIsExplained(t *testing.T) {
	a, _ := open(t, gittest.Sample(t))
	err := errors.New("git push: remote: error: cannot lock ref 'refs/heads/feature/x': 'refs/heads/feature' exists; cannot create 'refs/heads/feature/x'\n ! [remote rejected] feature/x -> feature/x (refname conflict)")
	if got, want := a.explain(err), locales.SyncNameClash("feature", "feature/x"); got != want {
		t.Errorf("explained as %q", got)
	}
}
