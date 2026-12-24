package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// all is what a repository is at: its branches and tags, what is
// checked out, and what is changed in the work tree.
func all(s *gittest.Repo) string {
	return s.Git("for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags") +
		"\non " + s.Git("branch", "--show-current") + " " + s.Git("rev-parse", "HEAD") +
		"\n" + s.Git("status", "--porcelain")
}

// Each thing done is undone to what there was before it, and done again
// to what it made, with the two buttons.
func TestEachThingDoneIsUndoneAndDoneAgain(t *testing.T) {
	sample := func(t *testing.T) *gittest.Repo { return gittest.Sample(t) }
	topic := func(t *testing.T) *gittest.Repo {
		s := gittest.Sample(t)
		s.Git("checkout", "-q", "-b", "topic", "v1")
		s.Commit("Work on a topic", "topic.txt", "t\n")
		s.Git("checkout", "-q", "main")
		return s
	}
	for _, c := range []struct {
		name string
		repo func(t *testing.T) *gittest.Repo
		prep func(a *App, tt *ui.Tester)
		do   func(t *testing.T, a *App, tt *ui.Tester)
	}{
		{"amend", dirty, func(a *App, tt *ui.Tester) {
			tt.Click(locales.WipTitle())
			tt.Frame()
			tt.Click(locales.StagingStage("new.txt"))
			tt.Frame()
		}, func(t *testing.T, a *App, tt *ui.Tester) {
			click(t, tt, locales.CommitAmend())
			click(t, tt, locales.CommitButton())
		}},
		{"checkout", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "feature", locales.MenuCheckout("feature"))
		}},
		{"create branch", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "Start", locales.MenuCreateBranch())
			a.dialog.name = "fresh"
			click(t, tt, locales.BranchCreate())
		}},
		{"rename branch", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "feature", locales.MenuRename())
			a.dialog.name = "parser"
			click(t, tt, locales.BranchRename())
		}},
		{"delete branch", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "feature", locales.MenuDelete("feature"))
		}},
		{"create tag", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "Start", locales.MenuCreateTag())
			a.dialog.name = "v0"
			click(t, tt, locales.BranchCreate())
		}},
		{"delete tag", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "v1", locales.MenuDelete("v1"))
		}},
		{"merge", topic, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "topic", locales.MenuMerge("topic", "main"))
		}},
		{"cherry-pick", topic, func(a *App, tt *ui.Tester) { a.setAll(true); tt.Frame() }, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "Work on a topic", locales.MenuCherryPick())
		}},
		{"revert", sample, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "Rename the notes", locales.MenuRevert())
		}},
		{"rebase", func(t *testing.T) *gittest.Repo {
			s := topic(t)
			s.Git("checkout", "-q", "topic")
			return s
		}, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, "main", locales.MenuRebase("topic", "main"))
		}},
		{"pull", func(t *testing.T) *gittest.Repo {
			s := gittest.WithRemote(t)
			ahead(t, s)
			return s
		}, nil, func(t *testing.T, a *App, tt *ui.Tester) {
			click(t, tt, locales.PullButton())
		}},
		{"discard all", dirty, func(a *App, tt *ui.Tester) { tt.Click(locales.WipTitle()); tt.Frame() }, func(t *testing.T, a *App, tt *ui.Tester) {
			menu(t, tt, locales.StagingUnstaged(2), locales.MenuDiscardAll())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := c.repo(t)
			a, tt := open(t, s)
			if c.prep != nil {
				c.prep(a, tt)
			}
			before := all(s)
			c.do(t, a, tt)
			after := all(s)
			if a.notice != "" || after == before {
				t.Fatalf("not done: %q\n%s", a.notice, after)
			}
			click(t, tt, locales.UndoButton())
			if got := all(s); got != before || a.notice != "" {
				t.Fatalf("undone (%q):\n%s\nwant\n%s", a.notice, got, before)
			}
			click(t, tt, locales.RedoButton())
			if got := all(s); got != after || a.notice != "" {
				t.Fatalf("done again (%q):\n%s\nwant\n%s", a.notice, got, after)
			}
			click(t, tt, locales.UndoButton())
			if got := all(s); got != before {
				t.Errorf("undone a second time:\n%s\nwant\n%s", got, before)
			}
		})
	}
}
