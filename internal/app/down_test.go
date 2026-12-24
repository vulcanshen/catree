package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// What follows went down once: each is done again here, and must not.

func TestNoCommandFoundAndTheArrowsThenEnter(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	a.openPalette()
	tt.Frame()
	tt.Type("zzzzqq")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.palette.row != 0 || !a.palette.open {
		t.Errorf("with no command found, row %d, open %v", a.palette.row, a.palette.open)
	}
}

func TestOtherRequestsChosenWhileThoseFoundAloneShow(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	a, tt := open(t, s)
	a.Accounts = &Accounts{
		Pulls: func(forge.Repo, func([]forge.Pull)) ([]forge.Pull, error) {
			return []forge.Pull{{Number: 1, Title: "open one"}}, nil
		},
		Past: func(repo forge.Repo, state string, page int) ([]forge.Pull, bool, error) {
			var p []forge.Pull
			for i := range 5 {
				p = append(p, forge.Pull{Number: 10 + i, Title: fmt.Sprint("fix ", i), State: state})
			}
			return p, false, nil
		},
	}
	a.Load()
	tt.Frame()
	click(t, tt, "PR (1)")
	tt.Frame()
	click(t, tt, locales.ReviewMerged())
	tt.Frame()
	click(t, tt, locales.ReviewOpen())
	tt.Frame()
	// Those merged are five that say "fix", the one open says it not.
	a.pullFind.filter, a.pullFind.query = true, "fix"
	tt.Frame()
	click(t, tt, locales.ReviewMerged())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, "fix 0", "fix 4")
}

func TestAPictureAnsweredOnceThoseThereAreForgotten(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	var queue []func()
	a.Go = func(f func()) { queue = append(queue, f) }
	var file bytes.Buffer
	png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	p := &Pictures{Lookup: func(forge.Repo, string, string, bool) ([]byte, error) { return file.Bytes(), nil }}
	a.Pictures = p
	a.picture("x@y.z", "abc") // asked, and on its way
	p.forget()                // signed in, or out, meanwhile
	for _, f := range queue {
		f()
	}
	if p.got != nil {
		t.Errorf("an answer to what was asked before is kept: %v", p.got)
	}
}

func TestAPartOfAFileWhoseLinesEndInACarriageReturnAlone(t *testing.T) {
	// The diff counts such lines as it counts the others.
	hunks := []editor.DiffHunk{{OldStart: 1, OldEnd: 2, NewStart: 1, NewEnd: 2}}
	all := func(editor.DiffSide, int) bool { return true }
	if got, want := part("a\rb\rc\r", "a\rB\rc\r", hunks, all, true), "a\rB\rc\r"; got != want {
		t.Errorf("with the change: %q, want %q", got, want)
	}
	if got, want := part("a\rb\rc\r", "a\rB\rc\r", hunks, all, false), "a\rb\rc\r"; got != want {
		t.Errorf("without the change: %q, want %q", got, want)
	}
	if got, want := part("a\r\nb\nc", "a\r\nB\nc", hunks, all, true), "a\r\nB\nc"; got != want {
		t.Errorf("with the other endings: %q, want %q", got, want)
	}
}

// The stash asked about is the one deleted, whatever its place among
// them by then.
func TestTheStashAskedAboutIsTheOneDeleted(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("README.md", "# Old\n")
	s.Git("stash", "push", "-q", "-m", "old-one")
	a, tt := open(t, s)
	menu(t, tt, "stash@{0}", locales.MenuStashDrop())
	if !a.dropping.open {
		t.Fatal("deleted without asking")
	}
	s.Write("README.md", "# New\n")
	s.Git("stash", "push", "-q", "-m", "new-one")
	click(t, tt, locales.DeleteAskConfirm())
	tt.Frame()
	if got := s.Git("stash", "list"); !strings.Contains(got, "new-one") || strings.Contains(got, "old-one") {
		t.Errorf("the stashes left: %q", got)
	}
}

// What is written while a commit is made is of the next one, and stays.
func TestAMessageWrittenWhileTheCommitIsMade(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("README.md", "# Changed\n")
	s.Git("add", "-A")
	a, tt := open(t, s)
	var queue []func()
	a.Go = func(f func()) { queue = append(queue, f) }
	a.message = "The first"
	a.commit()
	a.message = "The next, half writ"
	for _, f := range queue {
		f()
	}
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "The first" {
		t.Fatalf("committed %q", got)
	}
	if a.message != "The next, half writ" {
		t.Errorf("the message is %q", a.message)
	}
}

// What a repository not shown is answered leaves the settings changed
// since as they are.
func TestAnAnswerToARepositoryNotShownKeepsTheSettings(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s, tt := shell(t)
	var saved settings.Settings
	s.OnSettings = func(set settings.Settings) { saved = set }
	var waits []func()
	hold := false
	s.Go = func(f func()) { f() }
	s.Post = func(f func()) {
		if hold {
			waits = append(waits, f)
			return
		}
		f()
	}
	s.AI.Ask = func(context.Context, ai.Question, func(string)) (string, error) { return "OK", nil }
	s.Settings.AIServices = []settings.AIService{{ID: "a", Vendor: "local", Model: "m"}}
	if err := s.Open(one.Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tabs, _ := s.Tabs()
	a := tabs[0]
	a.AI.edit = "a"
	hold = true
	a.aiTry()
	hold = false
	// Another repository meanwhile, and another theme.
	if err := s.Open(two.Dir); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	now := s.Settings
	now.Theme = "Dracula"
	s.set(now)
	for _, f := range waits {
		f()
	}
	if saved.Theme != "Dracula" || len(saved.Tabs) != 2 {
		t.Errorf("kept the theme %q and %d repositories open", saved.Theme, len(saved.Tabs))
	}
	if len(saved.AIServices) != 1 || !saved.AIServices[0].Verified {
		t.Errorf("the model that answered: %+v", saved.AIServices)
	}
}

// Shut while its models were read and opened again, the one being set
// reads them again: it does not wait for ever.
func TestTheModelsReadAgainOnceOpenedAgain(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	var waits []func()
	a.Go = func(f func()) { f() }
	post := a.Post
	a.Post = func(f func()) { waits = append(waits, f) }
	a.AI = &AI{Models: func(base, key string) ([]string, error) { return []string{"m"}, nil }}
	a.Settings.AIServices = []settings.AIService{{ID: "a", Vendor: "local"}}
	a.aiEdit("a")
	a.aiRead("a local 0")
	a.aiEdit("a") // shut
	a.aiEdit("a") // and open again
	for _, f := range waits {
		f()
	}
	a.Post = post
	if a.AI.loading {
		t.Error("still reading the models, with nothing being read")
	}
}

// The key kept for one vendor is not sent to the one chosen in its
// place, whichever of forgetting it and reading the models comes first.
func TestTheKeyOfOneVendorIsNotSentToAnother(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	var work []func()
	a.Go = func(f func()) { work = append(work, f) }
	kept := "KEY-OF-THE-FIRST"
	var listed []string
	a.AI = &AI{
		Key:  func(string) string { return kept },
		Save: func(id, key string) error { kept = key; return nil },
		Models: func(base, key string) ([]string, error) {
			listed = append(listed, base+" "+key)
			return []string{"m"}, nil
		},
	}
	first, second := ai.Vendors[0], ai.Vendors[1]
	if first.Local || second.Local {
		t.Fatal("the first two vendors are to be ones with a key")
	}
	a.Settings.AIServices = []settings.AIService{{ID: "x", Vendor: first.ID}}
	one := a.aiService("x")
	h := a.AI
	h.edit, h.has, h.loaded = "x", true, "x "+first.ID+" 0"
	// As the form does it: another vendor chosen, then what is to be read.
	a.aiOf(one, second.ID)
	a.aiLoad(one)
	for range 4 {
		tt.Frame()
		// The last asked first: nothing says which is done first.
		for len(work) > 0 {
			f := work[len(work)-1]
			work = work[:len(work)-1]
			f()
		}
		if !h.loading {
			a.aiLoad(one)
		}
	}
	for _, said := range listed {
		if strings.Contains(said, "KEY-OF-THE-FIRST") {
			t.Errorf("the key of %s went to %s", first.ID, said)
		}
	}
	if kept != "" {
		t.Errorf("the key is still kept: %q", kept)
	}
}

// What is resolved of a file and not saved yet stays when the
// repository is read again, for a branch made elsewhere or anything.
func TestWhatIsResolvedStaysWhenTheRepositoryIsReadAgain(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	a.resolve.typed[0] = "# Half written"
	tt.Frame()
	s.Git("branch", "made-elsewhere")
	a.Refresh()
	for range 4 {
		tt.Frame()
	}
	r := a.resolve
	if r == nil || !r.typing[0] || r.typed[0] != "# Half written" {
		t.Fatalf("after the repository was read again: %+v", r)
	}
	// Gone to another file and back, it is as it was left too.
	a.closeDiff()
	tt.Frame()
	click(t, tt, "README.md")
	tt.Frame()
	if r := a.resolve; r == nil || r.typed[0] != "# Half written" {
		t.Errorf("opened again: %+v", r)
	}
	wantTexts(t, tt, locales.ConflictSave())
}

// A file changed elsewhere since it was opened is not written over with
// what was resolved of it as it was.
func TestWhatIsResolvedIsNotWrittenOverAFileChangedSince(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	a.resolve.typed[0] = "# From here"
	tt.Frame()
	s.Write("README.md", "# By hand, elsewhere\n")
	click(t, tt, locales.ConflictSave())
	tt.Frame()
	if got := read(t, s, "README.md"); got != "# By hand, elsewhere\n" {
		t.Errorf("the file has %q", got)
	}
	wantTexts(t, tt, locales.ConflictMoved())
}

// What is being written under a request stays when another is looked at.
func TestWhatIsWrittenUnderARequestStaysWhenAnotherIsShown(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	v.saying.set("a long comment, half written")
	a.showPull(&forge.Pull{Number: 13})
	tt.Frame()
	a.showPull(&forge.Pull{Number: v.pull.Number})
	tt.Frame()
	if w := a.viewing; w != v || w.saying.text() != "a long comment, half written" {
		t.Errorf("back at it, what was written is %q", w.saying.text())
	}
}

// What is being written on a line goes along when another place is
// asked for: nothing is given up but by the user.
func TestWhatIsWrittenOnALineStaysWhenAnotherIsAskedFor(t *testing.T) {
	a, _, _, _ := underReview(t)
	v := a.viewing
	a.writeOnLine(v, "parser.go", 1, false, 0)
	v.lineIn.set("a long remark")
	a.writeOnLine(v, "other.go", 5, false, 0)
	if v.lineIn.text() != "a long remark" || v.at.path != "other.go" || v.at.line != 5 {
		t.Errorf("after another line was asked for: %q at %+v", v.lineIn.text(), *v.at)
	}
}

// What the user is writing again of their own stays open when a model
// has read the request: only what the model said before goes.
func TestWhatIsWrittenAgainStaysWhenAModelHasRead(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "mine")
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) { return "[]", nil },
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	set := a.repoSet()
	set.ReviewRules = "rule"
	a.setRepo(set)
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	v.base, v.filesOf = v.detail.Head, true
	a.reviewFromAI(v)
	a.Go = hold
	if !v.aiReading {
		t.Fatal("the model is not reading")
	}
	v.at, v.lineIn, v.lineWas = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("mine, written again at length"), "mine"
	for _, f := range held {
		f()
	}
	tt.Frame()
	if v.at == nil || v.at.draft != 1 || v.lineIn.text() != "mine, written again at length" {
		t.Errorf("what was being written again: at %+v, %q", v.at, v.lineIn.text())
	}
}

// What is answered of a request being opened is of that one: given up
// and another begun, the other keeps what the user wrote for it.
func TestWhatIsAnsweredOfARequestGivenUpLeavesTheNext(t *testing.T) {
	s := gittest.WithRemote(t)
	a, tt := open(t, s)
	a.Accounts = &Accounts{Open: func(r forge.Repo, n forge.NewPull) (*forge.Pull, error) {
		return &forge.Pull{Number: 1, Branch: n.Branch, Base: n.Base}, nil
	}}
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) {
			return "Title of the first\n\nbody of the first", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	a.askPull("topic/remote-only", false)
	a.writePull()
	a.drafting.open = false // given up
	a.askPull("another", true)
	a.drafting.title = "my own title"
	a.drafting.body.set("my own long description")
	for _, f := range held {
		f()
	}
	held = nil
	tt.Frame()
	if d := a.drafting; d.title != "my own title" || d.body.text() != "my own long description" {
		t.Errorf("the next has the title %q and says %q", d.title, d.body.text())
	}

	// So with one asked of the host, and answered once another is begun.
	a.drafting.open = false
	a.askPull("topic/remote-only", false)
	a.submitPull()
	a.drafting.open = false
	a.askPull("another", true)
	a.drafting.body.set("my own long description")
	a.Go = hold
	for _, f := range held {
		f()
	}
	tt.Frame()
	if d := a.drafting; !d.open || !d.push || d.body.text() != "my own long description" {
		t.Errorf("the next: open %v, to push %v, says %q", d.open, d.push, d.body.text())
	}
}

// What is written in a dialog stays there while something else is under
// way: said then, it would be closed with nothing done.
func TestAMessageWrittenAgainWhileSomethingIsUnderWay(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	was := s.Git("log", "-1", "--format=%s")
	a.rewording = reword{open: true, message: "Written at length", head: s.Git("rev-parse", "HEAD")}
	a.busy = true
	a.submitReword()
	tt.Frame()
	if !a.rewording.open || a.rewording.message != "Written at length" {
		t.Errorf("the dialog: %+v", a.rewording)
	}
	a.busy = false
	a.submitReword()
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got == was {
		t.Errorf("said again once nothing is under way, the message is still %q", got)
	}
}

// A link that changed has no parts to stage or throw away: what would
// be written is the file it points to.
func TestNoPartsOfALinkThatChanged(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("a.txt", "a\n")
	s.Write("b.txt", "b\n")
	if err := os.Symlink("a.txt", filepath.Join(s.Dir, "l")); err != nil {
		t.Skip("no links here:", err)
	}
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "A link")
	os.Remove(filepath.Join(s.Dir, "l"))
	os.Symlink("b.txt", filepath.Join(s.Dir, "l"))
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "l")
	tt.Frame()
	if a.diff == nil || a.diff.HunkActions {
		t.Errorf("the diff of the link: %+v", a.diff)
	}
}

// A directory added to the repository is taken away once the user said
// so: files git ignores go with it, and nothing brings them back.
func TestTakingAWorktreeAwayAsksFirst(t *testing.T) {
	s := gittest.Sample(t)
	side := filepath.Join(t.TempDir(), "side")
	s.Git("worktree", "add", "-q", "-b", "side", side)
	a, tt := open(t, s)
	path := ""
	for _, w := range a.trees {
		if !w.Main {
			path = w.Path
		}
	}
	if path == "" {
		t.Fatalf("the directories: %+v", a.trees)
	}
	a.askRemoveWorktree(path)
	tt.Frame()
	if _, err := os.Stat(side); err != nil {
		t.Fatal("taken away without asking")
	}
	wantTexts(t, tt, locales.WorktreeRemoveAskTitle())
	click(t, tt, locales.WorktreeRemoveAskConfirm())
	tt.Frame()
	if _, err := os.Stat(side); err == nil {
		t.Error("still there once said so")
	}
}

// So when another file of the changes is looked at, and when what a
// model was asked of it answers meanwhile.
func TestWhatIsResolvedStaysWhenAnotherFileIsLookedAt(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	var held []func()
	hold := a.Go
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) {
			return "<why>Both.</why>\n<lines>\n# Both\n</lines>", nil
		},
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	r := a.resolve
	r.typed[0] = "# Half written"
	tt.Frame()
	a.Go = func(f func()) { held = append(held, f) }
	click(t, tt, locales.AiConflict())
	a.Go = hold
	if !r.ai[0].asking {
		t.Fatalf("the model is not asked: %+v", r.ai[0])
	}
	var entry git.StatusEntry
	for _, e := range a.status {
		if e.Path == "README.md" {
			entry = e
		}
	}
	a.openChangeDiff(entry, false)
	tt.Frame()
	for _, f := range held {
		f()
	}
	tt.Frame()
	a.openConflict(entry)
	tt.Frame()
	if now := a.resolve; now == nil || now.typed[0] != "# Half written" {
		t.Fatalf("opened again: %+v", now)
	}
	if a.resolve.ai[0].asking {
		t.Error("the model is asked still, for ever")
	}
}

// Written and not staged, a file resolved otherwise since is written
// again: what is there is what the app wrote, not another's.
func TestAConflictWrittenAndNotStagedIsResolvedOtherwise(t *testing.T) {
	s, _ := clashing(t)
	a, tt := open(t, s)
	menu(t, tt, "clash", locales.MenuMerge("clash", "main"))
	click(t, tt, "README.md")
	click(t, tt, locales.ConflictType())
	a.resolve.typed[0] = "# The first way"
	tt.Frame()
	lock := filepath.Join(s.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	click(t, tt, locales.ConflictSave())
	os.Remove(lock)
	r := a.resolve
	if r == nil || r.err == "" {
		t.Fatalf("saved with the index held: %+v", r)
	}
	r.typed[0] = "# The second way"
	tt.Frame()
	click(t, tt, locales.ConflictSave())
	tt.Frame()
	if got := s.Git("show", ":README.md"); got != "# The second way" {
		t.Errorf("staged %q; said %q", got, r.err)
	}
}

// What the user writes in the place of what a model said stays when the
// model has read again, as something of their own; and a change
// suggested for a line stays on that line.
func TestWhatIsWrittenOverWhatAModelSaidStays(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "the model's")
	v.drafts[0].ai = true
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) { return "[]", nil },
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	set := a.repoSet()
	set.ReviewRules = "rule"
	a.setRepo(set)
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	v.base, v.filesOf = v.detail.Head, true
	a.reviewFromAI(v)
	a.Go = hold
	v.at, v.lineIn, v.lineWas = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("mine now, at length"), "the model's"
	for _, f := range held {
		f()
	}
	tt.Frame()
	if v.at == nil || v.at.draft != 0 || v.lineIn.text() != "mine now, at length" {
		t.Errorf("what was written over it: at %+v, %q", v.at, v.lineIn.text())
	}

	v.at = nil
	a.writeOnLine(v, "parser.go", 1, false, 0)
	v.lineIn.set("```suggestion\nthe first line\n```")
	a.writeOnLine(v, "parser.go", 3, false, 0)
	if v.at.line != 1 {
		t.Errorf("the change suggested for a line went to line %d", v.at.line)
	}
}

func TestTheLinesCountedAsTheDiffCountsThem(t *testing.T) {
	for text, want := range map[string]int{"": 0, "a\nb": 2, "a\nb\n": 2, "a\rb\rc\r": 3, "a\r\nb": 2} {
		if got := lineCount(text); got != want {
			t.Errorf("%q has %d lines, want %d", text, got, want)
		}
	}
}

// While a model writes the message of a commit, nothing is written
// there by hand: it would be written over as more of it came, and gone
// when the model was stopped.
func TestNothingIsWrittenWhereAModelWrites(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("NOTES.txt", "one\n")
	s.Git("add", "NOTES.txt")
	a, tt := open(t, s)
	a.AI = &AI{
		Key: func(string) string { return "k" },
		Ask: func(context.Context, ai.Question, func(string)) (string, error) { return "feat: notes", nil },
	}
	a.Settings.AIVendor, a.Settings.AIModel = "gemini", "flash"
	click(t, tt, locales.WipTitle())
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	click(t, tt, locales.AiWrite())
	a.Go = hold
	if !a.aiWriting {
		t.Fatal("the model is not asked")
	}
	tt.Click(locales.CommitMessage())
	tt.Frame()
	tt.Type("mine")
	tt.Frame()
	if a.message != "" {
		t.Errorf("written while the model writes: %q", a.message)
	}
	for _, f := range held {
		f()
	}
	tt.Frame()
	if a.message != "feat: notes" {
		t.Errorf("the message is %q", a.message)
	}
}

// The commits asked to be made again, or the last one to be said
// otherwise, are those of when it was asked: with a commit made elsewhere
// since, nothing is done, and that commit stays.
func TestCommitsAreNotMadeAgainOverOneMadeSince(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	a, tt := open(t, s)
	choose(t, tt, "One", locales.MenuRework())
	a.reworking.rows[0].action = git.Drop
	tt.Frame()
	s.Commit("Made elsewhere", "three.txt", "3\n")
	click(t, tt, locales.ReworkStart())
	tt.Frame()
	if log := s.Git("log", "--format=%s", "-3"); !strings.Contains(log, "Made elsewhere") || !strings.Contains(log, "Two") {
		t.Errorf("after the rework the branch has:\n%s", log)
	}
	if !tt.HasText(locales.BranchMoved()) {
		t.Errorf("nothing says why: %q", a.notice)
	}

	a.reworking.open = false
	a.Load()
	tt.Frame()
	menu(t, tt, "Made elsewhere", locales.MenuReword())
	if !a.rewording.open {
		t.Fatal("the last commit is not said otherwise")
	}
	s.Commit("Another since", "four.txt", "4\n")
	tt.Type(", said otherwise")
	tt.Frame()
	click(t, tt, locales.RewordSave())
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "Another since" {
		t.Errorf("the last commit is %q", got)
	}
}

// So with the name of a branch, of a tag, and of what is put away.
func TestANameWrittenWhileSomethingIsUnderWay(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	a.askNewBranch(a.head)
	a.dialog.name = "topic"
	a.stashing = stashing{open: true, name: "half done"}
	a.busy = true
	a.submitBranch()
	a.submitStash()
	tt.Frame()
	if !a.dialog.open || a.dialog.name != "topic" || !a.stashing.open || a.stashing.name != "half done" {
		t.Errorf("the dialogs: %+v, %+v", a.dialog, a.stashing)
	}
	a.busy = false
	a.submitBranch()
	tt.Frame()
	if got := s.Git("branch", "--list", "topic"); got == "" {
		t.Error("said again once nothing is under way, there is no branch")
	}
}

// A change suggested is made once, and the one asked about: not again
// where the request could not be read after, and not another when what
// is written on the lines was read anew while it was asked.
func TestAChangeSuggestedIsMadeOnce(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	v.lines = []forge.LineComment{{Thread: "7", Path: "parser.go", Line: 1, Author: "bob", Body: "x",
		Suggestions: []forge.Suggestion{{From: 1, To: 1, Lines: []string{"better"}, Able: true}}}}
	made := 0
	a.Accounts.Apply = func(forge.Repo, *forge.PullDetail, string, forge.Suggestion, string) error { made++; return nil }
	a.Accounts.LineComments = func(forge.Repo, int) ([]forge.LineComment, error) { return nil, errors.New("no answer") }
	a.apply(v, 0, 0)
	tt.Frame()
	if made != 1 || !v.lines[0].Suggestions[0].Applied {
		t.Errorf("made %d times, and offered still: %+v", made, v.lines[0].Suggestions[0])
	}

	v.applyAt = "0/0"
	v.told([]forge.LineComment{{Thread: "9", Path: "parser.go", Line: 2}, v.lines[0]})
	if v.applyAt != "" {
		t.Errorf("asked still, of another now: %q", v.applyAt)
	}
}

// Written again on other lines, what is kept is of those lines.
func TestWhatIsKeptIsOfTheLinesItIsWrittenAgainOn(t *testing.T) {
	a, _, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "on one line")
	v.at, v.lineIn = &lineAt{path: v.drafts[0].path, line: 3, from: 2, draft: 1}, newWriter("on two lines")
	a.keepOnLine(v)
	if k := v.drafts[0]; k.line != 3 || k.from != 2 || k.at.Line != 3 || k.at.From != 2 {
		t.Errorf("kept on %d-%d, sent to %+v", k.from, k.line, k.at)
	}
}

// So does a request while it is merged, changed, written under, or read
// by a model: come back to, it is the one under way, not another that
// could be asked the same again.
func TestARequestWithSomethingUnderWayStaysWhenAnotherIsShown(t *testing.T) {
	for what, set := range map[string]func(v *viewing){
		"merged":        func(v *viewing) { v.merging = true },
		"changed":       func(v *viewing) { v.changing = true },
		"written under": func(v *viewing) { v.sending = forge.SayComment },
		"read":          func(v *viewing) { v.aiReading = true },
	} {
		a, tt, _, _ := underReview(t)
		v := a.viewing
		set(v)
		a.showPull(&forge.Pull{Number: 13})
		tt.Frame()
		a.showPull(&forge.Pull{Number: v.pull.Number})
		tt.Frame()
		if a.viewing != v {
			t.Errorf("being %s, it is another on coming back", what)
		}
	}
}

// What is done with a remote can be given up from beside what says it is
// under way, and given up it is not said to have failed.
func TestWhatIsDoneWithARemoteIsGivenUp(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	if tt.HasText(locales.SyncStop()) {
		t.Fatal("offered with nothing under way")
	}
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	a.working = locales.Pushing()
	a.operate("", "", "", func() error { return git.ErrStopped })
	tt.Frame()
	click(t, tt, locales.SyncStop())
	a.Go = hold
	if !a.stopping {
		t.Error("not asked to stop")
	}
	wantTip(t, tt, locales.SyncStop(), "")
	for _, f := range held {
		f()
	}
	tt.Frame()
	if a.notice != "" || a.stopping || a.busy || tt.HasText(locales.SyncStop()) {
		t.Errorf("given up: notice %q, stopping %v, busy %v", a.notice, a.stopping, a.busy)
	}
	a.fetchFailed = false
	a.fetchEnded(git.ErrStopped)
	if a.fetchFailed {
		t.Error("a fetch given up is said to have failed")
	}
}

// The app started again while it runs is the one that runs, shown what
// the other was started with: the repositories named, from the
// directory it was started in, each in a tab, one that is open already
// shown and not opened twice.
func TestWhatTheAppIsStartedAgainWith(t *testing.T) {
	one, two := gittest.Sample(t), gittest.Sample(t)
	s := NewShell()
	if err := s.Open(one.Dir); err != nil {
		t.Fatal(err)
	}
	s.OpenFrom([]string{filepath.Base(two.Dir), "not-there"}, filepath.Dir(two.Dir))
	if len(s.tabs) != 2 || filepath.Base(s.tabs[s.active].repo.Dir) != filepath.Base(two.Dir) {
		t.Fatalf("%d tabs, the one shown is %d", len(s.tabs), s.active)
	}
	s.OpenFrom([]string{one.Dir}, "/")
	if len(s.tabs) != 2 || filepath.Base(s.tabs[s.active].repo.Dir) != filepath.Base(one.Dir) {
		t.Errorf("%d tabs, the one shown is %d", len(s.tabs), s.active)
	}
}

// What is under way with a remote is said in a note over the window,
// under the toolbar and in its middle, with the way to give it up: not
// among the buttons of the toolbar, which it moved. Done, it goes.
func TestWhatIsUnderWayIsSaidOverTheWindow(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	settle := func() {
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	settle()
	fetch, _ := tt.Find(locales.FetchButton())
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	a.working, a.progress = locales.Pushing(), "Writing objects:  45% (9/20)"
	a.operate("", "", "", func() error { return nil })
	a.Go = hold
	settle()
	said, ok := tt.Find(locales.Pushing())
	stop, there := tt.Find(locales.SyncStop())
	if !ok || !there || !tt.HasText("Writing objects:  45% (9/20)") {
		t.Fatalf("not said: %q", tt.Texts())
	}
	if said.Y < fetch.Y+fetch.H || stop.Y < fetch.Y+fetch.H {
		t.Errorf("it is at %v and the way to stop at %v, among the buttons, which end at %.0f", said, stop, fetch.Y+fetch.H)
	}
	if mid := (said.X + stop.X + stop.W) / 2; mid < 600 || mid > 800 {
		t.Errorf("it is about %.0f across a window 1400 wide", mid)
	}
	for _, f := range held {
		f()
	}
	settle()
	if tt.HasText(locales.Pushing()) || tt.HasText(locales.SyncStop()) {
		t.Errorf("done, it is said still: %q", tt.Texts())
	}
}

// Asked to stop before git has begun with the remote, what is under way
// does not begin with it; and what is done next is not held by that.
func TestGivenUpBeforeItBegan(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", s.Dir)
	a, tt := open(t, s)
	var held []func()
	hold := a.Go
	a.Go = func(f func()) { held = append(held, f) }
	a.working = locales.Fetching()
	var got error
	a.operate("", "", "", func() error { got = a.repo.Fetch(); return got })
	tt.Frame()
	click(t, tt, locales.SyncStop())
	a.Go = hold
	for _, f := range held {
		f()
	}
	tt.Frame()
	if !errors.Is(got, git.ErrStopped) {
		t.Errorf("it went on: %v", got)
	}
	if a.notice != "" {
		t.Errorf("it says %q", a.notice)
	}
	if err := a.repo.Fetch(); err != nil {
		t.Errorf("the next is held: %v", err)
	}
}

// A fetch is no step: there is nothing of it to undo. What it brought,
// the tags, is known to the steps all the same, ended well or not, and
// what was done before it is undone over them.
func TestAFetchIsNoStepAndWhatWasDoneBeforeIsUndone(t *testing.T) {
	for name, failed := range map[string]error{"ended well": nil, "failed for a remote": errors.New("could not fetch other"), "given up": git.ErrStopped} {
		t.Run(name, func(t *testing.T) {
			s := gittest.Sample(t)
			a, _ := open(t, s)
			was := s.Git("rev-parse", "HEAD")
			a.record("commit", "Mine", func() error {
				s.Commit("Mine", "mine.txt", "mine\n")
				return nil
			})
			a.record("fetch", "", func() error {
				s.Git("tag", "brought")
				return failed
			})
			if last := a.ops.Last(); last == nil || last.Kind != "commit" {
				t.Fatalf("the last step is %+v", last)
			}
			if err := a.ops.Undo(); err != nil {
				t.Fatalf("what was done before is not undone: %v", err)
			}
			if got := s.Git("rev-parse", "HEAD"); got != was {
				t.Errorf("undone, HEAD is %s, not %s", got, was)
			}
			if got := s.Git("tag", "--list", "brought"); got != "brought" {
				t.Errorf("what was brought is gone: %q", got)
			}
			if err := a.ops.Redo(); err != nil {
				t.Errorf("nor done again: %v", err)
			}
		})
	}
}

// What was given up after it brought something, a pull as a fetch, is no
// step either.
func TestWhatWasGivenUpIsNoStepOfWhatItBrought(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	a.record("pull", "", func() error {
		s.Git("tag", "brought")
		return git.ErrStopped
	})
	if last := a.ops.Last(); last != nil {
		t.Errorf("a step of it: %+v", last)
	}
}

// Refused for a commit made since, what was written of the commits stays
// in its dialog, to be read and taken from: closed first, it was lost.
func TestWhatWasWrittenOfCommitsStaysWhenRefused(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("One", "one.txt", "1\n")
	s.Commit("Two", "two.txt", "2\n")
	a, tt := open(t, s)
	choose(t, tt, "One", locales.MenuRework())
	a.reworking.rows[0].action = git.Drop
	tt.Frame()
	s.Commit("Made elsewhere", "three.txt", "3\n")
	click(t, tt, locales.ReworkStart())
	tt.Frame()
	if !a.reworking.open || !tt.HasText(locales.BranchMoved()) {
		t.Errorf("open %v, said %v", a.reworking.open, tt.HasText(locales.BranchMoved()))
	}
	a.reworking.open = false
	a.Load()
	tt.Frame()
	menu(t, tt, "Made elsewhere", locales.MenuReword())
	s.Commit("Another since", "four.txt", "4\n")
	tt.Type(", said otherwise")
	tt.Frame()
	click(t, tt, locales.RewordSave())
	tt.Frame()
	if !a.rewording.open || !strings.Contains(a.rewording.message, "said otherwise") || !tt.HasText(locales.BranchMoved()) {
		t.Errorf("open %v with %q", a.rewording.open, a.rewording.message)
	}
}

// What the host refused of a request, and what a model said of it, stay
// with it while others are looked at.
func TestWhatWasSaidOfARequestStaysWithIt(t *testing.T) {
	a, _ := open(t, gittest.Sample(t))
	one := &viewing{pull: forge.Pull{Number: 1}, said: "refused"}
	two := &viewing{pull: forge.Pull{Number: 2}, aiErr: "no answer"}
	a.view(one)
	a.view(two)
	a.view(&viewing{pull: forge.Pull{Number: 3}})
	a.view(&viewing{pull: forge.Pull{Number: 4}})
	if a.kept[1] != one || a.kept[2] != two {
		t.Errorf("kept %v", a.kept)
	}
}

// The sidebar is shut from one button, whatever shows beside it, and
// shut, what it was searched for no longer takes Escape.
func TestOneButtonShutsTheSidebar(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	a.sideways = true
	tt.Frame()
	a.choose(0)
	tt.Frame()
	if len(a.status) == 0 {
		t.Skip("nothing changed")
	}
	a.openChangeDiff(a.status[0], false)
	tt.Frame()
	tt.Frame()
	n := 0
	for _, text := range tt.Texts() {
		if text == locales.SidebarHide() {
			n++
		}
	}
	if a.open == nil || n != 1 {
		t.Errorf("a file open: %v, with %d buttons", a.open != nil, n)
	}
	a.sideFindOpen()
	a.sideShut = true
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.open != nil {
		t.Error("Escape did not close the file")
	}
}

// What a fetch that failed is made a step of is what it brought, not a
// commit made meanwhile elsewhere: undone, the fetch would take it off
// its branch.
func TestAFetchThatFailedIsNoStepOfWhatWasDoneMeanwhile(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	before := a.ops.Last()
	a.record("fetch", "", func() error {
		s.Git("tag", "brought")
		s.Commit("Made meanwhile", "mine.txt", "mine\n")
		return errors.New("could not fetch other")
	})
	if a.ops.Last() != before {
		t.Errorf("a step holds the commit made meanwhile: %+v", a.ops.Last())
	}
}

// A fetch is no step of a commit made meanwhile elsewhere, ended well or
// not: undone, it would take that commit off its branch.
func TestAFetchIsNoStepOfWhatWasDoneMeanwhile(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	before := a.ops.Last()
	a.record("fetch", "", func() error {
		s.Git("tag", "brought")
		s.Commit("Made meanwhile", "mine.txt", "mine\n")
		return nil
	})
	if a.ops.Last() != before {
		t.Errorf("a step holds the commit made meanwhile: %+v", a.ops.Last())
	}
}

// A fetch is no step where any branch moved meanwhile, not the one
// checked out alone: a commit made on another, as in a work tree beside,
// would be taken off it by the undo.
func TestAFetchIsNoStepOfABranchMovedBeside(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	before := a.ops.Last()
	a.record("fetch", "", func() error {
		s.Git("tag", "brought")
		s.Git("branch", "-f", "feature", "HEAD")
		return nil
	})
	if a.ops.Last() != before {
		t.Errorf("a step holds the branch moved beside: %+v", a.ops.Last())
	}
}

// What is written in the field is never taken out of it for being what
// was offered of a commit before: written after the box was unticked, a
// message that begins as the old one did is kept key after key.
func TestWhatIsWrittenIsNotTakenForWhatWasOffered(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	a.choose(0)
	tt.Frame()
	a.message = ""
	a.amend = true
	tt.Frame()
	tt.Frame()
	offered := strings.TrimSpace(a.message)
	if offered == "" {
		t.Fatal("no message offered")
	}
	a.message = "x"
	tt.Frame()
	a.amend = false
	tt.Frame()
	for _, written := range []string{offered, offered + " and more"} {
		a.message = written
		tt.Frame()
		tt.Frame()
		if a.message != written {
			t.Fatalf("written %q, the field has %q", written, a.message)
		}
	}
	// Nor as a merge begins.
	a.setDoing(git.Progress{Kind: "merge", Message: "Merge it"})
	if a.message != offered+" and more" {
		t.Errorf("as a merge begins the field has %q", a.message)
	}
}

// An amend is git's: it amends the commit that is the last one as it is
// made, whatever was the last one as the box was ticked, with what the
// field says.
func TestAnAmendAmendsTheLastCommitThereIs(t *testing.T) {
	s := dirty(t)
	a, tt := open(t, s)
	a.choose(0)
	tt.Frame()
	a.message = ""
	a.amend = true
	tt.Frame()
	tt.Frame()
	s.Commit("Made elsewhere", "since.txt", "1\n")
	a.message = "Said of it"
	a.commit()
	tt.Frame()
	if got := s.Git("log", "-1", "--format=%s"); got != "Said of it" || a.commitErr != "" {
		t.Errorf("the last commit is %q, saying %q", got, a.commitErr)
	}
	if got := s.Git("log", "-1", "--format=%s", "HEAD~1"); got == "Made elsewhere" {
		t.Error("a commit was made over it instead")
	}
}

// With a remote set to bring branches, as a mirror is, a fetch moves the
// branches as a pull does: it is a step then, undone and done again.
func TestAFetchThatBringsBranchesIsAStep(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("config", "remote.origin.url", "elsewhere")
	s.Git("config", "remote.origin.fetch", "+refs/heads/*:refs/heads/*")
	a, _ := open(t, s)
	was := s.Git("rev-parse", "feature")
	a.record("fetch", "", func() error {
		s.Git("branch", "-f", "feature", "HEAD")
		return nil
	})
	if last := a.ops.Last(); last == nil || last.Kind != "fetch" {
		t.Fatalf("the last step is %+v", last)
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "feature"); got != was {
		t.Errorf("undone, the branch is at %s, not %s", got, was)
	}
	if err := a.ops.Redo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "feature"); got != s.Git("rev-parse", "HEAD") {
		t.Errorf("done again, the branch is at %s", got)
	}
}

// A disk that is full is said in words of the app's, not the system's.
func TestADiskThatIsFullIsSaidSo(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	err := fmt.Errorf("discard: %w", &os.PathError{Op: "write", Path: "README.md", Err: syscall.ENOSPC})
	if got := a.saying(applog.Git, err); got != locales.DiskFull() {
		t.Errorf("it says %q", got)
	}
	if got := a.saying(applog.Git, errors.New("another")); got != "another" {
		t.Errorf("of another it says %q", got)
	}
}

// A pull is a step of the branch it pulled, and of nothing else: the
// tags it brought stay as it is undone, as those of a fetch do, and what
// was done before it is undone over them.
func TestAPullUndoneLeavesTheTagsItBrought(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	branch := current(s)
	first := s.Git("rev-parse", "HEAD")
	a.record("commit", "Mine", func() error {
		s.Commit("Mine", "mine.txt", "mine\n")
		return nil
	})
	was := s.Git("rev-parse", "HEAD")
	a.record("pull", branch, func() error {
		s.Git("tag", "brought")
		s.Commit("Theirs", "theirs.txt", "theirs\n")
		return nil
	})
	if last := a.ops.Last(); last == nil || last.Kind != "pull" {
		t.Fatalf("the last step is %+v", last)
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != was {
		t.Errorf("undone, the branch is at %s, not %s", got, was)
	}
	if got := s.Git("tag", "--list", "brought"); got != "brought" {
		t.Error("the tag it brought is gone")
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatalf("what was done before it is not undone: %v", err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != first {
		t.Errorf("undone again, the branch is at %s, not %s", got, first)
	}
}

// Nor is it a step of what was done elsewhere while it waited on the
// remote: a branch moved in a terminal meanwhile stays where it was put.
func TestAPullUndoneLeavesWhatWasDoneElsewhereMeanwhile(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	branch := current(s)
	was := s.Git("rev-parse", "HEAD")
	a.record("pull", branch, func() error {
		s.Git("branch", "-f", "feature", "HEAD")
		s.Commit("Theirs", "theirs.txt", "theirs\n")
		return nil
	})
	moved := s.Git("rev-parse", "feature")
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("rev-parse", "HEAD"); got != was {
		t.Errorf("undone, the branch is at %s, not %s", got, was)
	}
	if got := s.Git("rev-parse", "feature"); got != moved {
		t.Errorf("the branch moved elsewhere went back to %s", got)
	}
}

// A pull that moved nothing, stopped at conflicts or asking how to bring
// two sides together, is no step for the tags it brought.
func TestAPullThatMovedNothingIsNoStep(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	a.record("pull", current(s), func() error {
		s.Git("tag", "brought")
		return nil
	})
	if last := a.ops.Last(); last != nil {
		t.Errorf("a step of it: %+v", last)
	}
}

// A step is of what its operation moved, the branch checked out or the
// branch or tag it names, and of nothing else: what was done elsewhere
// while it ran, a branch moved, a tag made, is not undone with it.
func TestAStepIsOfWhatItsOperationMovedAlone(t *testing.T) {
	for name, of := range map[string]struct {
		kind, label string
		do          func(s *gittest.Repo)
		undone      func(s *gittest.Repo, was string) bool
	}{
		"commit": {"commit", "Mine", func(s *gittest.Repo) { s.Commit("Mine", "mine.txt", "mine\n") },
			func(s *gittest.Repo, was string) bool { return s.Git("rev-parse", "HEAD") == was }},
		"reset": {"reset mixed", "v1", func(s *gittest.Repo) { s.Git("reset", "-q", "v1") },
			func(s *gittest.Repo, was string) bool { return s.Git("rev-parse", "HEAD") == was }},
		"merge": {"merge", "ahead", func(s *gittest.Repo) { s.Git("merge", "-q", "--no-edit", "ahead") },
			func(s *gittest.Repo, was string) bool { return s.Git("rev-parse", "HEAD") == was }},
		"checkout": {"checkout", "other", func(s *gittest.Repo) { s.Git("checkout", "-q", "other") },
			func(s *gittest.Repo, was string) bool { return current(s) != "other" }},
		"create branch": {"create branch", "made", func(s *gittest.Repo) { s.Git("branch", "made") },
			func(s *gittest.Repo, was string) bool { return s.Git("branch", "--list", "made") == "" }},
		"delete branch": {"delete branch", "other", func(s *gittest.Repo) { s.Git("branch", "-D", "other") },
			func(s *gittest.Repo, was string) bool { return s.Git("branch", "--list", "other") != "" }},
		"rename branch": {"rename branch", "other → another", func(s *gittest.Repo) { s.Git("branch", "-m", "other", "another") },
			func(s *gittest.Repo, was string) bool {
				return s.Git("branch", "--list", "other") != "" && s.Git("branch", "--list", "another") == ""
			}},
		"create tag": {"create tag", "made", func(s *gittest.Repo) { s.Git("tag", "made") },
			func(s *gittest.Repo, was string) bool { return s.Git("tag", "--list", "made") == "" }},
		"delete tag": {"delete tag", "v1", func(s *gittest.Repo) { s.Git("tag", "-d", "v1") },
			func(s *gittest.Repo, was string) bool { return s.Git("tag", "--list", "v1") == "v1" }},
	} {
		t.Run(name, func(t *testing.T) {
			s := gittest.Sample(t)
			s.Git("branch", "other", "v1")
			s.Git("branch", "aside", "v1")
			on := current(s)
			s.Git("checkout", "-q", "-b", "ahead")
			s.Commit("Ahead", "ahead.txt", "a\n")
			s.Git("checkout", "-q", on)
			a, _ := open(t, s)
			was := s.Git("rev-parse", "HEAD")
			a.record(of.kind, of.label, func() error {
				of.do(s)
				// Elsewhere, as in a terminal, while it runs.
				s.Git("branch", "-f", "aside", was)
				s.Git("tag", "elsewhere", was)
				return nil
			})
			if last := a.ops.Last(); last == nil || last.Kind != of.kind {
				t.Fatalf("the last step is %+v", last)
			}
			if err := a.ops.Undo(); err != nil {
				t.Fatal(err)
			}
			if !of.undone(s, was) {
				t.Error("it is not undone")
			}
			if got := s.Git("rev-parse", "aside"); got != was {
				t.Errorf("the branch moved elsewhere went back to %s", got)
			}
			if got := s.Git("tag", "--list", "elsewhere"); got != "elsewhere" {
				t.Error("the tag made elsewhere is gone")
			}
			if err := a.ops.Redo(); err != nil {
				t.Errorf("done again: %v", err)
			}
		})
	}
}

// A fetch that brought nothing to the branches a remote is set to write
// is no step of a commit made elsewhere meanwhile.
func TestAFetchIsAStepOfTheBranchesItWritesAlone(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("config", "remote.origin.url", "elsewhere")
	s.Git("config", "remote.origin.fetch", "+refs/pull/*/head:refs/heads/pr/*")
	a, _ := open(t, s)
	a.record("fetch", "", func() error {
		s.Commit("Made meanwhile", "mine.txt", "mine\n")
		return nil
	})
	if last := a.ops.Last(); last != nil {
		t.Fatalf("a step of the commit made meanwhile: %+v", last)
	}
	made := s.Git("rev-parse", "HEAD")
	a.record("fetch", "", func() error {
		s.Git("branch", "pr/7", "v1")
		s.Commit("And another", "more.txt", "more\n")
		return nil
	})
	if last := a.ops.Last(); last == nil || last.Kind != "fetch" {
		t.Fatalf("the last step is %+v", last)
	}
	if err := a.ops.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := s.Git("branch", "--list", "pr/7"); got != "" {
		t.Error("the branch it brought is there still")
	}
	if got := s.Git("rev-parse", "HEAD~1"); got != made {
		t.Error("the commit made meanwhile was taken back")
	}
}

// An upstream set elsewhere while a pull waited is not the pull's: one
// that moved nothing is no step for it.
func TestWhatWasSetElsewhereIsNotOfTheStep(t *testing.T) {
	s := gittest.Sample(t)
	a, _ := open(t, s)
	a.record("pull", current(s), func() error {
		s.Git("config", "branch.feature.remote", "origin")
		s.Git("config", "branch.feature.merge", "refs/heads/feature")
		return nil
	})
	if last := a.ops.Last(); last != nil {
		t.Errorf("a step of it: %+v", last)
	}
}
