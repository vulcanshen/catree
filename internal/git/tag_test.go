package git_test

import (
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
)

func TestCheckoutRemote(t *testing.T) {
	s := gittest.WithRemote(t)
	r := open(t, s.Dir)

	// No local branch of that name: one is made, tracking the remote's.
	local, err := r.CheckoutRemote("origin/topic/remote-only")
	if err != nil || local != "topic/remote-only" {
		t.Fatalf("%q, %v", local, err)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "topic/remote-only" {
		t.Errorf("on %s", got)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/topic/remote-only" {
		t.Errorf("upstream %s", got)
	}

	// A local branch of that name: it is checked out as it is.
	before := s.Git("rev-parse", "feature")
	if local, err := r.CheckoutRemote("origin/feature"); err != nil || local != "feature" {
		t.Fatalf("%q, %v", local, err)
	}
	if got := s.Git("rev-parse", "--abbrev-ref", "HEAD"); got != "feature" || s.Git("rev-parse", "feature") != before {
		t.Errorf("on %s", got)
	}
}

func TestTags(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	start := s.Git("rev-parse", "v1~1")

	if err := r.CreateTag("light", start, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.CreateTag("release/2.0", start, "The second release\n\nWith notes."); err != nil {
		t.Fatal(err)
	}
	if s.Git("cat-file", "-t", "light") != "commit" || s.Git("cat-file", "-t", "release/2.0") != "tag" {
		t.Error("the kinds of the tags")
	}
	if s.Git("rev-parse", "release/2.0^{commit}") != start {
		t.Error("the annotated tag is not on the commit")
	}
	if got := s.Git("tag", "-l", "--format=%(contents)", "release/2.0"); got != "The second release\n\nWith notes." {
		t.Errorf("message %q", got)
	}
	if err := r.CreateTag("light", start, ""); err == nil {
		t.Error("made a tag that exists")
	}

	if err := r.DeleteTag("light"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("tag"); got != "release/2.0\nv1" {
		t.Errorf("tags %q", got)
	}

	for name, want := range map[string]bool{
		"v1.0": true, "release/2.0": true, "版本-1.0": true,
		"": false, "with space": false, "-dash": false, "a..b": false,
	} {
		if got := r.ValidTagName(name); got != want {
			t.Errorf("%q: valid %v, want %v", name, got, want)
		}
	}
}
