package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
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

// onLabel opens the context menu of a ref's label on the row of a commit
// in the graph: the one along the row whose menu has item.
func onLabel(t *testing.T, tt *ui.Tester, subject, item string) {
	t.Helper()
	r, ok := tt.Find(subject)
	if !ok {
		t.Fatalf("no row %q", subject)
	}
	for x := r.X; x < r.X+r.W; x += 6 {
		tt.RightClickAt(x, r.Y+r.H/2)
		if slices.Contains(tt.Menu(), item) {
			return
		}
		tt.CloseMenu()
		tt.Frame()
	}
	t.Fatalf("no label on the row %q has a menu with %q", subject, item)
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
	if items := tt.Menu(); !slices.Equal(items, []string{locales.MenuCheckout("main"), locales.MenuPull("main"), locales.MenuPush("main"), "-", locales.MenuRename(), locales.MenuNewWorktree(), "-", locales.MenuDelete("main"), "-", locales.MenuHide(), locales.MenuSolo()}) {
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
	// The label of a branch on a commit has the menu of the branch, over
	// that of the commit; the row has the menu of the commit alone.
	onLabel(t, tt, "Add the parser", locales.MenuCheckout("feature"))
	items := tt.Menu()
	if at := slices.Index(items, locales.MenuCheckoutCommit()); items[0] != locales.MenuCheckout("feature") || at < 1 || items[at-1] != "-" ||
		!slices.Contains(items, locales.MenuRename()) || !slices.Contains(items, locales.MenuCopySHA()) {
		t.Errorf("the menu of the label: %q", items)
	}
	tt.CloseMenu()
	tt.Frame()
	tt.RightClick("Add the parser")
	if items := tt.Menu(); len(items) == 0 || items[0] != locales.MenuCheckoutCommit() ||
		slices.Contains(items, locales.MenuCheckout("feature")) || slices.Contains(items, locales.MenuRename()) {
		t.Errorf("the menu of the row: %q", items)
	}
	tt.CloseMenu()
	tt.Frame()
	menu(t, tt, "feature", locales.MenuCheckout("feature"))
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
	// Of every branch: Current shows the history of one alone.
	a.setAll(true)
	tt.Frame()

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

// Whether a branch alone has commits not known, it is not deleted: the
// user was not asked, and git deletes it merged or not.
func TestABranchIsNotDeletedWhenItsCommitsCannotBeCounted(t *testing.T) {
	s := gittest.Sample(t)
	// A branch at a commit whose parent the repository has not: its
	// commits are not counted, and git deletes it all the same.
	who := "Ada <ada@example.com> 1 +0000"
	s.Write(".git/lost", "tree "+s.Git("rev-parse", "HEAD^{tree}")+"\nparent "+strings.Repeat("1", 40)+
		"\nauthor "+who+"\ncommitter "+who+"\n\nLost\n")
	s.Git("update-ref", "refs/heads/lost", s.Git("hash-object", "-t", "commit", "-w", ".git/lost"))
	a, tt := open(t, s)
	if _, err := a.repo.OnlyOn("lost"); err == nil {
		t.Fatal("the commits of a branch with a parent missing are counted")
	}
	a.deleteBranch("lost")
	tt.Frame()
	if branches(s) != "feature lost main" {
		t.Errorf("branches %q: deleted without asking", branches(s))
	}
	if a.notice == "" {
		t.Error("nothing is said of the branch not deleted")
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
	a.Accounts = &Accounts{Pulls: func(repo forge.Repo, sofar func([]forge.Pull)) ([]forge.Pull, error) {
		asked++
		// The first time each page shows as it comes; read again, the
		// list there is stays until all of the new one is read.
		if first := asked == 1; (sofar != nil) != first {
			t.Errorf("asked %d times, pages shown as they come: %v", asked, sofar != nil)
		}
		if repo.Path() != "ada/engine" {
			t.Errorf("asked for %+v", repo)
		}
		return []forge.Pull{{Number: 12, Title: "Parse it all", Author: "grace", Branch: "feature", Base: "main", URL: "https://github.com/ada/engine/pull/12"}}, nil
	}}
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	a.Load()
	tt.Frame()
	// Not in the sidebar: on their own screen, by the toolbar's button.
	if tt.HasText("Parse it all") {
		t.Error("the requests show before they are asked for")
	}
	click(t, tt, "PR (1)") // the button says how many
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.SidebarPulls("PR"), "Parse it all")
	// It is in the list alone: its branch does not tell of it.
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "#12"); n != 1 {
		t.Errorf("#12 shows %d times", n)
	}
	// Read again right after, the host is not asked again.
	a.Load()
	tt.Frame()
	// Once when the repository was read, once when the screen was shown.
	if asked != 2 {
		t.Errorf("asked %d times", asked)
	}

	// A click shows the branch of the request; its menu opens its page.
	click(t, tt, "Parse it all")
	tt.Frame()
	if got := a.chosenHash(); got != s.Git("rev-parse", "feature") {
		t.Errorf("chosen %s", got)
	}
	choose(t, tt, "Parse it all", locales.MenuPullBrowse("PR", "12"))
	// The screen of the requests has no sidebar: they are of the host, and
	// have all the width. Back at the graph, it is there again.
	slid := func() {
		for range 20 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	slid()
	if _, ok := tt.Access(locales.SidebarLabel()); ok {
		t.Error("the sidebar shows beside the requests")
	}
	a.show(screenPulls)
	slid()
	if _, ok := tt.Access(locales.SidebarLabel()); !ok {
		t.Error("back at the graph, the sidebar does not show")
	}
	// The branch has nothing of it in its menu; one without a request, on
	// the remote, has the page that opens one; one not there has neither.
	if err := tt.RightClick("feature"); err != nil {
		t.Fatal(err)
	}
	for _, item := range tt.Menu() {
		if strings.Contains(item, "PR") {
			t.Errorf("feature, which has a request, has %q", item)
		}
	}
	tt.Frame()
	if err := tt.RightClick("pushed"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuPullNew("PR", "pushed")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	want := []string{"https://github.com/ada/engine/pull/12", "https://github.com/ada/engine/compare/pushed?expand=1"}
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

// A request shows in the right panel: what the host says of it, and the
// files it changes, each with its diff. It is opened from a branch, and
// merged, asked first.
func TestARequestInTheApp(t *testing.T) {
	s := gittest.WithRemote(t)
	// The remote is a directory: only its name is GitHub's, and git is
	// told to go to the directory for it. Nothing leaves the computer.
	local := s.Git("remote", "get-url", "origin")
	s.Git("config", "url."+local+".insteadOf", "https://github.com/ada/engine.git")
	s.Git("remote", "set-url", "origin", "https://github.com/ada/engine.git")
	if got := s.Git("remote", "get-url", "origin"); got != local {
		t.Fatalf("git would go to %s", got)
	}
	head := s.Git("rev-parse", "origin/topic/remote-only")
	a, tt := open(t, s)
	pull := forge.Pull{Number: 12, Title: "Parse it all", Author: "grace", Branch: "topic/remote-only", Base: "main", URL: "https://github.com/ada/engine/pull/12"}
	var opened []forge.NewPull
	var made []forge.Pull // those opened, the newest first, which the host lists then
	var merged []string
	state, ready := "open", forge.MergeReady
	draft, denied := false, false
	var drafts []bool
	var pictured []string
	a.Pictures = &Pictures{At: func(repo forge.Repo, key, address string, anywhere bool) ([]byte, error) {
		pictured = append(pictured, key+" "+address)
		return nil, forge.ErrNoAvatar
	}}
	pull.Avatar = "https://avatars.example/grace"
	talk := []forge.Comment{{Author: "ada", Body: "Does it read **empty** files?"}, {Author: "bob", State: forge.ReviewChanges, Body: "Not yet."}}
	var sent []string
	approved := false // by the account signed in
	onLines := []forge.LineComment{{Thread: "7", Path: "remote.txt", Line: 1, Author: "bob", Body: "Why this line?",
		Suggestions: []forge.Suggestion{{From: 1, To: 1, Lines: []string{"better"}, Able: true}}},
		{Thread: "9", Path: "elsewhere.txt", Line: 3, Author: "bob", Body: "Not here."},
		{Thread: "4", Path: "remote.txt", Line: 8, Outdated: true, Author: "eve", Body: "On what was there before."}}
	var settled, reviewed []string
	var refuses error
	var wrote []string
	var applied []string
	a.Accounts = &Accounts{
		Apply: func(repo forge.Repo, d *forge.PullDetail, path string, sg forge.Suggestion, credit string) error {
			applied = append(applied, fmt.Sprintf("#%d %s %d-%d: %s", d.Number, path, sg.From, sg.To, strings.Join(sg.Lines, "|"))+credit)
			if len(applied) == 1 {
				return &forge.ErrNotAllowed{Why: "Nope"}
			}
			onLines[0].Suggestions = []forge.Suggestion{{From: 1, To: 1, Lines: sg.Lines, Applied: true}}
			return nil
		},
		LineComments: func(forge.Repo, int) ([]forge.LineComment, error) { return slices.Clone(onLines), nil },
		SayOnLine: func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error {
			if refuses != nil {
				return refuses
			}
			wrote = append(wrote, fmt.Sprintf("#%d %+v in %q: %s", d.Number, at, thread, body))
			to := forge.LineComment{Thread: thread, Path: at.Path, Line: at.Line, Author: "me", Body: body}
			if thread == "" {
				to.Thread = "new"
			} else {
				to.Line = 1
			}
			onLines = append(onLines, to)
			return nil
		},
		Review: func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
			for _, k := range drafts {
				reviewed = append(reviewed, fmt.Sprintf("#%d %s:%d: %s", d.Number, k.At.Path, k.At.Line, k.Body))
			}
			return nil
		},
		Resolve: func(repo forge.Repo, number int, thread string, resolved bool) error {
			if refuses != nil {
				return refuses
			}
			settled = append(settled, fmt.Sprintf("#%d %s %v", number, thread, resolved))
			for i := range onLines {
				if onLines[i].Thread == thread {
					onLines[i].Resolved = resolved
				}
			}
			return nil
		},
		Comments: func(forge.Repo, int) ([]forge.Comment, error) { return slices.Clone(talk), nil },
		Say: func(repo forge.Repo, number int, what, body string) error {
			sent = append(sent, what+" #"+strconv.Itoa(number)+": "+body)
			if body == "no" {
				return &forge.ErrNotAllowed{Why: "Nope"}
			}
			state := ""
			if what == forge.SayApprove {
				state = forge.ReviewApproved
			}
			talk = append(talk, forge.Comment{Author: "me", Body: body, State: state})
			switch what {
			case forge.SayApprove:
				approved = true
			case forge.SayWithdraw:
				approved = false
				talk = talk[:len(talk)-1]
			}
			return nil
		},
		SetDraft: func(repo forge.Repo, d *forge.PullDetail, to bool) error {
			drafts = append(drafts, to)
			if denied {
				return &forge.ErrNotAllowed{Why: "Must have write access"}
			}
			draft = to
			return nil
		},
		Pulls: func(forge.Repo, func([]forge.Pull)) ([]forge.Pull, error) {
			return append(slices.Clone(made), pull), nil
		},
		Detail: func(repo forge.Repo, number int) (*forge.PullDetail, error) {
			pull := pull
			pull.Draft = draft
			reviews := []forge.Review{{User: "ada", State: forge.ReviewApproved}}
			if approved {
				reviews = append(reviews, forge.Review{User: "me", State: forge.ReviewApproved})
			}
			return &forge.PullDetail{Pull: pull, Body: "Because it must.", State: state, Head: head, Merge: ready, Denied: denied,
				Checks:  []forge.Check{{Name: "unit tests", State: forge.CheckPassed, URL: "https://ci/1"}, {Name: "lint", State: forge.CheckFailed}},
				Reviews: reviews}, nil
		},
		Open: func(repo forge.Repo, n forge.NewPull) (*forge.Pull, error) {
			opened = append(opened, n)
			if n.Title == "refused" {
				return nil, &forge.ErrNotAllowed{Why: "A pull request already exists."}
			}
			p := forge.Pull{Number: 13 + len(made), Title: n.Title, Author: "ada", Branch: n.Branch, Base: n.Base}
			made = append([]forge.Pull{p}, made...)
			return &p, nil
		},
		Merge: func(repo forge.Repo, number int, how string) error {
			merged = append(merged, fmt.Sprint(number, " ", how))
			state = "merged"
			return nil
		},
	}
	var browsed []string
	a.OpenURL = func(address string) { browsed = append(browsed, address) }
	a.Load()
	tt.Frame()
	a.show(screenPulls)
	tt.Frame()
	tt.Frame()

	click(t, tt, "Parse it all")
	tt.Frame()
	tt.Frame()
	v := a.viewing
	if v == nil || v.detail == nil || !v.filesOf || v.noFiles != "" {
		t.Fatalf("viewing %+v", v)
	}
	wantTexts(t, tt, "PR #12", locales.ReviewOpen(), "grace", "topic/remote-only → main", "Because it must.",
		locales.ReviewCanMerge(), "unit tests", "lint", locales.ReviewApprovedBy("ada"), locales.DetailFiles(1), "remote.txt")
	// Who reviewed it and what ran on it are side by side, each named.
	if reviews, checks := mustFind(t, tt, locales.ReviewReviews()), mustFind(t, tt, locales.ReviewChecks()); reviews.Y != checks.Y || reviews.X >= checks.X {
		t.Errorf("the reviews are at %.0f,%.0f and the checks at %.0f,%.0f", reviews.X, reviews.Y, checks.X, checks.Y)
	}
	// A file of it shows what the request changes in it.
	click(t, tt, "remote.txt")
	tt.Frame()
	if a.open == nil || a.diffNew != "r\n" || a.diffOld != "" {
		t.Errorf("the diff: %+v, new %q", a.open, a.diffNew)
	}
	wantTexts(t, tt, locales.ReviewAfter("topic/remote-only"))
	// A check leads to its page.
	click(t, tt, "unit tests")
	if len(browsed) != 1 || browsed[0] != "https://ci/1" {
		t.Errorf("browsed %q", browsed)
	}

	// A fetch asks the host again for the request shown: what it has
	// become shows without choosing it again.
	ready = forge.MergeConflict
	click(t, tt, locales.FetchButton())
	tt.Frame()
	tt.Frame()
	if a.viewing != v || v.detail.Merge != forge.MergeConflict {
		t.Fatalf("after a fetch: %+v", a.viewing.detail)
	}
	wantTexts(t, tt, locales.ReviewConflicts("main"), "remote.txt")
	ready = forge.MergeReady
	click(t, tt, locales.FetchButton())
	tt.Frame()
	tt.Frame()

	// The picture of who asks is the one the host said it has, asked once.
	if len(pictured) != 1 || pictured[0] != "@grace@github.com https://avatars.example/grace" {
		t.Errorf("pictures asked: %q", pictured)
	}

	// Made a draft, it says so and is not merged; made ready, it can be.
	click(t, tt, locales.ReviewMakeDraft())
	tt.Frame()
	tt.Frame()
	if len(drafts) != 1 || !drafts[0] || a.viewing != v || !v.detail.Draft || v.changing {
		t.Fatalf("made a draft: %v, %+v", drafts, v.detail)
	}
	wantTexts(t, tt, locales.ReviewDraft(), locales.ReviewStillDraft("PR"), locales.ReviewMarkReady(), "remote.txt")
	click(t, tt, locales.ReviewMarkReady())
	tt.Frame()
	tt.Frame()
	if len(drafts) != 2 || drafts[1] || v.detail.Draft {
		t.Fatalf("made ready: %v, %+v", drafts, v.detail)
	}
	wantTexts(t, tt, locales.ReviewCanMerge(), locales.ReviewMakeDraft())

	// Who may not merge is told so, and has neither button: it is not
	// theirs to say what the request is.
	denied = true
	click(t, tt, locales.FetchButton())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.ReviewNoRight())
	if tt.HasText(locales.ReviewMakeDraft()) || tt.Click(locales.ReviewMerge()) == nil && v.asking {
		t.Error("who may not merge is offered to")
	}
	denied = false
	click(t, tt, locales.FetchButton())
	tt.Frame()
	tt.Frame()

	// What was written on it shows in place of its files, and the user
	// writes there: a comment, or a review of what somebody else asks.
	click(t, tt, locales.ReviewTabTalkOf("2"))
	tt.Frame()
	wantTexts(t, tt, "ada", "bob", locales.ReviewSaidChanges(), "Not yet.", locales.ReviewComment(), locales.ReviewApprove(), locales.ReviewAskChanges())
	// What was written on a line that has changed since shows here, with
	// where it was: the diff has no line to show it under.
	wantTexts(t, tt, locales.ReviewOutdatedTitle(), "remote.txt:8", locales.ReviewOutdated(), "On what was there before.")
	// What the host refuses of such a talk is said with it: it shows
	// nowhere else.
	a.viewing.asked("4", "Refused there.")
	tt.Frame()
	wantTexts(t, tt, "Refused there.")
	a.viewing.asked("4", "")
	tt.Frame()
	if tt.HasText(locales.DetailFiles(1)) {
		t.Error("the files show under what was written")
	}
	if tt.Click(locales.ReviewComment()) == nil && len(sent) != 0 {
		t.Errorf("nothing written was sent: %q", sent)
	}
	// What is written shows as it will read where it is written, when
	// asked, and is written again from there.
	if tt.Click(locales.PreviewTitle()) == nil && v.reading {
		t.Error("nothing written is shown as it will read")
	}
	v.saying.set("A **bold** word")
	tt.Frame()
	click(t, tt, locales.PreviewTitle())
	tt.Frame()
	if !v.reading {
		t.Error("it does not show as it will read")
	}
	wantTexts(t, tt, "A bold word", locales.PreviewEdit())
	click(t, tt, locales.PreviewEdit())
	tt.Frame()
	if v.reading {
		t.Error("it is not written again")
	}
	v.saying.set("no")
	tt.Frame()
	click(t, tt, locales.ReviewComment())
	tt.Frame()
	if v.saying.text() != "no" || v.sayErr == "" || v.sending != "" {
		t.Errorf("refused: %+v", v)
	}
	v.saying.set(" It does now. ")
	tt.Frame()
	click(t, tt, locales.ReviewComment())
	tt.Frame()
	a.account(a.forge.Host).login = "me"
	click(t, tt, locales.ReviewApprove())
	tt.Frame()
	tt.Frame()
	if want := []string{"comment #12: no", "comment #12: It does now.", "approve #12: "}; !slices.Equal(sent, want) || v.saying.text() != "" || len(v.talk) != 4 {
		t.Errorf("sent %q, writing %q, %d written", sent, v.saying.text(), len(v.talk))
	}
	wantTexts(t, tt, locales.ReviewTabTalkOf("4"), "It does now.", locales.ReviewSaidApproved())
	// Given once, the approval says so in place of the way to give it.
	if a.viewing != v {
		v = a.viewing
	}
	if tt.Click(locales.ReviewApprove()) == nil {
		t.Error("an approval given can be given again")
	}
	v.saying.set("kept")
	tt.Frame()
	click(t, tt, locales.ReviewWithdraw())
	tt.Frame()
	tt.Frame()
	if a.viewing != v {
		v = a.viewing
	}
	if approved || sent[len(sent)-1] != "withdraw #12: " || v.saying.text() != "kept" {
		t.Errorf("taken back: %v, %q, writing %q", approved, sent, v.saying.text())
	}
	wantTexts(t, tt, locales.ReviewApprove())
	v.saying.set("")
	click(t, tt, locales.ReviewApprove())
	tt.Frame()
	tt.Frame()
	if a.viewing != v {
		v = a.viewing
	}
	sent = sent[:3]
	if a.viewing != v {
		v = a.viewing
	}
	click(t, tt, locales.ReviewTabFiles())
	tt.Frame()
	// The approval is beside Merge, over the files as over the talk; on a
	// request of the account it is off, and says why under the pointer.
	wantTexts(t, tt, "remote.txt", locales.ReviewWithdraw())
	if got, want := a.noReview(v), ""; got != want {
		t.Errorf("the request of another cannot be reviewed: %q", got)
	}
	approved, v.detail.Reviews, v.detail.Author = false, nil, "me"
	tt.Frame()
	if tt.Click(locales.ReviewApprove()) == nil && approved {
		t.Error("the account approved what it asked for itself")
	}
	wantTip(t, tt, locales.ReviewApprove(), locales.OffOwn("PR"))
	v.detail.Author = "ada"
	tt.Frame()

	// What was written on the lines of a file shows under them, in the
	// diff of the file, and is answered there; a line nobody wrote on is
	// written on from its gutter.
	wantTexts(t, tt, locales.ReviewLinesSaid("1"))
	click(t, tt, "remote.txt")
	tt.Frame()
	tt.Frame()
	if a.diff == nil || len(a.diff.Annotations) != 1 || a.diff.Annotations[0].Line != 0 || a.diff.OnGutterButton == nil {
		t.Fatalf("under the lines: %+v", a.diff)
	}
	wantTexts(t, tt, "Why this line?", locales.ReviewReply())
	if tt.HasText("Not here.") {
		t.Error("what was written on another file shows")
	}
	click(t, tt, locales.ReviewReply())
	tt.Frame()
	v = a.viewing
	if v.at == nil || v.at.thread != "7" {
		t.Fatalf("answering: %+v", v.at)
	}
	v.lineIn.set("Because.")
	tt.Frame()
	click(t, tt, locales.ReviewComment())
	tt.Frame()
	tt.Frame()
	if want := []string{`#12 {Path:remote.txt OldPath: Line:0 OldLine:0 From:0 OldFrom:0} in "7": Because.`}; !slices.Equal(wrote, want) || v.at != nil || len(v.lines) != 4 {
		t.Errorf("answered: %q, %+v, %d on the lines", wrote, v.at, len(v.lines))
	}
	wantTexts(t, tt, "Because.")
	if tt.HasText("On what was there before.") {
		t.Error("what was written on a line that has changed shows under a line of the diff")
	}
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0})
	tt.Frame()
	if v.at == nil || v.at.thread != "7" || v.at.from != 0 {
		t.Errorf("on a line with a talk: %+v", v.at)
	}
	v.at = nil

	// Settled, a talk folds to a line that says so, is shown again when
	// asked, and is said not to be settled after all from there.
	tt.Frame()
	click(t, tt, locales.ReviewResolve())
	tt.Frame()
	tt.Frame()
	if want := []string{"#12 7 true"}; !slices.Equal(settled, want) || v.settling != "" {
		t.Fatalf("settled: %q, %q", settled, v.settling)
	}
	wantTexts(t, tt, locales.ReviewResolved("2"), locales.ReviewShow())
	if tt.HasText("Why this line?") {
		t.Error("a settled talk shows in full")
	}
	click(t, tt, locales.ReviewShow())
	tt.Frame()
	wantTexts(t, tt, "Why this line?", locales.ReviewUnresolve(), locales.ReviewHide())
	click(t, tt, locales.ReviewHide())
	tt.Frame()
	if tt.HasText("Why this line?") {
		t.Error("hidden, it shows")
	}
	click(t, tt, locales.ReviewShow())
	tt.Frame()
	click(t, tt, locales.ReviewUnresolve())
	tt.Frame()
	tt.Frame()
	if want := []string{"#12 7 true", "#12 7 false"}; !slices.Equal(settled, want) {
		t.Errorf("not settled after all: %q", settled)
	}
	wantTexts(t, tt, "Why this line?", locales.ReviewResolve())

	// What the host says of what it refuses has room under the talk it
	// is about, and is under no other; let go of, what is written to
	// answer takes it away.
	onLines = append(onLines, forge.LineComment{Thread: "8", Path: "remote.txt", Line: 2, Author: "bob", Body: "And this one?"})
	a.loadLines(v)
	tt.Frame()
	room := func() map[any]float32 {
		high := map[any]float32{}
		for _, n := range a.diff.Annotations {
			high[n.Key] = n.Height
		}
		return high
	}
	says := func(thread string) string { return v.refused[thread] }
	had := room()
	refuses = fmt.Errorf("%s", strings.Repeat("The host refuses to settle this talk. ", 8))
	click(t, tt, locales.ReviewResolve())
	tt.Frame()
	tt.Frame()
	refuses = nil
	said, ok := tt.Find(says("7"))
	if after := room(); !ok || says("7") == "" || v.lineErr != "" || after["talk 7"] < had["talk 7"]+said.H || after["talk 8"] != had["talk 8"] {
		t.Errorf("refused, %q takes %v: the talk had %v and has %v, the other had %v and has %v", says("7"), said.H, had["talk 7"], after["talk 7"], had["talk 8"], after["talk 8"])
	}
	// It is not of what is written to answer: it stays under the talk
	// while that is written, and when that is let go of, which takes
	// away only what the host said of what was written.
	refused := says("7")
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0})
	tt.Frame()
	wantTexts(t, tt, refused)
	v.lineErr = "The host refuses what was written on this line."
	tt.Frame()
	wantTexts(t, tt, refused, v.lineErr)
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	if v.at != nil || v.lineErr != "" || says("7") != refused {
		t.Errorf("let go of: %+v, %q, %q", v.at, v.lineErr, says("7"))
	}
	wantTexts(t, tt, refused)
	// Refused while an answer is written, it is under the talk all the
	// same, and not as if what is written had been refused.
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0})
	tt.Frame()
	refuses = fmt.Errorf("no again")
	a.settle(v, "7", true)
	tt.Frame()
	refuses = nil
	if v.lineErr != "" || says("7") == "" || says("7") == refused || !tt.HasText(says("7")) {
		t.Errorf("refused while an answer is written: %q, %q", v.lineErr, says("7"))
	}
	v.at = nil
	// Settled after all, nothing is said of it any more.
	a.settle(v, "7", true)
	tt.Frame()
	a.settle(v, "7", false)
	tt.Frame()
	if says("7") != "" {
		t.Errorf("settled after all, it still says %q", says("7"))
	}
	// While what is written is being sent, nothing is written elsewhere:
	// it would go when the host answers, or be said refused in its place.
	post := a.Post
	var waits []func()
	a.Post = func(f func()) { waits = append(waits, f) }
	answered := func(n int) {
		for _, f := range waits[:n] {
			f()
		}
		waits = waits[n:]
		tt.Frame()
	}
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0})
	tt.Frame()
	sending := v.at
	v.lineIn = newWriter("And so?")
	refuses = fmt.Errorf("not now")
	a.sayOnLine(v)
	refuses = nil
	a.writeOnLine(v, "remote.txt", 2, false, 0)
	a.writeOnLine(v, "remote.txt", 3, false, 0)
	if v.at != sending || v.lineIn.text() != "And so?" {
		t.Errorf("written elsewhere while it is sent: %+v, %q", v.at, v.lineIn.text())
	}
	answered(1)
	if v.at != sending || v.lineErr == "" || v.lineIn.text() != "And so?" {
		t.Errorf("refused: %+v, %q, %q", v.at, v.lineErr, v.lineIn.text())
	}
	v.at, v.lineErr = nil, ""
	// Asked of two talks at once, what the host refuses of one is said
	// under that one.
	suggested := slices.IndexFunc(v.lines, func(c forge.LineComment) bool { return len(c.Suggestions) > 0 })
	refuses = fmt.Errorf("not this one")
	a.settle(v, "8", true)
	refuses = nil
	a.apply(v, suggested, 0)
	answered(1)
	first := says("8")
	if first == "" || says("7") != "" {
		t.Errorf("of two asked at once, the first refused: %q under it, %q under the other", says("8"), says("7"))
	}
	answered(1)
	if says("7") == "" || says("8") != first {
		t.Errorf("of two asked at once, both refused: %q under one, %q under the other", says("7"), says("8"))
	}
	// And asking of one leaves what was refused of another.
	refuses = fmt.Errorf("nor this")
	a.settle(v, "8", true)
	if says("7") == "" || says("8") != "" {
		t.Errorf("asked of another: %q under one, %q under the one asked of", says("7"), says("8"))
	}
	refuses = nil
	answered(1)
	applied = nil
	// Refused once folded away, a talk shows again with what the host says.
	a.settle(v, "7", true)
	answered(1)
	v.unfold("7", true)
	refuses = fmt.Errorf("it stays settled")
	a.settle(v, "7", false)
	refuses = nil
	v.unfold("7", false)
	answered(1)
	if !v.unfolded["7"] || !tt.HasText(says("7")) || says("7") == "" {
		t.Errorf("refused once folded: shown %v, %q", v.unfolded["7"], says("7"))
	}
	a.settle(v, "7", false)
	answered(1)
	// Read again, the request is as the host has it: what it refused
	// before is said no more.
	refuses = fmt.Errorf("not yet")
	a.settle(v, "7", true)
	refuses = nil
	answered(1)
	a.loadLines(v)
	answered(1)
	if says("7") == "" {
		t.Error("read again with the talk as it was, what the host refused of it is said no more: it may not have been seen")
	}
	onLines[0].Resolved = true // settled elsewhere since
	a.loadLines(v)
	answered(1)
	if says("7") != "" {
		t.Errorf("read again with the talk settled since, it still says %q", says("7"))
	}
	onLines[0].Resolved = false
	a.loadLines(v)
	answered(1)
	// Nor is what is being sent changed: the lines it is on, the lines
	// taken to be written on, what it says.
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 2, End: 2})
	tt.Frame()
	if v.at == nil || v.at.thread != "" || v.at.line != 3 {
		t.Fatalf("on a line of its own: %+v", v.at)
	}
	v.lineIn = newWriter("This too.")
	refuses = fmt.Errorf("not now either")
	a.sayOnLine(v)
	refuses = nil
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 3, End: 3})
	v.taken, v.takenIn = &editor.DiffLineRange{Side: editor.DiffOld, Start: 0, End: 1}, "remote.txt"
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1})
	a.suggest(v)
	if v.at == nil || v.at.line != 3 || v.at.from != 0 || v.at.old || v.taken == nil || v.lineIn.text() != "This too." {
		t.Errorf("changed while it is sent: %+v, taken %+v, %q", v.at, v.taken, v.lineIn.text())
	}
	answered(1)
	v.at, v.lineErr, v.taken, v.takenIn = nil, "", nil, ""
	// And so does one whose suggestion the host refuses to make so.
	a.settle(v, "7", true)
	answered(1)
	v.unfold("7", true)
	suggested = slices.IndexFunc(v.lines, func(c forge.LineComment) bool { return len(c.Suggestions) > 0 })
	a.apply(v, suggested, 0)
	v.unfold("7", false)
	answered(1)
	if !v.unfolded["7"] || says("7") == "" {
		t.Errorf("a suggestion refused once folded: shown %v, %q under %q", v.unfolded["7"], says("7"), "7")
	}
	applied = nil
	a.settle(v, "7", false)
	answered(1)
	// Left for another request, or for none, a request with something
	// being written on a line, being sent, or refused, is kept aside as
	// one with something kept is: the host answers to it, and coming
	// back finds it as it was. One with none of those is let go.
	v.refused = nil
	a.view(nil)
	if len(a.kept) != 0 {
		t.Errorf("with nothing under way, kept aside: %v", a.kept)
	}
	a.view(v)
	for _, c := range []struct {
		name string
		set  func()
	}{
		{"being written", func() { v.at, v.lineIn = &lineAt{path: "remote.txt", line: 3}, newWriter("Half of a thought") }},
		{"being sent", func() { v.lineBusy = true }},
		{"refused when sent", func() { v.at, v.lineIn, v.lineErr = &lineAt{path: "remote.txt", line: 3}, newWriter(""), "No." }},
		{"being settled", func() { v.settling = "7" }},
		{"being made so", func() { v.applying = true }},
		{"refused of a talk", func() { v.asked("7", "No.") }},
	} {
		c.set()
		a.view(nil)
		if a.kept[12] != v {
			t.Errorf("%s, it is not kept aside: %v", c.name, a.kept)
		}
		delete(a.kept, 12)
		a.view(v)
		v.at, v.lineIn, v.lineErr, v.lineBusy, v.settling, v.applying = nil, newWriter(""), "", false, "", false
		v.asked("7", "")
	}
	// Nothing but blanks written is nothing.
	v.at, v.lineIn = &lineAt{path: "remote.txt", line: 3}, newWriter("  \n")
	a.view(nil)
	if len(a.kept) != 0 {
		t.Errorf("with blanks written, kept aside: %v", a.kept)
	}
	a.view(v)
	v.at = nil
	// Asked anew while the host is still telling how it is, the request
	// is not yet told of again when that answer comes: it is left.
	a.refreshPull()
	a.showPull(&v.pull)
	answered(len(waits))
	if a.viewing != v || v.detail == nil {
		t.Fatalf("asked anew while it was read again: %+v", a.viewing)
	}
	// However the lines come to be read again: here, for another talk.
	refuses = fmt.Errorf("not yet")
	a.settle(v, "7", true)
	refuses = nil
	answered(1)
	onLines[0].Resolved = true // settled elsewhere since
	a.settle(v, "8", true)
	answered(1)
	if says("7") != "" {
		t.Errorf("read again for another talk, with this one settled since, it still says %q", says("7"))
	}
	onLines[0].Resolved = false
	a.settle(v, "8", false)
	answered(1)
	a.Post = post
	settled = settled[:2]
	onLines = onLines[:len(onLines)-1]
	a.loadLines(v)
	tt.Frame()

	// What somebody suggests of the lines is made so from under what they
	// wrote: asked first, for it is a commit on the host; what the host
	// refuses is said, and what is made shows as made.
	// It shows as the line that is there over the line it would be.
	wantTexts(t, tt, locales.ReviewSuggested(), "- r", "+ better")
	click(t, tt, locales.ReviewApply())
	tt.Frame()
	wantTexts(t, tt, locales.ReviewApplyAsk("topic/remote-only", "github.com"))
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	if len(applied) != 0 || tt.HasText(locales.ReviewApplyAsk("topic/remote-only", "github.com")) {
		t.Fatalf("not asked for: %q", applied)
	}
	click(t, tt, locales.ReviewApply())
	tt.Frame()
	click(t, tt, locales.ReviewApplyConfirm())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.ForgeRefused("github.com", "Nope"), locales.ReviewApply())
	click(t, tt, locales.ReviewApply())
	tt.Frame()
	click(t, tt, locales.ReviewApplyConfirm())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if want := []string{"#12 remote.txt 1-1: better", "#12 remote.txt 1-1: better"}; !slices.Equal(applied, want) {
		t.Fatalf("applied: %q", applied)
	}
	v = a.viewing
	if v.applying || v.applyAt != "" || a.open == nil || a.open.path != "remote.txt" {
		t.Fatalf("once applied: %+v, showing %+v", v, a.open)
	}
	wantTexts(t, tt, "Why this line?", locales.ReviewApplied())
	if tt.HasText(locales.ReviewApply()) {
		t.Error("what was applied can be applied again")
	}
	// GitHub does not tell that a suggestion was made: the lines that
	// are already as suggested say so, and are not offered again.
	onLines[0].Suggestions = []forge.Suggestion{{From: 1, To: 1, Lines: []string{"r"}, Able: true}}
	a.refreshPull()
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.ReviewSuggestsNothing())
	if tt.HasText(locales.ReviewApply()) {
		t.Error("lines already as suggested are offered to be made so")
	}
	onLines[0].Suggestions = []forge.Suggestion{{From: 1, To: 1, Lines: []string{"better"}, Applied: true}}
	a.refreshPull()
	tt.Frame()
	tt.Frame()

	// Several lines taken together in the gutter are written on as one,
	// in a talk of their own, which says which lines.
	if !a.diff.LineSelection {
		t.Fatal("the numbers of the lines take none")
	}
	// Writing on a line, the button of another takes the lines between,
	// and what is written stays; the button of one further, more.
	v.at = nil
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 4, End: 4})
	tt.Frame()
	if v.at == nil || v.at.from != 0 || v.at.line != 5 {
		t.Fatalf("on a line: %+v", v.at)
	}
	v.lineIn.set("Kept.")
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 2, End: 2})
	if v.at.from != 3 || v.at.line != 5 || v.lineIn.text() != "Kept." {
		t.Fatalf("to another line: %+v, %q", v.at, v.lineIn.text())
	}
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 6, End: 6})
	if v.at.from != 3 || v.at.line != 7 {
		t.Fatalf("further: %+v", v.at)
	}
	// On the other side, it is another place: written on anew.
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffOld, Start: 0, End: 0})
	if v.at.from != 0 || v.at.line != 1 || !v.at.old {
		t.Fatalf("on the other side: %+v", v.at)
	}
	v.at = nil
	// One line taken, and the button on another: from the one to the
	// other, whichever is first.
	a.diff.OnLineSelection(editor.DiffLineRange{Side: editor.DiffNew, Start: 3, End: 3})
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	if v.at == nil || v.at.from != 2 || v.at.line != 4 || v.taken != nil {
		t.Fatalf("from a line taken to the button: %+v, %+v", v.at, v.taken)
	}
	v.at = nil
	// Taken on the other side, they are not of this one.
	a.diff.OnLineSelection(editor.DiffLineRange{Side: editor.DiffOld, Start: 0, End: 0})
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	if v.at == nil || v.at.from != 0 || v.at.line != 2 {
		t.Fatalf("taken on the other side: %+v", v.at)
	}
	v.at = nil
	// Several taken, then the press on the button taking its own line
	// before the button hears it: the several stay.
	a.diff.OnLineSelection(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 1})
	a.diff.OnLineSelection(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	tt.Frame()
	if _, still := a.diff.SelectedLines(); still || v.taken != nil {
		t.Error("written on, the lines are still taken")
	}
	if v.at == nil || v.at.thread != "" || v.at.from != 1 || v.at.line != 2 {
		t.Fatalf("on several lines: %+v", v.at)
	}
	v.lineIn.set("Both of these.")
	a.sayOnLine(v) // the file has one line: there is none to show it under
	tt.Frame()
	tt.Frame()
	if got := wrote[len(wrote)-1]; !strings.Contains(got, "Line:2 OldLine:1 From:1 OldFrom:0") || !strings.HasSuffix(got, `in "": Both of these.`) {
		t.Errorf("written on several lines: %q", got)
	}
	v.at = nil

	before := len(wrote)
	// What is written is kept in place of sent, and shows under its line
	// as not sent yet; kept ones are sent together from beside Merge, and
	// one is taken back before it is.
	a.diff.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0})
	tt.Frame()
	if v.at == nil || v.at.thread == "" {
		t.Fatalf("on the line with a talk: %+v", v.at)
	}
	if tt.HasText(locales.ReviewAddToReview()) {
		t.Error("an answer is kept for a review")
	}
	v.at = &lineAt{path: "remote.txt", line: 1}
	v.lineIn = newWriter("")
	tt.Frame()
	wantTexts(t, tt, locales.ReviewAddToReview(), locales.ReviewCommentNow(), locales.ReviewSuggest())
	// Its buttons are within the room kept for it under the line: the
	// way from writing to reading, over the field, has its room too.
	within := func(when string) {
		t.Helper()
		for _, n := range a.diff.Annotations {
			if n.Key != "write" {
				continue
			}
			over, _ := tt.Find(locales.ReviewLinesHint())
			button, ok := tt.Find(locales.ReviewAddToReview())
			// 14 is what is around what is written: 6 and 8, over it and under.
			if top := over.Y - 14; !ok || button.Y+button.H+14 > top+n.Height {
				t.Errorf("%s, the buttons end at %v, %v under where the room kept ends", when, button.Y+button.H+14, button.Y+button.H+14-top-n.Height)
			}
		}
	}
	within("written")
	// And so has what the host says of what it refuses, which is two
	// lines when it is long.
	v.lineErr = strings.Repeat("The host refuses what was written on this line. ", 6)
	tt.Frame()
	tt.Frame()
	within("refused")
	v.lineErr = ""
	tt.Frame()
	// The line as it is, in the block the host reads as a change.
	click(t, tt, locales.ReviewSuggest())
	tt.Frame()
	if got, want := v.lineIn.text(), "```suggestion\nr\n```\n"; got != want {
		t.Errorf("suggested %q, want %q", got, want)
	}
	v.lineIn.set("Kept for later.")
	tt.Frame()
	click(t, tt, locales.ReviewAddToReview())
	tt.Frame()
	if len(v.drafts) != 1 || v.at != nil || len(wrote) != before {
		t.Fatalf("kept: %+v, %+v, sent %q", v.drafts, v.at, wrote)
	}
	wantTexts(t, tt, locales.ReviewPending(), "Kept for later.", locales.ReviewDraftRemove(), locales.ReviewSubmit("1"))
	v.at = &lineAt{path: "remote.txt", line: 1}
	v.lineIn = newWriter("Thought better of.")
	a.keepOnLine(v)
	tt.Frame()
	wantTexts(t, tt, locales.ReviewSubmit("2"))
	v.drafts = v.drafts[:1]
	tt.Frame()
	click(t, tt, locales.ReviewSubmit("1"))
	tt.Frame()
	tt.Frame()
	if want := []string{"#12 remote.txt:1: Kept for later."}; !slices.Equal(reviewed, want) || len(v.drafts) != 0 || v.submitting {
		t.Errorf("sent together: %q, %+v", reviewed, v.drafts)
	}
	if tt.HasText(locales.ReviewPending()) {
		t.Error("sent, it still shows as kept")
	}
	// A model reads the request first, against the rules set for the
	// repository and only where there are some: what it would say on the
	// lines it was shown is kept with what the user keeps, sent by nobody
	// but them, and theirs to write again.
	var asked []ai.Question
	answer := `[{"file":"remote.txt","line":1,"comment":"Too short a line."},{"file":"remote.txt","line":7,"comment":"Nowhere."},{"file":"other.txt","line":1,"comment":"No such file."}]`
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(_ context.Context, q ai.Question, _ func(string)) (string, error) {
			asked = append(asked, q)
			return answer, nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	tt.Frame()
	if tt.HasText(locales.AiReview()) {
		t.Error("a model is offered to review with no rules to review against")
	}
	a.setRepo(settings.Repo{ReviewRules: "- Lines are long"})
	tt.Frame()
	sentBefore := len(reviewed)
	click(t, tt, locales.AiReview())
	tt.Frame()
	if len(asked) != 1 || len(v.drafts) != 1 || !v.drafts[0].ai || v.aiReading || len(reviewed) != sentBefore {
		t.Fatalf("asked %d times, kept %+v, sent %q", len(asked), v.drafts, reviewed)
	}
	if k := v.drafts[0]; k.at != (forge.Place{Path: "remote.txt", Line: 1}) || k.body != "Too short a line." {
		t.Errorf("kept %+v", k)
	}
	for _, part := range []string{"<rules>\n- Lines are long\n</rules>", "File: remote.txt", "    1 + r", "titled: Parse it all"} {
		if !strings.Contains(asked[0].User, part) {
			t.Errorf("the question has no %q:\n%s", part, asked[0].User)
		}
	}
	wantTexts(t, tt, locales.AiReviewKept("1"), "Too short a line.", locales.AiDraft(), locales.ReviewDraftEdit(), locales.ReviewSubmit("1"))
	// Written again, it is the user's; given up, it stays as it was.
	click(t, tt, locales.ReviewDraftEdit())
	tt.Frame()
	if v.at == nil || v.at.draft != 1 || v.lineIn.text() != "Too short a line." {
		t.Fatalf("writing again: %+v", v.at)
	}
	v.at = nil
	tt.Frame()
	wantTexts(t, tt, "Too short a line.", locales.AiDraft())
	click(t, tt, locales.ReviewDraftEdit())
	tt.Frame()
	v.lineIn.set("Make it longer.")
	tt.Frame()
	// Something kept, nothing there sends at once: one press must not
	// send a part of a review.
	if tt.HasText(locales.ReviewCommentNow()) || tt.HasText(locales.ReviewAddToReview()) {
		t.Error("what is kept can be sent at once from where it is written again")
	}
	click(t, tt, locales.ReviewDraftSave())
	tt.Frame()
	if len(v.drafts) != 1 || v.drafts[0].ai || v.drafts[0].body != "Make it longer." || v.at != nil {
		t.Fatalf("written again: %+v", v.drafts)
	}
	// Read again, what the user wrote stays, and what the model said the
	// time before is replaced; an answer that is no list is said so.
	click(t, tt, locales.AiReview())
	tt.Frame()
	if len(v.drafts) != 2 || v.drafts[0].body != "Make it longer." || !v.drafts[1].ai {
		t.Fatalf("read again: %+v", v.drafts)
	}
	click(t, tt, locales.AiReview())
	tt.Frame()
	if len(v.drafts) != 2 {
		t.Errorf("read a third time: %+v", v.drafts)
	}
	answer = "Looks good to me!"
	click(t, tt, locales.AiReview())
	tt.Frame()
	wantTexts(t, tt, locales.AiReviewUnreadable())
	if len(v.drafts) != 2 {
		t.Errorf("unreadable: %+v", v.drafts)
	}
	answer = "[]"
	click(t, tt, locales.AiReview())
	tt.Frame()
	wantTexts(t, tt, locales.AiReviewNothing())
	if len(v.drafts) != 1 || len(reviewed) != sentBefore {
		t.Errorf("nothing to say: %+v, sent %q", v.drafts, reviewed)
	}
	v.drafts, v.aiSaid, a.AI = nil, "", nil
	a.setRepo(settings.Repo{})
	a.Settings.AIVendor, a.Settings.AIModel = "", ""
	tt.Frame()

	a.closeDiff()
	tt.Frame()

	// Its branch is checked out from where it is read, and that is undone.
	click(t, tt, locales.ReviewCheckout())
	if current(s) != "topic/remote-only" || a.notice != "" {
		t.Fatalf("on %s; notice %q", current(s), a.notice)
	}
	a.Undo()
	tt.Frame()
	if current(s) != "main" {
		t.Fatalf("after undo, on %s", current(s))
	}

	// Merged, asked first: on the host, then what is shown is read again.
	click(t, tt, locales.ReviewMerge())
	if err := tt.ChooseMenuItem(locales.ReviewBySquash()); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	if len(merged) != 0 || !v.asking {
		t.Fatalf("merged without asking: %q", merged)
	}
	wantTexts(t, tt, locales.ReviewMergeAsk("PR", "12", "main"))
	if err := tt.Click(locales.ReviewMerge()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(merged) != 1 || merged[0] != "12 squash" {
		t.Fatalf("merged %q", merged)
	}
	wantTexts(t, tt, locales.ReviewMerged())

	// A draft says it is one, not that it can be merged.
	// Back at the graph, a commit chosen, the panel is the commit's again.
	click(t, tt, locales.DiffBack())
	tt.Frame()
	click(t, tt, "Merge feature")
	tt.Frame()
	if a.viewing != nil {
		t.Error("the request still shows")
	}

	// A branch of the remote without one opens one here: named after its
	// last commit, into main.
	if err := tt.RightClick("origin/feature"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuPullNew("PR", "feature")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	d := &a.drafting
	if !d.open || d.title != "Add the parser" || d.base != "main" {
		t.Fatalf("the draft: %+v", d)
	}
	wantTexts(t, tt, locales.DraftTitle("PR", "feature"))
	d.title = "refused"
	tt.Frame()
	click(t, tt, locales.DraftOpen("PR"))
	tt.Frame()
	if !d.open {
		t.Fatal("the dialog closed on a request the host refused")
	}
	wantTexts(t, tt, locales.ForgeRefused("github.com", "A pull request already exists."))
	d.title, d.draft = " Remote only ", true
	d.body.set("Why.")
	tt.Frame()
	click(t, tt, locales.DraftOpen("PR"))
	tt.Frame()
	tt.Frame()
	want := forge.NewPull{Title: "Remote only", Body: "Why.", Branch: "feature", Base: "main", Draft: true}
	if d.open || len(opened) != 2 || opened[1] != want {
		t.Fatalf("opened %+v", opened)
	}
	// It is in the list, and shown.
	if a.viewing == nil || len(a.pulls) != 2 || a.pulls[0].Number != 13 {
		t.Errorf("after opening: viewing %+v, pulls %+v", a.viewing, a.pulls)
	}

	// A branch the remote has not yet is pushed first, and says so; its
	// title is its own last commit's.
	s.Git("branch", "-q", "local-only", "v1")
	a.Load()
	tt.Frame()
	choose(t, tt, "local-only", locales.MenuPullNew("PR", "local-only"))
	tt.Frame()
	if !d.open || !d.push || d.title != "Describe the project" || d.base != "main" {
		t.Fatalf("the draft: %+v", d)
	}
	wantTexts(t, tt, locales.DraftPush("local-only", "PR"))
	click(t, tt, locales.DraftOpen("PR"))
	tt.Frame()
	tt.Frame()
	if d.open || opened[len(opened)-1].Branch != "local-only" {
		t.Fatalf("the draft: %+v, opened %+v", d, opened)
	}
	if got := s.Git("rev-parse", "origin/local-only"); got != s.Git("rev-parse", "v1") {
		t.Errorf("the remote has it at %s", got)
	}

	// So is one with commits the remote has not: the host would ask for
	// what it has of the branch, which may be nothing new.
	s.Git("checkout", "-q", "local-only")
	s.Commit("One more", "more.txt", "more")
	a.Load()
	for _, ref := range a.refs {
		if ref.Name == "local-only" {
			if _, unpushed, ok := a.canOpenPull(ref); !ok || !unpushed {
				t.Errorf("a branch ahead of the remote: to push %v, ok %v", unpushed, ok)
			}
		}
	}
	if err := a.repo.PushNew("local-only"); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "origin/local-only"); got != s.Git("rev-parse", "local-only") {
		t.Errorf("the remote has it at %s", got)
	}
}

// The screen of the requests shows those open, those merged, or those
// closed without it: the last two are read from the host when they are
// asked for, a page at a time, the next when the last of them shows, and
// a page with none of them, which GitHub may give, is followed by the next.
func TestTheRequestsOpenNoLonger(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	a, tt := open(t, s)
	var asked []string
	a.Accounts = &Accounts{
		Pulls: func(forge.Repo, func([]forge.Pull)) ([]forge.Pull, error) {
			return []forge.Pull{{Number: 12, Title: "Parse it all", Author: "grace", Branch: "feature", Base: "main"}}, nil
		},
		Past: func(repo forge.Repo, state string, page int) ([]forge.Pull, bool, error) {
			asked = append(asked, fmt.Sprintf("%s %d", state, page))
			switch asked[len(asked)-1] {
			case "merged 1":
				return []forge.Pull{{Number: 9, Title: "Was merged", State: state}, {Number: 7, Title: "Merged before", State: state}}, true, nil
			case "merged 2":
				return []forge.Pull{{Number: 3, Title: "Merged long ago", State: state}}, false, nil
			case "closed 2":
				return []forge.Pull{{Number: 8, Title: "Was dropped", State: state}}, false, nil
			}
			return nil, true, nil // a page of GitHub with none of them
		},
	}
	a.Load()
	tt.Frame()
	click(t, tt, "PR (1)")
	tt.Frame()
	wantTexts(t, tt, "Parse it all")
	if len(asked) != 0 {
		t.Errorf("those open showing, the host was asked for %q", asked)
	}
	settle := func() {
		for range 6 {
			tt.Frame()
		}
	}
	click(t, tt, locales.ReviewMerged())
	settle()
	wantTexts(t, tt, "Was merged", "Merged before", "Merged long ago")
	if tt.HasText("Parse it all") {
		t.Error("the one that is open shows among those merged")
	}
	click(t, tt, locales.ReviewClosed())
	settle()
	wantTexts(t, tt, "Was dropped")
	// The search is there whatever shows, none read yet too: it does not
	// come and go as they are read.
	a.past[pullsClosed-1] = past{asking: true}
	tt.Frame()
	if _, ok := tt.Access(locales.PullsFind("PR")); !ok {
		t.Error("while they are read, the search is gone")
	}
	a.past[pullsClosed-1] = past{pulls: []forge.Pull{{Number: 8, Title: "Was dropped", State: forge.Closed}}, asked: true, page: 2}
	tt.Frame()
	if tt.HasText("Was merged") {
		t.Error("one merged shows among those closed")
	}
	if want := []string{"merged 1", "merged 2", "closed 1", "closed 2"}; !slices.Equal(asked, want) {
		t.Errorf("the host was asked for %q", asked)
	}
	// Shown again, they are not asked for again; those open are there.
	click(t, tt, locales.ReviewMerged())
	settle()
	click(t, tt, locales.ReviewOpen())
	settle()
	wantTexts(t, tt, "Parse it all")
	if len(asked) != 4 {
		t.Errorf("shown again, the host was asked for %q", asked)
	}
}

// The panels at the sides shut and open as drawers, by the one means: the
// sidebar alone, the right panel alone, or both at once. Each slides
// without a leap, and the sidebar is as wide after as the user left it.
func TestThePanelsAtTheSidesSlide(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	a, tt := open(t, s)
	a.Accounts = &Accounts{Pulls: func(forge.Repo, func([]forge.Pull)) ([]forge.Pull, error) {
		return []forge.Pull{{Number: 12, Title: "Parse it all", Author: "grace", Branch: "feature", Base: "main"}}, nil
	}}
	a.Load()
	a.sidebarW = 260 // as the user dragged it
	for range 20 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	// Where the panels end, as they are laid out: the sidebar's right
	// edge, and the right panel's left one, 0 and the width of the window
	// for one that is shut. Not read from what is drawn: what is between
	// them, whose text is not at the same place with every system's
	// fonts, would be taken for an edge.
	edges := func() (left, right int) {
		w := tt.Image().Bounds().Dx()
		left, right = int(a.shownLeft+0.5), w-int(a.shownRight+0.5)
		if a.shownRight > 0 {
			right -= panelGrip
		}
		return left, right
	}
	// Over the frames of a step, an edge goes one way, never back, and
	// not far in a frame; wantRight is -1 where the right panel is as wide
	// as its share of the room makes it.
	slide := func(what string, do func(), wantLeft, wantRight int) {
		t.Helper()
		do()
		lp, rp := edges()
		way := [2]int{}
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
			l, r := edges()
			for k, step := range [2]int{l - lp, r - rp} {
				if way[k] == 0 {
					way[k] = step
				}
				if step*way[k] < 0 || step > 160 || step < -160 {
					t.Errorf("%s: an edge went by %d in a frame, the sidebar to %d and the right panel to %d", what, step, l, r)
				}
			}
			lp, rp = l, r
		}
		if lp != wantLeft || wantRight >= 0 && rp != wantRight {
			t.Errorf("%s: the sidebar ends at %d and the right panel begins at %d, not at %d and %d", what, lp, rp, wantLeft, wantRight)
		}
	}
	l0, r0 := edges()
	if l0 != 260 {
		t.Fatalf("the sidebar ends at %d", l0)
	}
	// The sidebar alone: the right panel stays where it is, as wide.
	slide("to the requests", func() { a.show(screenPulls) }, 0, r0)
	_, wide := edges()
	slide("back to the graph", func() { a.show(screenPulls) }, 260, r0)
	// The right panel alone.
	slide("laid across", func() { a.setAcross(true) }, 260, 1400)
	// Both at once, one shutting as the other opens, and back.
	slide("laid across, to the requests", func() { a.show(screenPulls) }, 0, wide)
	slide("from the requests, laid across", func() { a.show(screenPulls) }, 260, 1400)
	if a.sidebarW != 260 {
		t.Errorf("the sidebar is %.0f wide after", a.sidebarW)
	}
}

// The rows of the graph are built as wide as the list is in the frame
// they show in, whatever the panels at the sides do: as the room known
// while one slides, and as the list was found to be once they rest. A
// window shows what is built first in a frame, and builds no other unless
// it is asked to: rows built for the width of the frame before, for none
// at all as when the list was set out anew, or for a width that was of
// another place, showed their ends cut by a panel, or not at all, and
// stayed so until the pointer moved. Here the view is built until it asks
// for no more, so what is built first at each time is what is looked at,
// and what is built last is what stays.
func TestTheRowsAreAsWideAsTheListWhateverThePanelsDo(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	repo, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.Go = func(f func()) { f() }
	a.Accounts = &Accounts{Pulls: func(forge.Repo, func([]forge.Pull)) ([]forge.Pull, error) {
		return []forge.Pull{{Number: 12, Title: "Parse it all", Author: "grace", Branch: "feature", Base: "main"}}, nil
	}}
	a.Load()
	type built struct {
		at           time.Time
		room, rows   float32
		graph, first bool
	}
	var builds []built
	tt := ui.NewTester(func(c *ui.Context) {
		a.graphBuiltW = -1
		a.View(c)
		first := len(builds) == 0 || !builds[len(builds)-1].at.Equal(c.Now())
		builds = append(builds, built{c.Now(), a.middle, a.graphBuiltW, a.graphBuiltW >= 0, first})
	}, 1400, 860)
	rest := func() {
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	rest()
	// How wide the list of the graph is, as it shows.
	list := func() float32 {
		t.Helper()
		l, ok := tt.Access(locales.GraphLabel())
		if !ok {
			t.Fatal("the graph does not show")
		}
		return l.Bounds.W
	}
	for _, step := range []struct {
		what string
		do   func()
	}{
		{"the right panel shutting", func() { a.setAcross(true) }},
		{"the right panel opening", func() { a.setAcross(false) }},
		{"the sidebar shutting", func() { a.show(screenPulls) }},
		{"the sidebar opening", func() { a.show(screenPulls) }},
		{"both, one shutting as the other opens", func() { a.setAcross(true); a.show(screenPulls) }},
		{"both, back", func() { a.show(screenPulls); a.setAcross(false) }},
	} {
		step.do()
		builds = nil
		rest()
		if a.sideways || a.screen != "" {
			continue // the graph laid down does not show
		}
		// What stays is as wide as the list.
		is := list()
		if last := builds[len(builds)-1]; !last.graph || abs(last.rows-is) > 0.5 {
			t.Errorf("%s: the list is %.0f wide, and its rows were built last for %.0f", step.what, is, last.rows)
		}
		slid := false
		for _, b := range builds {
			if !b.first || !b.graph {
				continue
			}
			// As the room there is in that frame, on the way and at rest.
			slid = slid || abs(b.room-is) > 1
			if abs(b.rows-b.room) > 1 {
				t.Errorf("%s: with room for %.0f, the rows were built %.0f wide", step.what, b.room, b.rows)
			}
		}
		if !slid {
			t.Errorf("%s: nothing slid", step.what)
		}
	}
}

// The lines between the panels are dragged, to give one more room and the
// other less: the sidebar is then as wide as it was dragged to, and the
// right panel has the share it was dragged to. Pressed twice, they are as
// they were at first.
func TestTheLinesBetweenThePanelsAreDragged(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	for range 20 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	drag := func(x, by float32) {
		tt.Move(x, 400)
		tt.Frame()
		tt.Press(x, 400)
		tt.Frame()
		for k := range 5 {
			tt.Move(x+by*float32(k+1)/5, 400)
			tt.Frame()
		}
		tt.Release(x+by, 400)
		tt.Frame()
		tt.Frame()
	}
	side := a.sidebarW
	drag(side, 60)
	if a.sidebarW != side+60 {
		t.Errorf("dragged by 60, the sidebar %.0f wide is %.0f wide", side, a.sidebarW)
	}
	if l, ok := tt.Access(locales.SidebarLabel()); !ok || abs(l.Bounds.W-a.sidebarW) > 1 {
		t.Errorf("the sidebar shows %.0f wide, of %.0f", l.Bounds.W, a.sidebarW)
	}
	// The right panel: narrower as its line is dragged to the right.
	was, edge := a.widths["right"], 1400-a.widths["right"]-1
	drag(edge, 80)
	if now := a.widths["right"]; abs(was-now-80) > 2 {
		t.Errorf("dragged by 80, the right panel %.0f wide is %.0f wide", was, now)
	}
	// Pressed twice: as at first.
	for _, line := range []func() float32{
		func() float32 { return a.sidebarW },
		func() float32 { return 1400 - a.widths["right"] - 1 },
	} {
		x := line() // where it is now, the other having moved it
		tt.Press(x, 400)
		tt.Release(x, 400)
		tt.Press(x, 400)
		tt.Release(x, 400)
		tt.Frame()
		tt.Frame()
	}
	if a.sidebarW != defaultSidebarW || a.centerPct != defaultCenterPct {
		t.Errorf("pressed twice, the sidebar is %.0f wide and what is between has %.0f%%", a.sidebarW, a.centerPct)
	}
}

// The commit the others are compared with stands in the sidebar as high
// as the commits beside it, from the first frame the screen shows: where
// they were laid out the last time stands until they are again, though
// they are built anew each time the screen comes back.
func TestTheBaseOfTheCommitsComparedKeepsItsPlace(t *testing.T) {
	s := gittest.Sample(t)
	repo, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.Go = func(f func()) { f() }
	a.Load()
	type built struct {
		at        time.Time
		over, top float32
		on, first bool
	}
	var builds []built
	tt := ui.NewTester(func(c *ui.Context) {
		a.View(c)
		cmp := &a.compare
		first := len(builds) == 0 || !builds[len(builds)-1].at.Equal(c.Now())
		builds = append(builds, built{c.Now(), cmp.overY, cmp.filesY - cmp.overY, a.screen == screenCompare, first})
	}, 1400, 860)
	rest := func() {
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	rest()
	a.compareMany([]string{a.commits[0].Hash, a.commits[1].Hash, a.commits[2].Hash}, true)
	a.show(screenCompare)
	rest()
	over, top := a.compare.overY, a.compare.filesY-a.compare.overY
	if over <= 0 || top <= 0 {
		t.Fatalf("the commits begin at %.0f and are %.0f high", over, top)
	}
	// Left and come back to, several times: built first in each frame, the
	// base is where it was, as high as it was.
	for range 3 {
		a.show(screenCompare)
		rest()
		builds = nil
		a.show(screenCompare)
		rest()
		for _, b := range builds {
			if b.on && b.first && (abs(b.over-over) > 1 || abs(b.top-top) > 1) {
				t.Errorf("come back to, the commits begin at %.0f and are %.0f high in a frame, not at %.0f and %.0f", b.over, b.top, over, top)
			}
		}
	}
}

// Pull and Push tell how many commits there are to pull and to push in
// all the branches together, not in the one checked out alone: what is
// left on them after it is pulled or pushed is of the others, which the
// sidebar tells.
func TestTheCountsOfPullAndPushAreOfEveryBranch(t *testing.T) {
	a, _ := open(t, gittest.Sample(t))
	n := 0
	for i := range a.refs {
		if a.refs[i].Kind != git.Branch {
			continue
		}
		if a.refs[i].Head {
			a.refs[i].Behind, a.refs[i].Ahead = 0, 1
		} else {
			a.refs[i].Behind, a.refs[i].Ahead = 2, 3
			n++
		}
	}
	if n == 0 {
		t.Fatal("there is one branch alone")
	}
	if behind, ahead := a.apart(); behind != 2*n || ahead != 1+3*n {
		t.Errorf("with %d branches beside the one checked out: %d to pull, %d to push", n, behind, ahead)
	}
}

// menuOf is menu for a text that shows more than once: it chooses the
// item in the menu of the one that has it, as a file in the list of those
// in conflict, which is named over what resolves it too.
func menuOf(t *testing.T, tt *ui.Tester, text, item string) {
	t.Helper()
	for _, e := range tt.AccessAll() {
		if e.Name != text {
			continue
		}
		tt.RightClickAt(e.Bounds.X+e.Bounds.W/2, e.Bounds.Y+e.Bounds.H/2)
		if slices.Contains(tt.Menu(), item) {
			if err := tt.ChooseMenuItem(item); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			return
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	t.Fatalf("no %q with %q in its menu", text, item)
}

// The sidebar is shut and opened by the user too, from a button at the
// head of what is beside it: the graph, and what shows in its place. It
// slides as it does for a screen, stays shut from one of them to the
// next, and is as wide after as it was.
func TestTheSidebarIsShutByTheUser(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.sidebarW = 260
	settle := func() {
		prev := a.shownLeft
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
			if step := a.shownLeft - prev; step > 160 || step < -160 {
				t.Errorf("the sidebar went by %.0f in a frame", step)
			}
			prev = a.shownLeft
		}
	}
	settle()
	if tt.HasText(locales.SidebarShow()) {
		t.Fatal("it is offered to be shown, and shows")
	}
	click(t, tt, locales.SidebarHide())
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if a.shownLeft <= 0 || a.shownLeft >= 260 {
		t.Errorf("a frame after, the sidebar is %.0f wide: it does not slide", a.shownLeft)
	}
	settle()
	if a.shownLeft != 0 || tt.HasText(locales.SidebarHide()) || tt.HasText(locales.SidebarBranches()) {
		t.Fatalf("shut, the sidebar is %.0f wide: %q", a.shownLeft, tt.Texts())
	}
	// In the place of the graph, the button is before the way back.
	a.show(screenReflog)
	settle()
	show, ok := tt.Find(locales.SidebarShow())
	back, there := tt.Find(locales.DiffBack())
	if a.shownLeft != 0 || !ok || !there || show.X >= back.X {
		t.Fatalf("at the reflog the sidebar is %.0f wide, the button at %v and the way back at %v", a.shownLeft, show, back)
	}
	click(t, tt, locales.SidebarShow())
	settle()
	if a.shownLeft != 260 || a.sidebarW != 260 || !tt.HasText(locales.SidebarHide()) {
		t.Errorf("opened, the sidebar is %.0f wide of %.0f", a.shownLeft, a.sidebarW)
	}
	// Where a screen has no use for the sidebar, there is nothing to shut.
	a.show(screenPulls)
	settle()
	if tt.HasText(locales.SidebarHide()) || tt.HasText(locales.SidebarShow()) {
		t.Error("the button shows at the requests, where there is no sidebar")
	}
}
