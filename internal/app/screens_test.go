package app

import (
	"testing"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// The reflog shows in place of the graph, and finds a commit a reset
// left behind: it shows in the panel, and the branch goes back to it.
func TestTheReflog(t *testing.T) {
	s := gittest.Sample(t)
	lost := s.Git("rev-parse", "HEAD")
	s.Git("reset", "-q", "--hard", "HEAD~1")
	a, tt := open(t, s)
	if _, ok := a.rowOf[lost]; ok {
		t.Fatal("the graph has the commit reset away from")
	}
	click(t, tt, locales.ReflogButton())
	tt.Frame()
	tt.Frame()
	if a.screen != screenReflog || len(a.reflog) < 2 {
		t.Fatalf("screen %q, reflog %+v", a.screen, a.reflog)
	}
	wantTexts(t, tt, locales.ReflogAbout(), "HEAD@{0}", "HEAD@{1}", "moving to HEAD~1")
	if a.reflog[1].Hash != lost {
		t.Fatalf("%+v", a.reflog[1])
	}
	// The commit left behind, in the panel.
	click(t, tt, "HEAD@{1}")
	tt.Frame()
	tt.Frame()
	if a.detail == nil || a.detail.Hash != lost {
		t.Fatalf("the panel shows %+v", a.detail)
	}
	// And gone back to.
	choose(t, tt, "HEAD@{1}", locales.MenuCheckoutCommit())
	tt.Frame()
	if got := s.Git("rev-parse", "HEAD"); got != lost {
		t.Errorf("HEAD is %s", got)
	}
	// What is typed is found: the row is chosen, and its commit shown.
	a.reflogAt = -1
	a.reflogFind.query = "MOVING to"
	if rows := a.reflogFound(); len(rows) != 1 || a.reflog[rows[0]].Hash == lost {
		t.Fatalf("found %v", rows)
	}
	a.reflogFind.query = lost[:6]
	tt.Frame()
	// Reset away from, then checked out: it is there twice.
	wantTexts(t, tt, locales.SearchFound(2))
	click(t, tt, locales.SearchNext())
	tt.Frame()
	if a.reflogAt != 0 || a.peek != lost {
		t.Errorf("went to row %d, shows %s", a.reflogAt, a.peek)
	}
	wantTexts(t, tt, locales.SearchCount("1", "2"))
	a.reflogFind.query = "nothing like it"
	tt.Frame()
	wantTexts(t, tt, locales.FindNone())
	a.reflogFind.query = ""
	tt.Frame()

	// The requests are found by what they are, too.
	a.pulls = []forge.Pull{{Number: 1, Title: "One"}, {Number: 2, Title: "Two", Draft: true}, {Number: 3, Title: "Three", Fork: true}}
	for words, want := range map[string]int{"fork": 2, "draft": 1, "open": 0, "#3": 2} {
		a.pullFind.query = words
		if rows := a.pullsFound(); len(rows) == 0 || rows[0] != want {
			t.Errorf("%q finds %v", words, rows)
		}
	}
	a.pulls, a.pullFind.query = nil, ""

	// The button again is the graph again; so is Back.
	click(t, tt, locales.ReflogButton())
	tt.Frame()
	if a.screen != "" || tt.HasText(locales.ReflogAbout()) {
		t.Errorf("screen %q", a.screen)
	}
	a.show(screenReflog)
	tt.Frame()
	click(t, tt, locales.DiffBack())
	tt.Frame()
	if a.screen != "" {
		t.Errorf("screen %q", a.screen)
	}
	// A repository on no host says so in place of the requests.
	click(t, tt, "PR/MR")
	tt.Frame()
	wantTexts(t, tt, locales.PullsNoHost())
}

// What somebody wrote keeps its lines, as the hosts show it, and code
// between fences is left as it is.
func TestTheLinesOfWhatIsWritten(t *testing.T) {
	got := brokenLines("One\ntwo\n\n- a\n- b\n```\ncode\nmore\n```\nend")
	if want := "One  \ntwo\n\n- a  \n- b  \n```\ncode\nmore\n```\nend"; got != want {
		t.Errorf("%q", got)
	}
}

// The sign beside the remotes is that of their host: of the kind the app
// knows it as, whatever its name, else told from its address.
func TestTheSignOfAHost(t *testing.T) {
	for _, c := range []struct {
		kind          forge.Kind
		address, want string
	}{
		{forge.GitHub, "git@github.com:ada/engine.git", "GitHub"},
		{forge.GitLab, "https://code.example.com/ada/engine.git", "GitLab"},
		{"", "https://bitbucket.org/ada/engine.git", "Bitbucket"},
		{"", "git@Gitee.com:ada/engine.git", "Gitee"},
		{"", "/srv/git/engine.git", ""},
	} {
		if sign, name := hostMark(c.kind, c.address); name != c.want || (sign == nil) != (name == "") {
			t.Errorf("%s: %q", c.address, name)
		}
	}
}
