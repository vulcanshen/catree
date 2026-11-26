package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// menu opens the context menu of the first element showing text and
// chooses an item of it.
func menu(t *testing.T, tt *ui.Tester, text, item string) {
	t.Helper()
	if err := tt.RightClick(text); err != nil {
		t.Fatalf("right-click %q: %v", text, err)
	}
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("choose %q of %q: %v\nthe menu has %q", item, text, err, tt.Menu())
	}
	tt.Frame()
}

func current(s *gittest.Repo) string { return s.Git("rev-parse", "--abbrev-ref", "HEAD") }

func branches(s *gittest.Repo) string {
	return strings.ReplaceAll(s.Git("branch", "--format=%(refname:short)"), "\n", " ")
}

func TestCheckoutFromTheSidebar(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)

	// The branch checked out offers neither to check it out nor to delete it.
	tt.RightClick("main")
	if items := tt.Menu(); !slices.Equal(items, []string{locales.MenuCheckout("main"), locales.MenuRename(), "-", locales.MenuDelete("main")}) {
		t.Errorf("menu of main: %q", items)
	}
	if err := tt.ChooseMenuItem(locales.MenuCheckout("main")); err == nil {
		t.Error("the branch checked out can be checked out")
	}
	tt.CloseMenu()

	menu(t, tt, "feature", locales.MenuCheckout("feature"))
	if current(s) != "feature" {
		t.Fatalf("on %s after the menu", current(s))
	}
	// HEAD's commit is selected, and the step can be undone.
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Add the parser" {
		t.Errorf("row %d chosen", a.chosen)
	}
	click(t, tt, locales.UndoButton())
	if current(s) != "main" {
		t.Errorf("on %s after undo", current(s))
	}

	// A double click checks out too.
	click(t, tt, "feature")
	click(t, tt, "feature")
	if current(s) != "feature" {
		t.Errorf("on %s after a double click", current(s))
	}
}

func TestCheckoutFromTheGraph(t *testing.T) {
	s := gittest.Sample(t)
	_, tt := open(t, s)
	// A commit with a branch offers the branch, then the commit itself.
	menu(t, tt, "Add the parser", locales.MenuCheckout("feature"))
	if current(s) != "feature" {
		t.Fatalf("on %s", current(s))
	}
	menu(t, tt, "Start", locales.MenuCheckoutCommit())
	if current(s) != "HEAD" || s.Git("log", "-1", "--format=%s") != "Start" {
		t.Errorf("on %s at %q", current(s), s.Git("log", "-1", "--format=%s"))
	}
	click(t, tt, locales.UndoButton())
	if current(s) != "feature" {
		t.Errorf("on %s after undo", current(s))
	}
}

func TestCheckoutRefusedSaysWhy(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("parser.go", "package changed\n")
	a, tt := open(t, s)
	menu(t, tt, "Start", locales.MenuCheckoutCommit()) // which has no parser.go
	if current(s) != "main" || !strings.Contains(a.notice, "parser.go") {
		t.Errorf("on %s, notice %q", current(s), a.notice)
	}
	if a.ops.Last() != nil {
		t.Error("a step was recorded for an operation that failed")
	}
}

func TestCreateBranch(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	menu(t, tt, "Describe the project", locales.MenuCreateBranch())
	wantTexts(t, tt, locales.BranchCreateTitle(), locales.BranchCreateCheckout())

	// A name git refuses, then one taken: the dialog stays and says why.
	tt.Type("bad name")
	click(t, tt, locales.BranchCreate())
	wantTexts(t, tt, locales.BranchNameInvalid())
	a.dialog.name = "feature"
	click(t, tt, locales.BranchCreate())
	wantTexts(t, tt, locales.BranchNameTaken())
	if branches(s) != "feature main" {
		t.Fatalf("branches %q", branches(s))
	}

	a.dialog.name = "topic"
	click(t, tt, locales.BranchCreate())
	if a.dialog.open || current(s) != "topic" || s.Git("rev-parse", "topic") != s.Git("rev-parse", "v1") {
		t.Fatalf("open %v, on %s", a.dialog.open, current(s))
	}
	wantTexts(t, tt, "topic")
	click(t, tt, locales.UndoButton())
	if current(s) != "main" || branches(s) != "feature main" {
		t.Errorf("after undo: on %s, branches %q", current(s), branches(s))
	}

	// Without checking it out, HEAD stays and the commit stays selected.
	menu(t, tt, "Start", locales.MenuCreateBranch())
	tt.Type("root")
	click(t, tt, locales.BranchCreateCheckout())
	click(t, tt, locales.BranchCreate())
	if current(s) != "main" || branches(s) != "feature main root" {
		t.Errorf("on %s, branches %q", current(s), branches(s))
	}
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Start" {
		t.Errorf("row %d chosen", a.chosen)
	}

	// Enter in the name creates it too.
	menu(t, tt, "Start", locales.MenuCreateBranch())
	tt.Type("by-enter")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if current(s) != "by-enter" {
		t.Errorf("on %s after Enter", current(s))
	}
}

func TestDeletingABranchWithCommitsOfItsOwnAsks(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("checkout", "-q", "-b", "topic", "v1")
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	s.Git("config", "branch.topic.remote", "origin")
	s.Git("config", "branch.topic.merge", "refs/heads/topic")
	s.Git("checkout", "-q", "main")
	a, tt := open(t, s)

	menu(t, tt, "topic", locales.MenuDelete("topic"))
	wantTexts(t, tt, locales.DeleteAskTitle("topic"), locales.DeleteAskMessage(2))
	if branches(s) != "feature main topic" {
		t.Fatalf("deleted before the answer: %q", branches(s))
	}
	click(t, tt, locales.DialogCancel())
	if a.deleting.open || branches(s) != "feature main topic" {
		t.Fatalf("after Cancel: asking %v, branches %q", a.deleting.open, branches(s))
	}

	menu(t, tt, "topic", locales.MenuDelete("topic"))
	click(t, tt, locales.DeleteAskConfirm())
	if branches(s) != "feature main" || tt.HasText("Two") {
		t.Fatalf("after Delete: branches %q", branches(s))
	}
	// Undone, the branch is back with its commits and its upstream.
	click(t, tt, locales.UndoButton())
	wantTexts(t, tt, "topic", "One", "Two")
	if got := s.Git("config", "branch.topic.merge"); got != "refs/heads/topic" {
		t.Errorf("upstream after undo: %q", got)
	}
}

func TestRenameAndDeleteBranch(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	feature := s.Git("rev-parse", "feature")

	menu(t, tt, "feature", locales.MenuRename())
	wantTexts(t, tt, locales.BranchRenameTitle("feature"))
	if a.dialog.name != "feature" {
		t.Errorf("the dialog starts with %q", a.dialog.name)
	}
	a.dialog.name = "parser"
	click(t, tt, locales.BranchRename())
	if branches(s) != "main parser" {
		t.Fatalf("branches %q", branches(s))
	}

	// Merged into main, it goes without a question.
	menu(t, tt, "parser", locales.MenuDelete("parser"))
	if a.deleting.open || branches(s) != "main" {
		t.Fatalf("asking %v, branches %q after deleting", a.deleting.open, branches(s))
	}
	click(t, tt, locales.UndoButton())
	if branches(s) != "main parser" || s.Git("rev-parse", "parser") != feature {
		t.Errorf("branches %q after undoing the deletion", branches(s))
	}
	click(t, tt, locales.UndoButton())
	if branches(s) != "feature main" {
		t.Errorf("branches %q after undoing the renaming", branches(s))
	}
}

// The requests to merge that are open on the host show in the sidebar and
// on their branches, whose menus open their pages, or the page that opens
// one for a branch the remote has.
func TestTheRequestsToMerge(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	s.Git("branch", "pushed", "v1")
	s.Git("update-ref", "refs/remotes/origin/pushed", "v1")
	s.Git("branch", "-q", "--set-upstream-to=origin/pushed", "pushed")
	a, tt := open(t, s)
	asked := 0
	a.Accounts = &Accounts{Pulls: func(repo forge.Repo) ([]forge.Pull, error) {
		asked++
		if repo.Path() != "ada/engine" {
			t.Errorf("asked for %+v", repo)
		}
		return []forge.Pull{{Number: 12, Title: "Parse it all", Author: "grace", Branch: "feature", Base: "main", URL: "https://github.com/ada/engine/pull/12"}}, nil
	}}
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	a.Load()
	tt.Frame()
	wantTexts(t, tt, locales.SidebarPulls("PR"), "Parse it all")
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "#12"); n < 2 {
		t.Errorf("#12 shows %d times: on the request and on its branch", n)
	}
	// Read again right after, the host is not asked again.
	a.Load()
	tt.Frame()
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}

	// A click shows the branch of the request; its menu opens its page.
	click(t, tt, "Parse it all")
	tt.Frame()
	if got := a.chosenHash(); got != s.Git("rev-parse", "feature") {
		t.Errorf("chosen %s", got)
	}
	choose(t, tt, "Parse it all", locales.MenuPullBrowse("PR", "12"))
	// The branch has the same item; one without a request, on the remote,
	// has the page that opens one; one not there has neither.
	if err := tt.RightClick("feature"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuPullBrowse("PR", "12")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	if err := tt.RightClick("pushed"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuPullNew("PR", "pushed")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	want := []string{"https://github.com/ada/engine/pull/12", "https://github.com/ada/engine/pull/12", "https://github.com/ada/engine/compare/pushed?expand=1"}
	if !slices.Equal(opened, want) {
		t.Errorf("opened %q", opened)
	}
	if err := tt.RightClick("main"); err != nil {
		t.Fatal(err)
	}
	for _, item := range tt.Menu() {
		if strings.Contains(item, "PR") {
			t.Errorf("main, which is on no remote, has %q", item)
		}
	}
}
