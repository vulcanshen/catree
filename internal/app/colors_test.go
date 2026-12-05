package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// colorOf returns the color of the commit with a subject.
func colorOf(t *testing.T, a *App, subject string) ui.Color {
	t.Helper()
	for i, c := range a.commits {
		if c.Subject == subject {
			return a.color(a.graph.Tag(i + a.offset()))
		}
	}
	t.Fatalf("no commit %q", subject)
	return ui.Color{}
}

func TestBranchesKeepTheirColors(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	tt.Frame()
	_ = tt
	main := colorOf(t, a, "Merge feature")
	feature := colorOf(t, a, "Add the parser")
	if main == feature {
		t.Fatal("main and feature have the same color")
	}
	// The commits of main are of its color, those it shares with feature
	// too: the root is the trunk's.
	for _, subject := range []string{"Rename the notes", "Describe the project", "Start"} {
		if got := colorOf(t, a, subject); got != main {
			t.Errorf("%q is not of the color of main", subject)
		}
	}
	// The label of a branch is of the color of its line, a remote branch
	// of that of the branch of its name.
	if a.refColor(git.Ref{Kind: git.Branch, Name: "feature"}) != feature ||
		a.refColor(git.Ref{Kind: git.Remote, Name: "origin/feature"}) != feature ||
		a.refColor(git.Ref{Kind: git.Branch, Name: "main"}) != main {
		t.Error("the labels are not of the colors of their branches")
	}

	// Checked out elsewhere, with changes to commit and another branch
	// made: every branch keeps its color.
	s.Git("checkout", "-q", "feature")
	s.Git("checkout", "-q", "-b", "another")
	s.Commit("On another", "another.txt", "x\n")
	s.Write("new.txt", "new\n")
	a.Load()
	tt.Frame()
	if colorOf(t, a, "Merge feature") != main || colorOf(t, a, "Add the parser") != feature {
		t.Error("a branch changed color as the graph changed")
	}
	// The changes not committed are of the color of the branch they are on.
	if a.color(a.graph.Tag(0)) != colorOf(t, a, "On another") {
		t.Error("the uncommitted changes are not of the color of their branch")
	}

	// And another theme gives other colors, each branch its own still.
	a.Settings.Theme = "Catppuccin Latte"
	tt.Frame()
	light := colorOf(t, a, "Merge feature")
	a.Settings.Theme = "Catppuccin Mocha"
	tt.Frame()
	if dark := colorOf(t, a, "Merge feature"); dark == light {
		t.Error("the color of main is the same in Latte and Mocha")
	}
}

// A branch merged and deleted is named by the message of its merge, as
// git writes it.
func TestAMergedBranchIsNamedByItsMerge(t *testing.T) {
	s := gittest.New(t)
	s.Commit("Start", "README.md", "# Sample\n")
	s.Git("checkout", "-q", "-b", "fix/login")
	s.Commit("Fix the login", "login.txt", "fixed\n")
	s.Git("checkout", "-q", "main")
	s.Commit("Go on", "README.md", "# Sample\nmore\n")
	s.Git("merge", "-q", "--no-ff", "--no-edit", "fix/login")
	s.Git("branch", "-q", "-D", "fix/login")
	a, _ := open(t, s)
	if got := s.Git("log", "-1", "--format=%s"); got != "Merge branch \x27fix/login\x27" {
		t.Fatalf("the merge says %q", got)
	}
	if got, want := colorOf(t, a, "Fix the login"), a.branchColor("fix/login"); got != want {
		t.Errorf("the commit of the deleted branch is %v, want the color of its name, %v", got, want)
	}
	if colorOf(t, a, "Go on") != a.branchColor("main") || colorOf(t, a, "Start") != a.branchColor("main") {
		t.Error("the commits of main are not of its color")
	}
}

// However many branches, no two have the same color, and main has the
// first of the theme.
func TestEveryBranchHasItsOwnColor(t *testing.T) {
	s := gittest.Sample(t)
	const n = 40
	for i := range n {
		s.Git("checkout", "-q", "-b", fmt.Sprintf("b%02d", i), "v1")
		s.Commit(fmt.Sprintf("On b%02d", i), fmt.Sprintf("b%02d.txt", i), "x\n")
	}
	s.Git("checkout", "-q", "main")
	a, _ := open(t, s)
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	seen := map[ui.Color]string{}
	for _, ref := range a.refs {
		if ref.Kind != git.Branch {
			continue
		}
		c := a.refColor(ref)
		if other, ok := seen[c]; ok {
			t.Errorf("%s and %s have the same color", ref.Name, other)
		}
		seen[c] = ref.Name
		// The commits of the branch are of the color of its label.
		if ref.Name != "main" && ref.Name != "feature" {
			if got := colorOf(t, a, "On "+ref.Name); got != c {
				t.Errorf("the commit of %s is not of its color", ref.Name)
			}
		}
	}
	if len(seen) != n+2 {
		t.Errorf("%d branches have colors, want %d", len(seen), n+2)
	}
	if a.branchColor("main") != a.theme.Color("blue") {
		t.Error("main has not the first color of the theme")
	}
}
