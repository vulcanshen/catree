package app

import (
	"fmt"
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
// looks for a name, and shows the refs that have it whatever is shut.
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

	// Looked for, a name shows whatever is shut, with the folders it is
	// in, and the sections that have none of it do not.
	click(t, tt, "v1") // the user is in the sidebar
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.sideFinding {
		t.Fatal("Cmd+F in the sidebar does not look for a name")
	}
	tt.Type("TOT")
	tt.Frame()
	tt.Frame()
	if got := sideNames(a); !slices.Equal(got, []string{locales.SidebarBranches() + " 1", "[topic 1]", " [cart 1]", "  total"}) {
		t.Fatalf("looking for a name: %q", got)
	}
	// Escape takes away what was typed, as in any field that looks for
	// something, and the rows are as they were; again, and the field goes.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.sideFinding || a.sideFind != "" || len(sideNames(a)) != 3 {
		t.Fatalf("after one Escape: finding %v, %q, %q", a.sideFinding, a.sideFind, sideNames(a))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.sideFinding || len(sideNames(a)) != 3 {
		t.Fatalf("after Escape: finding %v, %q", a.sideFinding, sideNames(a))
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
