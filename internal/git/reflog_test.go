package git_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

func TestReflog(t *testing.T) {
	s := gittest.Sample(t)
	head := s.Git("rev-parse", "HEAD")
	s.Git("checkout", "-q", "feature")
	entries, err := open(t, s.Dir).Reflog()
	if err != nil || len(entries) < 2 {
		t.Fatal(entries, err)
	}
	e := entries[0]
	if e.Hash != s.Git("rev-parse", "feature") || e.Selector != "HEAD@{0}" || e.Said != "checkout: moving from main to feature" {
		t.Errorf("%+v", e)
	}
	if entries[1].Selector != "HEAD@{1}" || entries[1].Hash != head {
		t.Errorf("%+v", entries[1])
	}
	if e.When.IsZero() {
		t.Errorf("when %v", e.When)
	}
}
