package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

func shell(t *testing.T) (*Shell, *ui.Tester) {
	t.Helper()
	s := NewShell()
	tt := ui.NewTester(s.View, 1400, 860)
	tt.Frame()
	return s, tt
}

func TestOpenRepositoriesInTabs(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	two.Commit("Only in the second", "second.txt", "2\n")
	s, tt := shell(t)
	var saved settings.Settings
	s.OnSettings = func(set settings.Settings) { saved = set }
	var title string
	s.OnTitle = func(name string) { title = name }

	// Without a repository, the window says how to open one.
	wantTexts(t, tt, "Catree", locales.OpenRepository())

	s.PickFolder = func() string { return one.Dir }
	click(t, tt, locales.WelcomeOpen())
	tt.Frame()
	wantTexts(t, tt, filepath.Base(one.Dir), "Merge feature")
	if title != filepath.Base(one.Dir) {
		t.Errorf("the title is %q", title)
	}

	// A second, from the + of the tabs.
	s.PickFolder = func() string { return two.Dir }
	if err := tt.Click(locales.OpenRepository()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.OpenRepository()); err != nil {
		t.Fatalf("%v: the menu has %q", err, tt.Menu())
	}
	tt.Frame()
	tt.Frame()
	tabs, active := s.Tabs()
	if len(tabs) != 2 || active != 1 {
		t.Fatalf("%d tabs, tab %d shown", len(tabs), active)
	}
	wantTexts(t, tt, "Only in the second", filepath.Base(one.Dir), filepath.Base(two.Dir))
	if !slices.Equal(saved.Tabs, []string{tabs[0].Dir(), tabs[1].Dir()}) || saved.ActiveTab != 1 || saved.Recent[0] != tabs[1].Dir() {
		t.Errorf("kept %+v", saved)
	}

	// A click on the first tab shows it; opening it again shows it too.
	click(t, tt, filepath.Base(one.Dir))
	tt.Frame()
	if _, active := s.Tabs(); active != 0 || slices.Contains(tt.Texts(), "Only in the second") {
		t.Errorf("tab %d shown after the click", active)
	}
	s.Open(two.Dir)
	s.Open(one.Dir)
	if tabs, active := s.Tabs(); len(tabs) != 2 || active != 0 {
		t.Errorf("%d tabs, tab %d shown, after opening both again", len(tabs), active)
	}

	// Closed, a tab leaves the other; the last leaves the window as it began.
	click(t, tt, locales.TabClose(filepath.Base(one.Dir)))
	tt.Frame()
	if tabs, _ := s.Tabs(); len(tabs) != 1 || tabs[0].Dir() != tabs[0].repo.Dir || !slices.Contains(tt.Texts(), "Only in the second") {
		t.Fatalf("%d tabs after closing one", len(tabs))
	}
	click(t, tt, locales.TabClose(filepath.Base(two.Dir)))
	tt.Frame()
	wantTexts(t, tt, locales.OpenRecent(), filepath.Base(one.Dir), filepath.Base(two.Dir))
	if len(saved.Tabs) != 0 || len(saved.Recent) != 2 {
		t.Errorf("kept %+v", saved)
	}
}

func TestRestoreTheTabsOfTheLastTime(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	s.Settings.Tabs = []string{one.Dir, filepath.Join(t.TempDir(), "gone"), two.Dir}
	s.Settings.ActiveTab = 0
	s.Restore()
	tt.Frame()
	if tabs, active := s.Tabs(); len(tabs) != 2 || active != 0 {
		t.Errorf("%d tabs, tab %d shown", len(tabs), active)
	}
}

func TestNotARepository(t *testing.T) {
	s, tt := shell(t)
	dir := t.TempDir()
	s.PickFolder = func() string { return dir }
	click(t, tt, locales.WelcomeOpen())
	tt.Frame()
	wantTexts(t, tt, locales.OpenNotARepository(tilde(dir)))

	// With a repository open too, and until it is dismissed.
	s.Open(gittest.Sample(t).Dir)
	s.Pick()
	tt.Frame()
	wantTexts(t, tt, locales.OpenNotARepository(tilde(dir)), "Merge feature")
	click(t, tt, locales.ProblemDismiss())
	if slices.Contains(tt.Texts(), locales.OpenNotARepository(tilde(dir))) {
		t.Error("still shown after it was dismissed")
	}
}

// The diff of a file follows the file as an editor writes it.
func TestTheDiffFollowsTheFile(t *testing.T) {
	r := gittest.Sample(t)
	r.Write("README.md", "# First\n")
	s, tt := shell(t)
	s.Open(r.Dir)
	tt.Frame()
	click(t, tt, locales.WipTitle())
	click(t, tt, "README.md")
	tabs, _ := s.Tabs()
	a := tabs[0]
	if a.diffNew != "# First\n" {
		t.Fatalf("the diff shows %q", a.diffNew)
	}
	r.Write("README.md", "# Second\n")
	s.Tick()
	tt.Frame()
	if a.diff == nil || a.diffNew != "# Second\n" {
		t.Errorf("after the file changed the diff shows %q", a.diffNew)
	}
	// Back as it was committed, there is no change left to show.
	r.Git("checkout", "--", "README.md")
	s.Tick()
	tt.Frame()
	if a.open != nil {
		t.Error("the diff of a change that is no more is still open")
	}
}

// What changes outside the app shows at the next tick: changes not
// committed, and a branch made in a terminal.
func TestTheWindowFollowsTheRepository(t *testing.T) {
	r := gittest.Sample(t)
	s, tt := shell(t)
	s.Open(r.Dir)
	tt.Frame()
	tabs, _ := s.Tabs()
	a := tabs[0]
	if a.wip {
		t.Fatal("changes before any is made")
	}
	r.Write("README.md", "# Changed outside\n")
	s.Tick()
	tt.Frame()
	wantTexts(t, tt, locales.WipTitle())
	r.Git("branch", "made-outside", "v1")
	s.Tick()
	tt.Frame()
	wantTexts(t, tt, "made-outside")
}

// TestSnapshotShell draws the window, with the repositories of
// CATREE_SNAPSHOT_REPOS in tabs, to CATREE_SNAPSHOT_SHELL.
func TestSnapshotShell(t *testing.T) {
	out := os.Getenv("CATREE_SNAPSHOT_SHELL")
	if out == "" {
		t.Skip("set CATREE_SNAPSHOT_SHELL to a png path")
	}
	s := NewShell()
	s.Settings.Theme = os.Getenv("CATREE_SNAPSHOT_THEME")
	s.Settings.Recent = []string{"/Users/ada/code/catree", "/Users/ada/code/gittu"}
	for _, dir := range strings.Fields(os.Getenv("CATREE_SNAPSHOT_REPOS")) {
		s.Open(dir)
	}
	tabs, _ := s.Tabs()
	for _, tab := range tabs {
		tab.ops = nil
	}
	tt := ui.NewTester(s.View, 1000, 560)
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// A repository is cloned from an address into a directory, and opens in
// a tab; what goes wrong is said in the dialog, which stays.
func TestCloneARepository(t *testing.T) {
	from := gittest.WithRemote(t)
	remote := strings.TrimSpace(from.Git("remote", "get-url", "origin"))
	s, tt := shell(t)
	var saved settings.Settings
	s.OnSettings = func(set settings.Settings) { saved = set }
	parent := t.TempDir()

	click(t, tt, locales.CloneRepository())
	wantTexts(t, tt, locales.CloneTitle(), locales.CloneAddress(), locales.CloneInto())
	// The directory is named after the repository until the user names it.
	d := &s.cloning
	d.address, d.parent = remote, parent
	tt.Frame()
	if d.name != "origin" {
		t.Fatalf("named %q", d.name)
	}
	wantTexts(t, tt, locales.CloneMakes(tilde(filepath.Join(parent, "origin"))))

	// Nothing there: said, and the dialog stays.
	d.address = filepath.Join(parent, "nothing.git")
	tt.Frame()
	click(t, tt, locales.CloneStart())
	tt.Frame()
	if !d.open || d.busy {
		t.Fatalf("after a clone that failed: %+v", d)
	}
	wantTexts(t, tt, locales.CloneNotFound())

	d.address, d.name, d.named = remote, "mine", true
	tt.Frame()
	click(t, tt, locales.CloneStart())
	tt.Frame()
	tabs, _ := s.Tabs()
	if d.open || len(tabs) != 1 || filepath.Base(tabs[0].Dir()) != "mine" {
		t.Fatalf("after the clone: open %v, err %q, tabs %d", d.open, d.err, len(tabs))
	}
	if saved.CloneDir != parent || s.problem != "" {
		t.Errorf("kept %q, problem %q", saved.CloneDir, s.problem)
	}
	wantTexts(t, tt, "mine", "Merge feature")

	// The next one goes to the same place, and not over what is there.
	s.AskClone()
	d = &s.cloning
	d.address, d.name, d.named = remote, "mine", true
	tt.Frame()
	if d.parent != parent {
		t.Errorf("the next clone goes to %q", d.parent)
	}
	click(t, tt, locales.CloneStart())
	tt.Frame()
	wantTexts(t, tt, locales.CloneExists(tilde(filepath.Join(parent, "mine"))))
}

func TestTheNameOfAClone(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/ada/engine.git":  "engine",
		"git@github.com:ada/engine.git":      "engine",
		"git@host:engine":                    "engine",
		" https://gitlab.com/g/sub/engine/ ": "engine",
		"":                                   "",
	} {
		if got := repoName(address); got != want {
			t.Errorf("%q: %q, want %q", address, got, want)
		}
	}
}

// The settings are the window's: their button is in the bar of the tabs,
// with a repository open or none, and what they change is kept.
func TestTheSettingsAreTheWindows(t *testing.T) {
	s, tt := shell(t)
	var saved settings.Settings
	s.OnSettings = func(set settings.Settings) { saved = set }
	click(t, tt, locales.SettingsButton())
	wantTexts(t, tt, locales.SettingsGeneral(), locales.SettingsLanguage())
	click(t, tt, locales.SettingsAppearance())
	click(t, tt, locales.SettingsNodesDots())
	if !saved.DotNodes() || !s.Settings.DotNodes() {
		t.Fatalf("saved %+v", saved)
	}
	click(t, tt, locales.SettingsDone())

	s.Open(gittest.Sample(t).Dir)
	tt.Frame()
	click(t, tt, locales.SettingsButton())
	click(t, tt, locales.SettingsAppearance())
	click(t, tt, locales.SettingsNodesPaws())
	if saved.DotNodes() {
		t.Errorf("saved %+v", saved)
	}
}

// A repository whose files are watched is read when they change, not at
// every tick; one whose watch ended is read at the ticks again.
func TestTheWindowWatchesTheFiles(t *testing.T) {
	r := gittest.Sample(t)
	s, tt := shell(t)
	var changed func(still bool)
	stopped := false
	s.Watch = func(dir string, fn func(still bool)) func() {
		if filepath.Base(dir) != filepath.Base(r.Dir) {
			t.Errorf("watching %s, not %s", dir, r.Dir)
		}
		changed = fn
		return func() { stopped = true }
	}
	s.Open(r.Dir)
	tt.Frame()
	s.Tick() // the first, which fetches, and reads it once
	tt.Frame()

	r.Write("README.md", "# Changed outside\n")
	s.Tick()
	tt.Frame()
	if tt.HasText(locales.WipTitle()) {
		t.Error("a tick read a repository that is watched")
	}
	changed(true)
	tt.Frame()
	wantTexts(t, tt, locales.WipTitle())

	// A change that comes while the app is busy is read at the next tick.
	tabs, _ := s.Tabs()
	a := tabs[0]
	r.Git("branch", "made-outside", "v1")
	a.busy = true
	changed(true)
	a.busy = false
	tt.Frame()
	if tt.HasText("made-outside") {
		t.Fatal("read while busy")
	}
	s.Tick()
	tt.Frame()
	wantTexts(t, tt, "made-outside")

	// The watch over, the ticks read as without one.
	changed(false)
	r.Git("branch", "made-later", "v1")
	s.Tick()
	tt.Frame()
	wantTexts(t, tt, "made-later")

	// A tab closed is watched no more.
	s.Open(r.Dir)
	s.Close(0)
	if stopped {
		t.Error("stopped a watch that had ended")
	}
	s.Open(r.Dir)
	s.Close(0)
	if !stopped {
		t.Error("the watch of a tab closed goes on")
	}
}

// The remotes are fetched now and then, without a word: the tab tells
// what they have that the branch has not.
func TestFetchInTheBackground(t *testing.T) {
	r := gittest.WithRemote(t)
	ahead(t, r)
	s, tt := shell(t)
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.Open(r.Dir)
	tt.Frame()

	// Opened, it is fetched at the first tick, then each time its time
	// has passed, and not before.
	s.Tick()
	tt.Frame()
	wantTexts(t, tt, "Fix it elsewhere", "↓1")
	tabs, _ := s.Tabs()
	first := tabs[0].fetched
	now = now.Add(time.Minute)
	s.Tick()
	if tabs[0].fetched != first {
		t.Fatal("fetched before its time")
	}
	now = now.Add(5 * time.Minute)
	s.Tick()
	tt.Frame()
	if tabs[0].fetched != now {
		t.Fatal("not fetched in its time")
	}
	if tabs[0].notice != "" || tabs[0].fetchFailed {
		t.Errorf("notice %q, failed %v", tabs[0].notice, tabs[0].fetchFailed)
	}

	// Turned off, nothing is fetched.
	s.Settings.FetchMinutes = -1
	r.Git("update-ref", "refs/remotes/origin/main", r.Git("rev-parse", "main"))
	now = now.Add(time.Hour)
	s.Tick()
	tt.Frame()
	if slices.Contains(tt.Texts(), "↓1") {
		t.Error("fetched though turned off")
	}
}

func TestTheMenuOfATab(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	var stopped []string // the repositories no longer watched
	s.Watch = func(dir string, fn func(still bool)) func() {
		return func() { stopped = append(stopped, filepath.Base(dir)) }
	}
	s.Open(one.Dir)
	s.Open(two.Dir)
	tt.Frame()
	menu(t, tt, filepath.Base(one.Dir), locales.TabCopyPath())
	tabs, _ := s.Tabs()
	if got := tt.Clipboard(); got != tabs[0].Dir() {
		t.Errorf("copied %q", got)
	}
	menu(t, tt, filepath.Base(one.Dir), locales.TabCloseOthers())
	if tabs, active := s.Tabs(); len(tabs) != 1 || active != 0 || filepath.Base(tabs[0].Dir()) != filepath.Base(one.Dir) {
		t.Errorf("%d tabs left", len(tabs))
	}
	// Those closed are closed as one closed alone is: watched no more.
	if !slices.Equal(stopped, []string{filepath.Base(two.Dir)}) {
		t.Errorf("no longer watched: %q, want that of the tab closed alone", stopped)
	}
}

// A linked worktree is watched where its files are, and where git keeps
// its branches: a commit made in the repository it was added to shows.
func TestTheWindowWatchesALinkedWorktree(t *testing.T) {
	r := gittest.Sample(t)
	linked := filepath.Join(t.TempDir(), "linked")
	r.Git("worktree", "add", "-q", "-b", "elsewhere", linked, "v1")
	s, tt := shell(t)
	var watched []string
	stopped := 0
	s.Watch = func(dir string, fn func(still bool)) func() {
		watched = append(watched, filepath.Base(dir))
		return func() { stopped++ }
	}
	s.Open(linked)
	tt.Frame()
	if len(watched) != 2 || watched[0] != "linked" || watched[1] != ".git" {
		t.Fatalf("watching %q", watched)
	}
	tabs, _ := s.Tabs()
	tabs[0].Close()
	if stopped != 2 {
		t.Errorf("%d watches stopped", stopped)
	}
}

// The dialog that clones lists the repositories of the accounts signed
// in: a click takes the address of one, and what is typed finds one.
func TestCloneOneOfTheAccountsRepositories(t *testing.T) {
	s, tt := shell(t)
	var asked []string
	s.Accounts.Repos = func(kind forge.Kind, host string, sofar func([]forge.Listed)) ([]forge.Listed, error) {
		asked = append(asked, string(kind)+" "+host)
		switch host {
		case "github.com":
			return []forge.Listed{
				{Path: "ada/engine", Clone: "https://github.com/ada/engine.git", Private: true},
				{Path: "ada/notes", Clone: "https://github.com/ada/notes.git", About: "What was said"},
			}, nil
		case "gitlab.com":
			return nil, nil // nobody signed in there
		}
		return nil, forge.ErrRefused
	}
	s.AskClone()
	tt.Frame()
	tt.Frame()
	if want := []string{"github github.com", "gitlab gitlab.com"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	wantTexts(t, tt, locales.CloneYours(), "ada/engine", "ada/notes", locales.ClonePrivate(), "github.com")
	click(t, tt, "ada/notes")
	tt.Frame()
	d := &s.cloning
	if d.address != "https://github.com/ada/notes.git" || d.name != "notes" {
		t.Fatalf("picked: %q, named %q", d.address, d.name)
	}
	// What is typed is looked for in their names and in what is said.
	d.find = "ENGINE"
	tt.Frame()
	if tt.HasText("ada/notes") || !tt.HasText("ada/engine") {
		t.Error("finding engine:", tt.Texts())
	}
	d.find = "nothing like it"
	tt.Frame()
	wantTexts(t, tt, locales.CloneNoneFound())

	// With nobody signed in anywhere, the dialog is as it was.
	s.Accounts.Repos = func(forge.Kind, string, func([]forge.Listed)) ([]forge.Listed, error) { return nil, nil }
	s.AskClone()
	tt.Frame()
	tt.Frame()
	if tt.HasText(locales.CloneYours()) {
		t.Error("a list of no repositories shows")
	}
}

// A directory is made a repository from the menu that opens one, and
// opened; one that is a repository already is opened as it is.
func TestANewRepository(t *testing.T) {
	s, tt := shell(t)
	dir := filepath.Join(t.TempDir(), "fresh")
	s.PickFolder = func() string { return dir }
	s.make()
	tt.Frame()
	if len(s.tabs) != 1 || filepath.Base(s.tabs[0].repo.Dir) != "fresh" || s.problem != "" {
		t.Fatalf("made: %d tabs, %q", len(s.tabs), s.problem)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Error(err)
	}
	one := gittest.Sample(t)
	s.PickFolder = func() string { return one.Dir }
	s.make()
	tt.Frame()
	if len(s.tabs) != 2 || s.tabs[1].head == "" {
		t.Errorf("a repository that was there: %d tabs", len(s.tabs))
	}
	var names []string
	for _, cmd := range s.commands() {
		names = append(names, cmd.Name)
	}
	if !slices.Contains(names, locales.NewRepository()) {
		t.Errorf("not among the commands: %q", names)
	}
}

// The text is made larger and smaller a size offered at a time, from the
// one it has, and no further than the ends; the size is kept as one
// chosen in the settings is, and every tab has it.
func TestTheTextIsMadeLargerAndSmaller(t *testing.T) {
	s, tt := shell(t)
	kept := float32(-1)
	s.OnSettings = func(set settings.Settings) { kept = set.FontSize }
	if err := s.Open(gittest.Sample(t).Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// With none set, from the size of the system.
	system := s.tabs[0].look.ui.FontSize
	s.Zoom(true)
	tt.Frame()
	if s.Settings.FontSize <= system || kept != s.Settings.FontSize || s.tabs[0].Settings.FontSize != kept || textScale <= 1 {
		t.Fatalf("from %v of the system: %v, kept %v, the tab has %v, drawn at %v", system, s.Settings.FontSize, kept, s.tabs[0].Settings.FontSize, textScale)
	}

	step := func(larger bool, want float32) {
		t.Helper()
		s.Zoom(larger)
		tt.Frame()
		if s.Settings.FontSize != want {
			t.Fatalf("the size is %v, want %v", s.Settings.FontSize, want)
		}
	}
	s.Settings.FontSize = 16
	step(true, 18)
	step(true, 20)
	step(true, 20)
	step(false, 18)
	s.Settings.FontSize = 12
	step(false, 11)
	step(false, 11)

	// Cmd with +, which is = with Shift.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	tt.Frame()
	if s.Settings.FontSize != 12 {
		t.Errorf("after Cmd with +, the size is %v", s.Settings.FontSize)
	}
}

// Beside the buttons of the window, which are at the end of the bar on
// Linux and Windows, the button of the settings stands as high as they
// do: in the middle of the room they take, however high the bar is. At
// the foot of the bar it was lower than them in 0.1.0-beta.10.
func TestTheSettingsStandAsHighAsTheButtonsOfTheWindow(t *testing.T) {
	s, tt := shell(t)
	s.Open(gittest.Sample(t).Dir)
	tt.Frame()
	foot, _ := tt.Find(locales.SettingsButton())
	for _, high := range []float32{38, 46, 60} {
		tt.SetTitleBar(ui.TitleBar{Height: high, Right: 120})
		tt.Frame()
		at, ok := tt.Find(locales.SettingsButton())
		if !ok {
			t.Fatal("no button of the settings")
		}
		if mid := at.Y + at.H/2; mid < high/2-0.5 || mid > high/2+0.5 {
			t.Errorf("with buttons %v high, the middle of the settings is at %v", high, mid)
		}
	}
	// Where the buttons are at the other end, it stays where it was.
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 78})
	tt.Frame()
	if at, _ := tt.Find(locales.SettingsButton()); at.Y != foot.Y {
		t.Errorf("without buttons beside it, it moved from %v to %v", foot.Y, at.Y)
	}
}

// Git is let in at the hosts of one's own while the user adds one, takes
// one off and opens another repository: it asks off the UI thread, which
// changes them meanwhile. Run with -race, it says what is read as it is
// written.
func TestGitIsLetInWhileTheHostsChange(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	s.Accounts.Token = func(host string) string { return "token of " + host }
	s.Accounts.SignOut = func(string) error { return nil }
	if err := s.Open(one.Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tab := s.tabs[0]
	letIn := func() bool {
		return slices.ContainsFunc(tab.repo.Auth(), func(c git.Cred) bool {
			return c.Origin == "https://git.example.org" && c.User == "x-access-token" && c.Password == "token of git.example.org"
		})
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				tab.repo.Auth()
			}
		}
	}()
	defer func() {
		close(stop)
		<-done
	}()

	tab.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAccounts())
	if letIn() {
		t.Fatal("git is let in at a host not added yet")
	}
	s.Accounts.host, s.Accounts.kind = "git.example.org", "GitHub Enterprise"
	tt.Frame()
	click(t, tt, locales.AccountAddHost())
	tt.Frame()
	if !letIn() {
		t.Errorf("the host added, git is not let in there: %+v", tab.repo.Auth())
	}
	if err := s.Open(two.Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	s.show(0)
	tt.Frame()
	click(t, tt, locales.AccountRemoveHost("git.example.org"))
	tt.Frame()
	if letIn() {
		t.Error("the host taken off, git is let in there still")
	}
}

// The dialog that clones, closed while it clones and opened again, is
// the same one: what it clones is under way still, and can be stopped.
func TestTheCloneUnderWayIsShownAgain(t *testing.T) {
	s := &Shell{}
	stopped := false
	s.cloning = cloning{open: false, busy: true, address: "somewhere", cancel: func() { stopped = true }}
	s.AskClone()
	if d := &s.cloning; !d.open || !d.busy || d.address != "somewhere" || d.cancel == nil {
		t.Fatalf("opened again: %+v", *d)
	}
	s.cloning.cancel()
	if !stopped {
		t.Error("it cannot be stopped")
	}
}
