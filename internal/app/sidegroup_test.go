package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// sideNames are the rows of the sidebar as they read: a title with how
// many it holds, a folder in brackets, a ref by the name it shows.
func sideNames(a *App) []string {
	var rows []string
	for _, r := range a.side {
		switch {
		case r.ref != nil:
			rows = append(rows, strings.Repeat(" ", r.depth)+r.leaf)
		case r.dir != "":
			rows = append(rows, strings.Repeat(" ", r.depth)+fmt.Sprintf("[%s %d]", r.dir, r.count))
		case r.fold != "":
			rows = append(rows, fmt.Sprintf("%s %d", r.title(), r.count))
		}
	}
	return rows
}

// Branches named with slashes are in folders, by what comes before each
// slash, and a folder shuts with a click, as a title does with all under
// it: what is shut is kept with the repository. Cmd+F in the sidebar
// looks for a name, as the other searches do: no row goes, what holds
// one found opens, and the search goes to it.
func TestTheSidebarKeepsRefsInFolders(t *testing.T) {
	s := gittest.Sample(t)
	for _, name := range []string{"topic/login", "topic/cart/total", "fix/typo"} {
		s.Git("branch", name)
	}
	a, tt := open(t, s)
	want := []string{
		locales.SidebarBranches() + " 5", "feature", "[fix 1]", " typo", "main", "[topic 2]", " [cart 1]", "  total", " login",
		locales.SidebarTags() + " 1", "v1",
	}
	if got := sideNames(a); !slices.Equal(got, want) {
		t.Fatalf("the rows:\n%q\nwant\n%q", got, want)
	}

	// A folder shut hides what is in it, and no more.
	click(t, tt, locales.SidebarFold("topic"))
	tt.Frame()
	if got := sideNames(a); slices.Contains(got, " login") || slices.Contains(got, "  total") || !slices.Contains(got, " typo") || !slices.Contains(got, "[topic 2]") {
		t.Fatalf("with topic shut: %q", got)
	}
	// It is kept: the repository opened again has it shut still.
	b, _ := open(t, s)
	if got := sideNames(b); slices.Contains(got, " login") || !slices.Contains(got, " typo") {
		t.Fatalf("opened again: %q", got)
	}
	click(t, tt, locales.SidebarFold("topic"))
	tt.Frame()
	if got := sideNames(a); !slices.Contains(got, " login") {
		t.Fatalf("with topic open again: %q", got)
	}

	// A title shut hides its section; the others stay.
	click(t, tt, locales.SidebarFold(locales.SidebarBranches()))
	tt.Frame()
	if got := sideNames(a); !slices.Equal(got, []string{locales.SidebarBranches() + " 5", locales.SidebarTags() + " 1", "v1"}) {
		t.Fatalf("with the branches shut: %q", got)
	}

	// Looked for, a name shows whatever is shut, and the rest stays.
	click(t, tt, "v1") // the user is in the sidebar
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.sideFinding {
		t.Fatal("Cmd+F in the sidebar does not look for a name")
	}
	tt.Type("TOT")
	tt.Frame()
	tt.Frame()
	if got := sideNames(a); !slices.Equal(got, want) {
		t.Fatalf("looking for a name: %q", got)
	}
	if len(a.sideHits) != 1 || a.side[a.sideRow].leaf != "total" || !a.side[a.sideRow].hit {
		t.Fatalf("found %v, at %+v", a.sideHits, a.side[a.sideRow])
	}
	for _, r := range a.side {
		if wants := r.leaf == "total" || r.dir == "topic" || r.dir == "cart" || r.fold == "s:0"; r.fold+r.leaf != "" && r.hit != wants {
			t.Errorf("%q %q found: %v", r.fold, r.leaf, r.hit)
		}
	}
	// Escape takes away what was typed, as in any field that looks for
	// something, and the rows are as they were; again, and the field goes.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.sideFinding || a.sideFinder.query != "" || len(sideNames(a)) != 3 {
		t.Fatalf("after one Escape: finding %v, %q, %q", a.sideFinding, a.sideFinder.query, sideNames(a))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	// Pressed elsewhere, the user is no longer in the sidebar: Cmd+F
	// looks for a commit again.
	click(t, tt, "Add the parser")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if a.sideFocus || a.sideFinding {
		t.Fatalf("after a press in the graph: in the sidebar %v, finding %v", a.sideFocus, a.sideFinding)
	}
	if a.sideFinding || len(sideNames(a)) != 3 {
		t.Fatalf("after Escape: finding %v, %q", a.sideFinding, sideNames(a))
	}
}

// The directories the repository is checked out in are looked for as the
// refs are, by their names and the branches they are on, and their
// section shuts as the others do.
func TestTheSidebarLooksForWorktrees(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("worktree", "add", "-q", filepath.Join(t.TempDir(), "elsewhere"), "-b", "aside")
	a, tt := open(t, s)
	click(t, tt, "v1")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("elsew")
	tt.Frame()
	tt.Frame()
	if len(a.sideHits) != 1 || a.side[a.sideRow].tree == nil || treeName(a.side[a.sideRow].tree) != "elsewhere" {
		t.Fatalf("found %v, at %+v", a.sideHits, a.side[a.sideRow])
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	click(t, tt, locales.SidebarFold(locales.SidebarWorktrees()))
	tt.Frame()
	for _, r := range a.side {
		if r.tree != nil {
			t.Fatal("the directories show under a title that is shut")
		}
	}
}

// With many refs in a section, its folders start shut, but for the one
// the branch checked out is in.
func TestFoldersOfManyRefsStartShut(t *testing.T) {
	s := gittest.Sample(t)
	for i := range 40 {
		s.Git("branch", fmt.Sprintf("old/b%02d", i))
	}
	s.Git("checkout", "-q", "-b", "work/now")
	s.Git("branch", "work/later")
	a, _ := open(t, s)
	got := sideNames(a)
	if !slices.Contains(got, "[old 40]") || slices.Contains(got, " b00") {
		t.Errorf("the folder of many is open: %q", got)
	}
	if !slices.Contains(got, " now") || !slices.Contains(got, " later") {
		t.Errorf("the folder of the branch checked out is shut: %q", got)
	}
}
