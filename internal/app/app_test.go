package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// open loads a repository into a window of 1400 by 860, with the work
// that the window does in the background done at once.
func open(t *testing.T, s *gittest.Repo) (*App, *ui.Tester) {
	t.Helper()
	repo, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.Load()
	tt := ui.NewTester(a.View, 1400, 860)
	tt.Frame()
	return a, tt
}

func click(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Click(text); err != nil {
		t.Fatalf("click %q: %v\ntexts: %q", text, err, tt.Texts())
	}
	tt.Frame()
}

// wantTip rests the pointer on what says text, and wants tip shown.
func wantTip(t *testing.T, tt *ui.Tester, text, tip string) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q is not shown: %q", text, tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tip != "" && !tt.HasText(tip) {
		t.Errorf("resting on %q does not say %q: %q", text, tip, tt.Texts())
	}
	tt.Move(0, 0)
	tt.Frame()
}

func wantTexts(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if !tt.HasText(s) {
			t.Errorf("no %q among %q", s, tt.Texts())
		}
	}
}

func TestGraphAndSidebar(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	wantTexts(t, tt,
		"Merge feature", "Add the parser", "Rename the notes", "Describe the project", "Start",
		locales.SidebarBranches(), locales.SidebarTags(), "main", "feature", "v1",
		locales.DetailNone())
	if tt.HasText(locales.SidebarRemotes()) || tt.HasText(locales.SidebarStashes()) {
		t.Error("sections without refs show")
	}
	if a.graph.Lanes() != 2 {
		t.Errorf("%d lanes, want 2", a.graph.Lanes())
	}

	// A ref of the sidebar selects its commit.
	click(t, tt, "feature")
	if a.chosen < 0 || a.commits[a.chosen].Subject != "Add the parser" {
		t.Fatalf("row %d chosen after clicking the branch", a.chosen)
	}
	wantTexts(t, tt, locales.DetailFiles(1), "parser.go", "ada@example.com")
}

func TestCommitDetailAndDiff(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	click(t, tt, "Describe the project")
	wantTexts(t, tt, "A longer explanation,\nover two lines.", locales.DetailFiles(1), "notes.txt", locales.DetailParents(1))

	click(t, tt, "notes.txt")
	if a.diff == nil {
		t.Fatal("no diff after clicking the file")
	}
	if added, deleted := a.diff.Stats(); added != 3 || deleted != 0 {
		t.Errorf("diff adds %d and deletes %d lines, want 3 and 0", added, deleted)
	}
	wantTexts(t, tt, locales.DiffBack())
	if tt.HasText("Merge feature") {
		t.Error("the graph still shows under the diff")
	}

	// Esc goes back to the graph, the commit still selected.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.open != nil || !tt.HasText("Merge feature") || !tt.HasText("notes.txt") {
		t.Errorf("after Esc: open %v, texts %q", a.open, tt.Texts())
	}

	// And so does the button. A moment later, or the click is the second
	// of a double click.
	tt.Advance(time.Second)
	click(t, tt, "notes.txt")
	click(t, tt, locales.DiffBack())
	if a.open != nil || !tt.HasText("Merge feature") {
		t.Errorf("after Back: open %v", a.open)
	}
}

func TestDiffOfRenameAndBinary(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("blob.bin", "a\x00b")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "Add a binary")
	a, tt := open(t, s)

	click(t, tt, "Rename the notes")
	click(t, tt, "NOTES.txt")
	wantTexts(t, tt, locales.DiffRenamedFrom("notes.txt"))
	// The sides of the diff say what they are.
	wantTexts(t, tt, locales.DiffBeforeCommit(), locales.DiffAtCommit(a.detail.Hash[:7]))
	if a.diff == nil {
		t.Fatal("no diff of the renamed file")
	}
	if added, deleted := a.diff.Stats(); added != 0 || deleted != 0 {
		t.Errorf("a pure rename adds %d and deletes %d lines", added, deleted)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	click(t, tt, "Add a binary")
	click(t, tt, "blob.bin")
	wantTexts(t, tt, locales.DiffBinary())
}

func TestEmptyRepo(t *testing.T) {
	_, tt := open(t, gittest.New(t))
	wantTexts(t, tt, locales.GraphEmpty())
}

// TestSnapshotRepo draws the window of the repository in
// CATREE_SNAPSHOT_REPO, at twice the size, to CATREE_SNAPSHOT.
func TestSnapshotRepo(t *testing.T) {
	out, dir := os.Getenv("CATREE_SNAPSHOT"), os.Getenv("CATREE_SNAPSHOT_REPO")
	if out == "" || dir == "" {
		t.Skip("set CATREE_SNAPSHOT to a png path and CATREE_SNAPSHOT_REPO to a repository")
	}
	snapshotLocale(t)
	repo, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	// CATREE_SNAPSHOT_STYLE is how the graph is drawn, as "dot,line".
	a.Settings.GraphNode, a.Settings.GraphLine, _ = strings.Cut(os.Getenv("CATREE_SNAPSHOT_STYLE"), ",")
	a.Settings.Theme = os.Getenv("CATREE_SNAPSHOT_THEME")
	// CATREE_SNAPSHOT_SIZE is the size of the text, as "16".
	fmt.Sscan(os.Getenv("CATREE_SNAPSHOT_SIZE"), &a.Settings.FontSize)
	a.ops = nil // leave no log in the repository
	a.Load()
	// CATREE_SNAPSHOT_WINDOW is the size of the window, as "1400,860".
	w, h := 1000, 560
	fmt.Sscanf(os.Getenv("CATREE_SNAPSHOT_WINDOW"), "%d,%d", &w, &h)
	tt := ui.NewTester(a.View, w, h)
	tt.SetScale(2)
	tt.Frame()
	// CATREE_SNAPSHOT_SELECT is a text to click first, as the subject of
	// a commit or the name of a branch, several with a | between.
	for _, text := range strings.Split(os.Getenv("CATREE_SNAPSHOT_SELECT"), "|") {
		if text != "" {
			click(t, tt, text)
		}
	}
	// CATREE_SNAPSHOT_COMPARE opens Diff with commits, told by how their
	// subjects begin, with a | between; CATREE_SNAPSHOT_FILE is a file to
	// click there after.
	if subjects := os.Getenv("CATREE_SNAPSHOT_COMPARE"); subjects != "" {
		var hashes []string
		for _, subject := range strings.Split(subjects, "|") {
			for _, cm := range a.commits {
				if strings.HasPrefix(cm.Subject, subject) {
					hashes = append(hashes, cm.Hash)
				}
			}
		}
		a.compareMany(hashes, true)
		a.show(screenCompare)
		for range 10 {
			tt.Frame()
		}
		if file := os.Getenv("CATREE_SNAPSHOT_FILE"); file != "" {
			click(t, tt, file)
		}
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	// CATREE_SNAPSHOT_ACROSS lays the graph across, once what is to be
	// chosen is: its commits are read, and it comes to rest.
	if os.Getenv("CATREE_SNAPSHOT_ACROSS") != "" {
		a.setAcross(true)
		for range 60 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	// CATREE_SNAPSHOT_POINTER is where the pointer rests, as "700,300".
	if at := os.Getenv("CATREE_SNAPSHOT_POINTER"); at != "" {
		var x, y float32
		fmt.Sscanf(at, "%f,%f", &x, &y)
		tt.Move(x, y)
		tt.Frame()
		tt.Frame()
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestSnapshotIcons draws the marks of the graph, large and at their own
// size, to CATREE_SNAPSHOT_ICONS, to choose among them.
func TestSnapshotIcons(t *testing.T) {
	out := os.Getenv("CATREE_SNAPSHOT_ICONS")
	if out == "" {
		t.Skip("set CATREE_SNAPSHOT_ICONS to a png path")
	}
	marks := []struct {
		name string
		draw func(p *ui.Painter, cx, cy, size float32, c ui.Color)
	}{
		{"Tag", drawTag},
		{"Trail", drawTrail},
		{"Paw", func(p *ui.Painter, cx, cy, size float32, c ui.Color) { drawPaw(p, cx, cy, size, 0, c) }},
	}
	view := func(c *ui.Context) {
		t := c.Theme()
		ui.Row(c).Fill().Center().Gap(40).Children(func() {
			for _, m := range marks {
				ui.Column(c).AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Text(c, m.name).Bold()
					ui.Box(c).Size(120, 120).Draw(func(p *ui.Painter, r ui.Rect) {
						m.draw(p, r.X+r.W/2, r.Y+r.H/2, r.H, t.Warning)
					})
					ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
						for _, size := range []float32{24, 16, 12} {
							ui.Box(c).Size(size, size).Draw(func(p *ui.Painter, r ui.Rect) {
								m.draw(p, r.X+r.W/2, r.Y+r.H/2, r.H, t.Warning)
							})
						}
					})
				})
			}
		})
	}
	tt := ui.NewTester(view, 600, 260)
	tt.SetScale(2)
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

func TestSnapshot(t *testing.T) {
	if os.Getenv("CATREE_SNAPSHOT_REPO") != "" {
		t.Skip("TestSnapshotRepo draws it")
	}
	out := os.Getenv("CATREE_SNAPSHOT")
	if out == "" {
		t.Skip("set CATREE_SNAPSHOT to a png path")
	}
	s := gittest.Sample(t)
	s.Write("README.md", "# Changed\n")
	s.Git("stash", "push", "-q", "-m", "wip")
	if os.Getenv("CATREE_SNAPSHOT_WIP") != "" {
		s.Write("NOTES.txt", "one\ntwo\nthree\nfour\n")
		s.Write("new.txt", "new\n")
		s.Write("parser.go", "package parser\n\n// Parse parses.\nfunc Parse() {}\n")
	}
	a, tt := open(t, s)
	switch {
	case os.Getenv("CATREE_SNAPSHOT_WIP") != "":
		click(t, tt, locales.WipTitle())
		click(t, tt, locales.StagingStage("new.txt"))
		a.message = "Add a note"
		if os.Getenv("CATREE_SNAPSHOT_DIFF") != "" {
			click(t, tt, "parser.go")
		}
	case os.Getenv("CATREE_SNAPSHOT_DIFF") != "":
		click(t, tt, "Add the parser")
		click(t, tt, "parser.go")
	default:
		click(t, tt, "Add the parser")
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// The hash of the commit shown is copied whole by its button.
func TestCopyTheHashOfTheCommitShown(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	click(t, tt, "Merge feature")
	hash := s.Git("rev-parse", "HEAD")
	wantTexts(t, tt, hash, "ada@example.com")
	click(t, tt, locales.MenuCopySHA())
	if got := tt.Clipboard(); got != hash || a.copied != hash {
		t.Errorf("copied %q, marked %q, want %s", got, a.copied, hash)
	}
	// A parent, clicked, is the commit shown.
	parent := s.Git("rev-parse", "HEAD^2")
	click(t, tt, locales.DetailParentShow(parent[:7]))
	tt.Frame()
	if a.chosenHash() != parent {
		t.Errorf("chosen %s, want the parent %s", a.chosenHash(), parent)
	}
	wantTexts(t, tt, parent)
}

// The author of the commit shown has their picture, once it is found:
// asked for once, of the host the repository is on, and not at all when
// the settings say so.
func TestThePictureOfTheAuthor(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "git@github.com:ada/engine.git")
	a, tt := open(t, s)
	var asked []string
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var file bytes.Buffer
	png.Encode(&file, img)
	a.Pictures = &Pictures{Lookup: func(repo forge.Repo, email, commit string, anywhere bool) ([]byte, error) {
		asked = append(asked, fmt.Sprint(repo.Path(), " ", email, " ", commit[:7], " ", anywhere))
		return file.Bytes(), nil
	}}
	a.Load()
	tt.Frame()
	click(t, tt, "Merge feature")
	tt.Frame()
	click(t, tt, "Add the parser")
	tt.Frame()
	head := s.Git("rev-parse", "--short=7", "HEAD")
	if len(asked) != 1 || asked[0] != "ada/engine ada@example.com "+head+" true" {
		t.Fatalf("asked %q", asked)
	}
	if a.picture("ada@example.com", "") == nil {
		t.Error("no picture kept")
	}
	// In a row, the picture is as small as the mark it stands for.
	tt.Frame()
	if r, ok := tt.Find("Ada"); !ok || r.W != 16 || r.H != 16 {
		t.Errorf("the first picture of Ada is %v by %v, want 16 by 16", r.W, r.H)
	}
	// The host alone asked, the answers start over; nobody asked, there
	// is none.
	a.Settings.Avatars = settings.AvatarsHost
	tt.Frame()
	if len(asked) != 2 || !strings.HasSuffix(asked[1], " false") {
		t.Errorf("asked %q", asked)
	}
	a.Settings.Avatars = settings.AvatarsOff
	tt.Frame()
	if len(asked) != 2 || a.picture("ada@example.com", "") != nil {
		t.Errorf("turned off: asked %q", asked)
	}
}

// snapshotLocale shows a picture in the language CATREE_SNAPSHOT_LOCALE
// names, as zh-Hant, for the pictures of a page in that language: what a
// test clicks by its words is then to be named in it.
func snapshotLocale(t *testing.T) {
	if tag := os.Getenv("CATREE_SNAPSHOT_LOCALE"); tag != "" {
		i18n.SetLocaleFunc(func() string { return tag })
		t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
	}
}

// mustFind is where a text shows, which it must.
func mustFind(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q does not show\ntexts: %q", text, tt.Texts())
	}
	return r
}
