package app

import (
	"github.com/egoist/mygo/ui/editor"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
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
	// Asked to leave out what it did not find, the list has the rows found
	// alone, and one chosen among them is the row it is.
	a.reflogFind.query = "MOVING to"
	tt.Frame()
	only := a.reflogFound()[0]
	out := (only + 1) % len(a.reflog)
	click(t, tt, locales.SearchModeFilter())
	tt.Frame()
	tt.Frame()
	if !a.reflogFind.filtering() || tt.HasText(a.reflog[out].Selector) {
		t.Fatalf("filtering %v, and %s shows", a.reflogFind.filtering(), a.reflog[out].Selector)
	}
	a.reflogAt, a.peek = -1, ""
	tt.Frame()
	click(t, tt, a.reflog[only].Selector)
	tt.Frame()
	tt.Frame()
	if a.reflogAt != only || a.peek != a.reflog[only].Hash {
		t.Errorf("chosen among those found: row %d, shows %q", a.reflogAt, a.peek)
	}
	click(t, tt, locales.SearchModeFind())
	tt.Frame()
	tt.Frame()
	if a.reflogFind.filtering() || !tt.HasText(a.reflog[out].Selector) || a.reflogAt != only {
		t.Errorf("back to all the rows: filtering %v, row %d", a.reflogFind.filtering(), a.reflogAt)
	}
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

// A host is called by the kind the app knows it as, whatever its name,
// else by what its address says.
func TestTheNameOfAHost(t *testing.T) {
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
		if name := hostName(c.kind, c.address); name != c.want {
			t.Errorf("%s: %q", c.address, name)
		}
	}
}

// The branches of the remotes are under the remote each is of, which
// says where it is.
func TestTheRemotesOfTheSidebar(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	s.Git("remote", "add", "mirror", "git@gitlab.com:ada/engine.git")
	s.Git("remote", "add", "disk", "/srv/git/engine.git")
	s.Git("update-ref", "refs/remotes/origin/main", "v1")
	s.Git("update-ref", "refs/remotes/origin/topic/one", "v1")
	s.Git("update-ref", "refs/remotes/mirror/main", "v1")
	s.Git("update-ref", "refs/remotes/disk/main", "v1")
	a, tt := open(t, s)
	var rows []string
	for _, r := range a.side {
		switch {
		case r.dir != "":
			rows = append(rows, "<"+r.dir+" in "+r.remote+">")
		case r.ref == nil && r.remote != "":
			rows = append(rows, "["+r.remote+" "+r.host+"]")
		case r.ref != nil && r.ref.Kind == git.Remote:
			rows = append(rows, r.ref.Name+" of "+r.remote)
		}
	}
	want := []string{"[disk ]", "disk/main of disk", "[mirror GitLab]", "mirror/main of mirror", "[origin GitHub]", "origin/main of origin", "<topic in origin>", "origin/topic/one of origin"}
	if !slices.Equal(rows, want) {
		t.Errorf("%q", rows)
	}
	wantTexts(t, tt, "origin", "GitHub", "mirror", "GitLab", "topic", "one", "origin/topic/one")
	if tt.HasText("Bitbucket") {
		t.Error("a host nobody named shows")
	}
}

// A line that did not change stands for one of the other side, which the
// hosts want told with it; one of a change stands for none.
func TestTheLineAcrossADiff(t *testing.T) {
	// Lines 2 and 3 became three lines, 2 to 4; line 7 of the old was
	// taken away.
	hunks := []editor.DiffHunk{{OldStart: 2, OldEnd: 4, NewStart: 2, NewEnd: 5}, {OldStart: 7, OldEnd: 8, NewStart: 8, NewEnd: 8}}
	for _, c := range []struct {
		line      int
		old       bool
		want      int
		unchanged bool
	}{{0, false, 0, true}, {3, false, 0, false}, {5, false, 4, true}, {9, false, 9, true}, {7, true, 0, false}, {4, true, 5, true}, {8, true, 8, true}} {
		if got, same := across(hunks, c.line, c.old); same != c.unchanged || same && got != c.want {
			t.Errorf("line %d, old %v: %d, %v", c.line, c.old, got, same)
		}
	}
}

// The directories the repository is checked out in show in the sidebar
// once there is more than this one, with the repositories it keeps; one
// is opened in a tab of its own, and one added is taken away.
func TestThePlacesOfTheSidebar(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	if tt.HasText(locales.SidebarWorktrees()) || tt.HasText(locales.SidebarSubmodules()) {
		t.Fatal("alone, the repository shows where else it is")
	}
	side := filepath.Join(t.TempDir(), "side")
	s.Git("worktree", "add", "-b", "side", side)
	other := gittest.Sample(t)
	s.Git("-c", "protocol.file.allow=always", "submodule", "add", other.Dir, "vendor/lib")
	var opened []string
	a.OpenDir = func(dir string) { opened = append(opened, filepath.Base(dir)) }
	a.Load()
	tt.Frame()
	wantTexts(t, tt, locales.SidebarWorktrees(), locales.SidebarSubmodules(), "vendor/lib")
	if len(a.trees) != 2 || len(a.subs) != 1 {
		t.Fatalf("%+v, %+v", a.trees, a.subs)
	}
	// The row of the directory added, under the title of its section.
	at := -1
	for i, r := range a.side {
		if r.tree != nil && !r.tree.Main {
			at = i
		}
	}
	if at < 0 || !a.side[at-2].header() || a.side[at-2].title() != locales.SidebarWorktrees() {
		t.Fatalf("the rows: %+v", a.side)
	}
	if err := tt.RightClick("vendor/lib"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuOpenInTab()); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	if len(opened) != 1 || opened[0] != "lib" {
		t.Errorf("opened %q", opened)
	}
	a.removeWorktree(a.side[at].tree.Path)
	tt.Frame()
	tt.Frame()
	if len(a.trees) != 1 || tt.HasText(locales.SidebarWorktrees()) {
		t.Errorf("taken away: %+v", a.trees)
	}
}

// A branch that went its own way from the one it follows says, before it
// is pulled, that pulling it would not go through by itself, and where.
func TestAPullThatWouldConflict(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	s.Git("checkout", "-q", "-b", "theirs")
	s.Write("README.md", "# Theirs\n")
	s.Git("commit", "-am", "Theirs")
	s.Git("update-ref", "refs/remotes/origin/main", "theirs")
	s.Git("checkout", "-q", "main")
	s.Git("branch", "-D", "theirs")
	s.Git("branch", "--set-upstream-to=origin/main", "main")
	a, tt := open(t, s)
	if len(a.clash) != 0 {
		t.Fatalf("behind alone, it would conflict: %q", a.clash)
	}
	s.Write("README.md", "# Ours\n")
	s.Git("commit", "-am", "Ours")
	a.Load()
	tt.Frame()
	if got := a.clash["main"]; !slices.Equal(got, []string{"README.md"}) {
		t.Fatalf("it would conflict in %q", a.clash)
	}
	// Said on the button that pulls, under the pointer; not beside the
	// branch, where nothing has been pulled yet.
	if tt.HasText(locales.ClashWarning("README.md")) {
		t.Error("it is said before the pointer asks")
	}
	wantTip(t, tt, locales.PullButton(), locales.ClashWarning("README.md"))
	if got := clashFiles([]string{"a", "b", "c", "d", "e", "f", "g"}); got != locales.ClashMore("a, b, c, d, e", "2") {
		t.Errorf("of many: %q", got)
	}
}

// A branch is checked out in a directory of its own from its menu, which
// is then opened in a tab; one checked out already is not twice, and a
// new branch is made of it.
func TestANewWorktree(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	var opened []string
	a.OpenDir = func(dir string) { opened = append(opened, dir) }
	a.askNewWorktree("feature")
	tt.Frame()
	d := &a.treeDialog
	if d.taken || d.name != filepath.Base(s.Dir)+"-feature" || filepath.Base(d.parent) != filepath.Base(filepath.Dir(s.Dir)) {
		t.Fatalf("for a branch nobody is on: %+v", d)
	}
	wantTexts(t, tt, locales.WorktreeTitle("feature"), locales.WorktreeAdd())
	d.parent, d.name = t.TempDir(), "beside"
	tt.Frame()
	click(t, tt, locales.WorktreeAdd())
	tt.Frame()
	tt.Frame()
	if d.open || len(opened) != 1 || opened[0] != d.path() || len(a.trees) != 2 || a.trees[1].Branch != "feature" {
		t.Fatalf("added: %+v, opened %q, %+v", d, opened, a.trees)
	}
	wantTexts(t, tt, locales.SidebarWorktrees(), "beside")

	// Checked out there now, and main here: neither is checked out again.
	for _, branch := range []string{"feature", "main"} {
		a.askNewWorktree(branch)
		tt.Frame()
		if !d.taken {
			t.Fatalf("%s is checked out already: %+v", branch, d)
		}
		wantTexts(t, tt, locales.WorktreeTaken(branch))
		d.open = false
		tt.Frame()
	}
	a.askNewWorktree("main")
	d.fresh, d.parent, d.name = "feature", t.TempDir(), "again"
	a.submitWorktree()
	if d.err != locales.BranchNameTaken() {
		t.Errorf("a name that is taken: %q", d.err)
	}
	d.fresh, d.parent, d.name = "hotfix", filepath.Dir(opened[0]), filepath.Base(opened[0])
	a.submitWorktree()
	tt.Frame()
	if d.err != locales.WorktreeExists(tilde(opened[0])) || !d.open {
		t.Errorf("into a directory that is there: %q", d.err)
	}
	// Nothing of it is left: the branch it would have made is not there.
	if got := s.Git("branch", "--list", "hotfix"); got != "" {
		t.Errorf("a branch was left behind: %q", got)
	}
	d.parent, d.name = t.TempDir(), "again"
	a.submitWorktree()
	tt.Frame()
	if d.open || len(a.trees) != 3 || a.trees[2].Branch != "hotfix" {
		t.Errorf("of a new branch: %+v, %+v", d, a.trees)
	}
}

// Commits are picked in the graph to be compared, one at a time or
// several chosen together, and
// shown side by side on a screen of their own, from the oldest to the
// newest whatever the order they were picked in: one is the base, where
// it is, and the files in which
// each other differs from it are listed under their cards. A file shows
// under them when asked, and has the screen to itself when made large,
// with the way back to the commits compared.
func TestCommitsCompared(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	hash := func(subject string) string {
		for _, cm := range a.commits {
			if cm.Subject == subject {
				return cm.Hash
			}
		}
		t.Fatalf("no commit %q", subject)
		return ""
	}
	start, parser, notes, merge := hash("Start"), hash("Add the parser"), hash("Rename the notes"), hash("Merge feature")
	wantTexts(t, tt, locales.CompareButton())
	if err := tt.RightClick("Start"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.MenuCompareAdd()); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	cmp := &a.compare
	if !slices.Equal(cmp.picked, []string{start}) || cmp.base != start {
		t.Fatalf("picked %q, of base %q", cmp.picked, cmp.base)
	}
	wantTexts(t, tt, locales.CompareButtonCount("1"))
	// Picked, its menu takes it out.
	tt.RightClick("Start")
	if items := tt.Menu(); !slices.Contains(items, locales.MenuCompareRemove()) || slices.Contains(items, locales.MenuCompareAdd()) {
		t.Errorf("the menu of one picked: %q", items)
	}
	tt.CloseMenu()
	click(t, tt, locales.CompareButtonCount("1"))
	tt.Frame()
	wantTexts(t, tt, locales.CompareTitle(), locales.CompareBase(), locales.CompareOne(), "Start")
	// Picked from the newest back, they still stand from the oldest on:
	// time reads from left to right.
	for _, h := range []string{merge, notes, hash("Describe the project"), parser} {
		a.compareAdd(h)
	}
	tt.Frame()
	tt.Frame()
	if len(cmp.picked) != 5 || cmp.busy || cmp.err != "" {
		t.Fatalf("the five picked: %+v", cmp)
	}
	// The newest is the base, until the user makes another it.
	if cmp.base != merge || cmp.chosen || cmp.picked[4] != merge || !slices.IsSortedFunc(cmp.picked, func(x, y string) int { return a.rowOf[y] - a.rowOf[x] }) {
		t.Fatalf("not from the oldest to the newest: %q, of base %q", cmp.picked, cmp.base)
	}
	a.compareBase(start)
	tt.Frame()
	tt.Frame()
	said := func() []string {
		var said []string
		for _, r := range a.compareRows() {
			line := r.path
			for _, fc := range r.in {
				if fc == nil {
					line += " -"
				} else {
					line += " " + string(fc.Status)
				}
			}
			said = append(said, line)
		}
		return said
	}
	// Each in the column of its commit; nothing in that of the base.
	if got := said(); !slices.Contains(got, "parser.go - - - A A") {
		t.Fatalf("the files that differ: %q", got)
	}
	wantTexts(t, tt, locales.CompareButtonCount("5"), "parser.go", short(parser), locales.CompareAdded(), locales.CompareUseBase())
	// The wheel goes through time as in the graph: up is toward the new,
	// which are to the right, and down toward the old, to the left.
	if cmp.scroll.MaxX <= 0 {
		t.Fatalf("the five fit the window: nothing to scroll (%v)", cmp.scroll.MaxX)
	}
	at, _ := tt.Find(locales.CompareUseBase()) // on a card of the commits
	tt.Wheel(at.X, at.Y, 0, -60)
	tt.Frame()
	if cmp.scroll.X != min(60, cmp.scroll.MaxX) {
		t.Errorf("the wheel up: at %v", cmp.scroll.X)
	}
	tt.Wheel(at.X, at.Y, 0, 200)
	tt.Frame()
	if cmp.scroll.X != 0 {
		t.Errorf("the wheel down: at %v", cmp.scroll.X)
	}
	// Under the commits it is not time the wheel goes through: over the
	// files it leaves the commits where they are.
	file, _ := tt.Find("parser.go")
	tt.Wheel(file.X, file.Y, 0, -60)
	tt.Frame()
	if cmp.scroll.X != 0 {
		t.Errorf("the wheel over the files: at %v", cmp.scroll.X)
	}

	// Another is made the base, where it is: the columns keep their
	// places, and the others are compared with it.
	was := slices.Clone(cmp.picked)
	a.compareBase(parser)
	tt.Frame()
	tt.Frame()
	if cmp.base != parser || !slices.Equal(cmp.picked, was) {
		t.Fatalf("the base, in its place: %q of %q", cmp.base, cmp.picked)
	}
	if got := said(); !slices.Contains(got, "parser.go D D D - -") {
		t.Errorf("from the commit that has it: %q", got)
	}

	// A file shows under the files, which stay; large, it has the screen,
	// with the way back to them; closed, they have it again.
	for _, r := range a.compareRows() {
		if r.path == "parser.go" {
			a.openCompared(start, *r.in[0])
		}
	}
	tt.Frame()
	tt.Frame()
	if a.open == nil || a.open.path != "parser.go" || a.diff == nil || !a.compareShows() {
		t.Fatalf("its diff: %+v", a.open)
	}
	wantTexts(t, tt, locales.CompareTitle(), locales.CompareUseBase(), locales.CompareAt(short(parser)), locales.CompareAt(short(start)),
		locales.CompareOf(short(parser), short(start)), locales.CompareEnlarge())
	if tt.HasText(locales.CompareBack()) {
		t.Error("under the files, it offers to go back to them")
	}
	click(t, tt, locales.CompareEnlarge())
	tt.Frame()
	if !cmp.large || tt.HasText(locales.CompareTitle()) || tt.HasText(locales.CompareUseBase()) {
		t.Error("large, the commits still show")
	}
	wantTexts(t, tt, locales.CompareBack(), locales.CompareAt(short(start)))
	click(t, tt, locales.CompareBack())
	tt.Frame()
	if cmp.large || !a.compareShows() {
		t.Errorf("back to the commits compared: %+v", cmp)
	}
	wantTexts(t, tt, locales.CompareTitle(), locales.CompareEnlarge())
	a.compareClose()
	tt.Frame()
	if a.open != nil || cmp.shown != "" || tt.HasText(locales.CompareEnlarge()) {
		t.Errorf("closed: %+v", cmp)
	}
	wantTexts(t, tt, locales.CompareTitle())

	// The base taken out, the newest of those left is it.
	a.compareAdd(parser)
	tt.Frame()
	if cmp.base != merge || cmp.chosen || len(cmp.picked) != 4 {
		t.Errorf("without its base: %q of %q", cmp.base, cmp.picked)
	}
	click(t, tt, locales.CompareClear())
	tt.Frame()
	wantTexts(t, tt, locales.CompareEmpty(), locales.CompareButton())

	// Several chosen in the graph, the menu of one of them is of them
	// all: it picks those not yet picked, and
	// takes out those that are. The menu of another row is its own.
	a.show(screenCompare) // the graph again
	a.compareAdd(notes)
	for _, h := range []string{start, notes, merge} {
		a.picks.Add(h)
	}
	tt.Frame()
	tt.RightClick("Add the parser")
	if items := tt.Menu(); !slices.Contains(items, locales.MenuCompareAdd()) {
		t.Errorf("the menu of a row not chosen: %q", items)
	}
	tt.CloseMenu()
	tt.Frame()
	tt.RightClick("Start")
	if items := tt.Menu(); !slices.Equal(items, []string{locales.MenuCompareAddMany(2), locales.MenuCompareRemoveMany(1)}) {
		t.Fatalf("the menu of several: %q", items)
	}
	if err := tt.ChooseMenuItem(locales.MenuCompareAddMany(2)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(cmp.picked) != 3 || cmp.picked[0] != start || !slices.IsSortedFunc(cmp.picked, func(x, y string) int { return a.rowOf[y] - a.rowOf[x] }) || cmp.base != merge {
		t.Errorf("picked together: %q of base %q", cmp.picked, cmp.base)
	}
	tt.RightClick("Start")
	if err := tt.ChooseMenuItem(locales.MenuCompareRemoveMany(3)); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Frame()
	if len(cmp.picked) != 0 || cmp.base != "" {
		t.Errorf("taken out together: %q", cmp.picked)
	}
}

// The commits picked to be compared are remembered from one time the
// repository is open to the next, with their base; one the repository no
// longer has is left out.
func TestTheComparisonIsKept(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	hash := func(subject string) string {
		for _, cm := range a.commits {
			if cm.Subject == subject {
				return cm.Hash
			}
		}
		t.Fatalf("no commit %q", subject)
		return ""
	}
	start, parser, notes := hash("Start"), hash("Add the parser"), hash("Rename the notes")
	if _, err := os.Stat(filepath.Join(s.Dir, ".catree", "view.json")); err == nil {
		t.Fatal("kept before there is anything to keep")
	}
	a.compareAdd(start)
	a.compareAdd(parser)
	a.compareAdd(notes)
	a.compareBase(parser)
	tt.Frame()

	again := New(a.repo)
	if cmp := &again.compare; !slices.Equal(cmp.picked, a.compare.picked) || len(cmp.picked) != 3 || cmp.picked[0] != start || cmp.base != parser {
		t.Fatalf("opened again: %q of base %q", cmp.picked, cmp.base)
	}
	if out := s.Git("status", "--porcelain"); out != "" {
		t.Errorf("what is kept shows among the changes: %q", out)
	}
	// One gone from the repository is left out, and the base with it.
	data, _ := os.ReadFile(filepath.Join(s.Dir, ".catree", "view.json"))
	gone := strings.Repeat("0", 40)
	os.WriteFile(filepath.Join(s.Dir, ".catree", "view.json"), []byte(strings.ReplaceAll(string(data), parser, gone)), 0o644)
	again = New(a.repo)
	if cmp := &again.compare; !slices.Equal(cmp.picked, []string{start, notes}) || cmp.base != notes {
		t.Errorf("without the one gone: %q of base %q", cmp.picked, cmp.base)
	}
	// Cleared, nothing is picked the next time.
	again.compareMany([]string{start, notes}, false)
	if cmp := &New(a.repo).compare; len(cmp.picked) != 0 || cmp.base != "" {
		t.Errorf("after clearing: %q", cmp.picked)
	}
}
