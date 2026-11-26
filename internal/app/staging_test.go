package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// dirty is the sample with a tracked file changed and a new one.
func dirty(t *testing.T) *gittest.Repo {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\n")
	s.Write("new.txt", "new\n")
	return s
}

func TestUncommittedChangesHaveTheFirstRow(t *testing.T) {
	a, tt := open(t, dirty(t))
	wantTexts(t, tt, locales.WipTitle(), locales.WipFiles(2), "Merge feature")
	if !a.wip || a.graph.Len() != 6 || a.commitAt(0) != nil || a.commitAt(1).Subject != "Merge feature" {
		t.Fatalf("wip %v, %d rows", a.wip, a.graph.Len())
	}
	// The row is on HEAD's lane, joined to it.
	if a.graph.Lane(0) != a.graph.Lane(1) {
		t.Errorf("the changes are on lane %d, HEAD on lane %d", a.graph.Lane(0), a.graph.Lane(1))
	}

	// Commits below it are still reached by their refs, and show their own detail.
	click(t, tt, "feature")
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Add the parser" {
		t.Errorf("row %d chosen after clicking the branch", a.chosen)
	}
	wantTexts(t, tt, "parser.go")
}

func TestStageAndCommit(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	wantTexts(t, tt, locales.StagingUnstaged(2), locales.StagingStaged(0), "NOTES.txt", "new.txt")

	// Nothing staged, no message: no commit.
	if a.canCommit() {
		t.Error("can commit with nothing staged")
	}
	click(t, tt, locales.StagingStage("new.txt"))
	wantTexts(t, tt, locales.StagingUnstaged(1), locales.StagingStaged(1))
	if a.canCommit() {
		t.Error("can commit without a message")
	}
	click(t, tt, locales.CommitMessage())
	tt.Type("Add new")
	tt.Frame()
	click(t, tt, locales.CommitButton())

	if got := s.Git("log", "-1", "--format=%s"); got != "Add new" {
		t.Fatalf("HEAD is %q, want the new commit", got)
	}
	if got := s.Git("show", "--name-only", "--format=", "HEAD"); got != "new.txt" {
		t.Errorf("the commit has %q, want new.txt alone", got)
	}
	// The other change is left, its row still selected, the message gone.
	if !a.onWIP() || a.message != "" || len(a.commits) != 6 || a.commitAt(1).Subject != "Add new" {
		t.Errorf("after the commit: on the changes %v, message %q, %d commits", a.onWIP(), a.message, len(a.commits))
	}
	wantTexts(t, tt, "Add new", locales.StagingUnstaged(1), locales.StagingStaged(0))

	// Staging all and committing leaves nothing: the row goes, and the
	// new commit is selected.
	click(t, tt, locales.StagingStageAll())
	click(t, tt, locales.CommitMessage())
	tt.Type("Add a fourth note")
	tt.Frame()
	click(t, tt, locales.CommitButton())
	if a.wip || tt.HasText(locales.WipTitle()) {
		t.Error("the row of changes is still there")
	}
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Add a fourth note" {
		t.Errorf("row %d chosen after the last commit", a.chosen)
	}
	wantTexts(t, tt, locales.DetailFiles(1), "NOTES.txt")
}

func TestUnstage(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStageAll())
	wantTexts(t, tt, locales.StagingUnstaged(0), locales.StagingStaged(2))
	click(t, tt, locales.StagingUnstage("NOTES.txt"))
	wantTexts(t, tt, locales.StagingUnstaged(1), locales.StagingStaged(1))
	click(t, tt, locales.StagingUnstageAll())
	wantTexts(t, tt, locales.StagingUnstaged(2), locales.StagingStaged(0))
	if got := s.Git("diff", "--cached", "--name-only"); got != "" {
		t.Errorf("still staged: %q", got)
	}
	_ = a
}

func TestDiffOfUncommittedChanges(t *testing.T) {
	s := dirty(t)
	s.Git("add", "NOTES.txt")
	s.Write("NOTES.txt", "one\ntwo\nthree\nfour\nfive\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())

	// NOTES.txt is in both lists: staged with one line added to HEAD's,
	// and changed again since, by one more.
	staged, unstaged := a.status[0], a.status[0]
	a.openChange(staged, true)
	tt.Frame()
	if a.diff == nil {
		t.Fatal("no diff of the staged change")
	}
	if added, deleted := a.diff.Stats(); added != 1 || deleted != 0 || !strings.HasSuffix(a.diff.New.String(), "four\n") {
		t.Errorf("staged: +%d -%d, %q", added, deleted, a.diff.New.String())
	}
	a.openChange(unstaged, false)
	tt.Frame()
	if added, _ := a.diff.Stats(); added != 1 || !strings.HasSuffix(a.diff.New.String(), "five\n") || !strings.HasSuffix(a.diff.Old.String(), "four\n") {
		t.Errorf("unstaged: +%d, %q against %q", added, a.diff.New.String(), a.diff.Old.String())
	}

	// A new file shows whole; clicking its row opens it.
	a.closeDiff()
	tt.Frame()
	click(t, tt, "new.txt")
	if a.diff == nil || a.diff.Old.String() != "" || a.diff.New.String() != "new\n" {
		t.Error("no diff of the new file")
	}
}

func TestAHookThatStopsTheCommit(t *testing.T) {
	s := dirty(t)
	hook := filepath.Join(s.Dir, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'lint: trailing space'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStageAll())
	click(t, tt, locales.CommitMessage())
	tt.Type("Will not pass")
	tt.Frame()
	click(t, tt, locales.CommitButton())
	wantTexts(t, tt, "lint: trailing space")
	if a.message != "Will not pass" || len(a.commits) != 5 {
		t.Errorf("message %q, %d commits: the message stays for another try", a.message, len(a.commits))
	}
}

func TestRefreshFindsChangesMadeOutside(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	click(t, tt, "Add the parser")
	if a.wip {
		t.Fatal("a clean tree has a row of changes")
	}

	s.Write("new.txt", "new\n")
	a.Refresh()
	tt.Frame()
	wantTexts(t, tt, locales.WipTitle())
	// The selection stays on its commit as the row comes above it.
	if c := a.commitAt(a.chosen); c == nil || c.Subject != "Add the parser" {
		t.Errorf("row %d chosen after the changes appeared", a.chosen)
	}

	// A commit made outside reloads the graph.
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "Made outside")
	a.Refresh()
	tt.Frame()
	wantTexts(t, tt, "Made outside")
	if a.wip || len(a.commits) != 6 {
		t.Errorf("wip %v, %d commits", a.wip, len(a.commits))
	}
}

func TestFirstCommitOfAnEmptyRepo(t *testing.T) {
	s := gittest.New(t)
	s.Write("README.md", "# New\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, locales.StagingStageAll())
	click(t, tt, locales.CommitMessage())
	tt.Type("Start")
	tt.Frame()
	click(t, tt, locales.CommitButton())
	if len(a.commits) != 1 || a.commits[0].Subject != "Start" || a.wip {
		t.Errorf("%d commits, wip %v", len(a.commits), a.wip)
	}
}
