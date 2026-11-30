package app

import (
	"context"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/locales"
)

// What is put away is named, to be found by, or not: the dialog takes a
// name, which a model may suggest from the changes, and without one the
// stash is as git names it.
func TestAStashIsNamed(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.StashButton())
	// Nothing is put away before it is said to, and no model is offered
	// where none is chosen.
	if !a.stashing.open || s.Git("stash", "list") != "" || tt.HasText(locales.AiName()) {
		t.Fatal("the dialog")
	}
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	tt.Frame()
	if a.stashing.open || s.Git("status", "--porcelain") != dirtyStatus {
		t.Fatal("given up, and something was done")
	}

	var asked []ai.Question
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return "\"Notes   reworded, half done.\"\nBecause the notes changed.", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	click(t, tt, locales.StashButton())
	click(t, tt, locales.AiName())
	tt.Frame()
	tt.Frame()
	if len(asked) != 1 || a.stashing.name != "Notes reworded, half done" || a.stashing.err != "" {
		t.Fatalf("asked %d times: %q, %q", len(asked), a.stashing.name, a.stashing.err)
	}
	if q := asked[0].User; !strings.Contains(q, "NOTES.txt") || !strings.Contains(q, "<diff>") {
		t.Errorf("the question:\n%s", q)
	}
	if s.Git("stash", "list") != "" {
		t.Fatal("put away before it was said to")
	}
	// The name is the user's to change.
	a.stashing.name = "Notes, half done"
	tt.Frame()
	click(t, tt, locales.StashDo())
	tt.Frame()
	if got := s.Git("stash", "list"); !strings.HasSuffix(got, ": Notes, half done") || s.Git("status", "--porcelain") != "" {
		t.Fatalf("the stash: %q", got)
	}
	wantTexts(t, tt, "Notes, half done")
}
