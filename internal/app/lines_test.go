package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// What GitLab took of what was kept, before it refused one, is kept no
// more: sent again with the others, it would be written twice.
func TestWhatWasSentOfWhatWasKeptIsKeptNoMore(t *testing.T) {
	a, _ := open(t, gittest.Sample(t))
	var asked [][]forge.Draft
	a.Accounts = &Accounts{Review: func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
		asked = append(asked, drafts)
		return &forge.ErrSentSome{Sent: 1, Err: &forge.ErrNotAllowed{Why: "Nope"}}
	}}
	v := &viewing{detail: &forge.PullDetail{}, drafts: []lineDraft{{body: "One"}, {body: "Two"}, {body: "Three"}}}
	a.submitReview(v)
	if len(v.drafts) != 2 || v.drafts[0].body != "Two" || v.drafts[1].body != "Three" || v.said != locales.ForgeRefused(a.forge.Host, "Nope") || v.submitting {
		t.Fatalf("kept %+v, said %q", v.drafts, v.said)
	}
	a.submitReview(v)
	if len(asked) != 2 || len(asked[1]) != 2 || asked[1][0].Body != "Two" || len(v.drafts) != 1 {
		t.Errorf("sent again: %+v, kept %+v", asked, v.drafts)
	}
}

// The pointer itself, on the lines of the diff: where they are is that of
// a window of 1400 by 860, as open makes.
func TestDragOverTheLinesOfADiff(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Add a list", "list.txt", "1\n2\n3\n4\n5\n6\n")
	s.Write("list.txt", "1\ntwo\nthree\nfour\n5\n6\n")
	a, tt := open(t, s)
	click(t, tt, locales.WipTitle())
	click(t, tt, "list.txt")
	tt.Frame()

	// From the second line of the new side to the third.
	tt.Press(760, 193)
	tt.Frame()
	if r, ok := a.diff.SelectedLines(); !ok || r != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}) {
		t.Fatalf("the press chose %+v, %v", r, ok)
	}
	tt.Move(770, 212)
	tt.Frame()
	tt.Move(770, 213)
	tt.Frame()
	tt.Release(770, 213)
	tt.Frame()
	if r, ok := a.diff.SelectedLines(); !ok || r != (editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 2}) {
		t.Fatalf("the drag chose %+v, %v", r, ok)
	}
	wantTexts(t, tt, locales.LinesSelected(2))
	click(t, tt, locales.LinesStage())
	if got := s.Git("show", ":list.txt"); got != "1\n2\n3\n4\ntwo\nthree\n5\n6" {
		t.Errorf("the index has %q", got)
	}
}

// What was written on the lines of a request and kept to be sent stays
// kept when the request is read anew, other commits pushed to it since.
func TestWhatIsKeptForAReviewStaysAsTheRequestIsReadAnew(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	head := s.Git("rev-parse", "feature")
	a.Accounts = &Accounts{Detail: func(repo forge.Repo, number int) (*forge.PullDetail, error) {
		pull := forge.Pull{Number: number, Title: "Parse it all", Branch: "feature", Base: "main"}
		return &forge.PullDetail{Pull: pull, State: "open", Head: head}, nil
	}}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	v := a.viewing
	if v == nil || v.detail == nil || v.detail.Head != head {
		t.Fatalf("viewing %+v", v)
	}
	v.drafts = []lineDraft{{path: "parser.go", line: 1, at: forge.Place{Path: "parser.go", Line: 1}, body: "Kept for later."}}
	v.unfolded = map[string]bool{"7": true}

	// The same commit: it is the one read still.
	a.refreshPull()
	tt.Frame()
	if a.viewing != v {
		t.Fatal("read anew with no commit pushed")
	}
	head = s.Git("rev-parse", "main")
	a.refreshPull()
	tt.Frame()
	now := a.viewing
	if now.detail == nil || now.detail.Head != head {
		t.Fatalf("other commits pushed, viewing %+v", now)
	}
	if len(now.drafts) != 1 || now.drafts[0].body != "Kept for later." || !now.unfolded["7"] {
		t.Errorf("kept %+v, unfolded %v", now.drafts, now.unfolded)
	}
}

// A request read anew while what was kept is being sent keeps it still,
// and is the one told how the sending went: refused, it is said there
// and nothing of it is lost; some of it taken, the rest stays, and the one
// being written again is still the one it was.
func TestWhatIsBeingSentStaysAsTheRequestIsReadAnew(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	head := s.Git("rev-parse", "feature")
	var fail error
	acc := &Accounts{Detail: func(repo forge.Repo, number int) (*forge.PullDetail, error) {
		pull := forge.Pull{Number: number, Title: "Parse it all", Branch: "feature", Base: "main"}
		return &forge.PullDetail{Pull: pull, State: "open", Head: head}, nil
	}}
	acc.Review = func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
		// Read anew before the host answers.
		a.showPull(&forge.Pull{Number: 12})
		return fail
	}
	a.Accounts = acc
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	kept := func(bodies ...string) []lineDraft {
		var all []lineDraft
		for _, b := range bodies {
			all = append(all, lineDraft{path: "parser.go", line: 1, at: forge.Place{Path: "parser.go", Line: 1}, body: b})
		}
		return all
	}
	bodies := func(v *viewing) string {
		var all []string
		for _, k := range v.drafts {
			all = append(all, k.body)
		}
		return strings.Join(all, ",")
	}

	v := a.viewing
	v.drafts, fail = kept("one", "two"), errors.New("no network")
	a.submitReview(v)
	tt.Frame()
	now := a.viewing
	if bodies(now) != "one,two" || now.said == "" || now.submitting {
		t.Errorf("refused: kept %q, said %q, sending %v", bodies(now), now.said, now.submitting)
	}

	// Two of three taken: the third stays, and is the one written again.
	v = a.viewing
	v.drafts, fail = kept("one", "two", "three"), &forge.ErrSentSome{Sent: 2, Err: errors.New("refused")}
	v.at = &lineAt{path: "parser.go", line: 1, draft: 3}
	a.submitReview(v)
	tt.Frame()
	now = a.viewing
	if bodies(now) != "three" || now.at == nil || now.at.draft != 1 || now.submitting {
		t.Errorf("some taken: kept %q, writing %+v", bodies(now), now.at)
	}

	// All taken: none stays.
	v = a.viewing
	v.at, v.drafts, fail = nil, kept("one"), nil
	a.submitReview(v)
	tt.Frame()
	if now = a.viewing; len(now.drafts) != 0 || now.submitting || now.said != "" {
		t.Errorf("taken: kept %q, said %q", bodies(now), now.said)
	}
}

// What was kept is another list by the time the host answers, when a
// model wrote its own anew meanwhile: what was sent is kept no more, and
// what was not is, whatever place each has now.
func TestWhatWasSentIsKeptNoMoreWhateverItsPlace(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	kept := func(body string, ai bool) lineDraft {
		return lineDraft{path: "parser.go", line: 1, at: forge.Place{Path: "parser.go", Line: 1}, body: body, ai: ai}
	}
	v := &viewing{pull: forge.Pull{Number: 12}, detail: &forge.PullDetail{}, saying: newWriter("")}
	a.viewing = v
	a.Accounts = &Accounts{Review: func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
		// The model answers before the host does.
		v.drafts = []lineDraft{kept("mine", false), kept("new one", true), kept("new two", true)}
		return nil
	}}
	v.drafts = []lineDraft{kept("mine", false), kept("old", true)}
	a.submitReview(v)
	tt.Frame()
	var left []string
	for _, k := range v.drafts {
		left = append(left, k.body)
	}
	if strings.Join(left, ",") != "new one,new two" {
		t.Errorf("kept %q", left)
	}
}

// What is written on a line and sent at once, when it was one kept, is
// kept no more by what it is: the list may be another by the time the
// host answers, and the one in its place is not it.
func TestOneKeptAndSentAtOnceIsKeptNoMoreWhateverItsPlace(t *testing.T) {
	s := gittest.Sample(t)
	a, tt := open(t, s)
	kept := func(body string) lineDraft {
		return lineDraft{path: "parser.go", line: 1, at: forge.Place{Path: "parser.go", Line: 1}, body: body}
	}
	v := &viewing{pull: forge.Pull{Number: 12}, detail: &forge.PullDetail{}, saying: newWriter("")}
	a.viewing = v
	a.open = &openFile{path: "parser.go"}
	a.Accounts = &Accounts{
		SayOnLine: func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error {
			// The first kept is removed before the host answers.
			v.drafts = v.drafts[1:]
			return nil
		},
		LineComments: func(repo forge.Repo, number int) ([]forge.LineComment, error) { return nil, nil },
	}
	v.drafts = []lineDraft{kept("one"), kept("two"), kept("three")}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1, draft: 2}, newWriter("two")
	a.sayOnLine(v)
	tt.Frame()
	var left []string
	for _, k := range v.drafts {
		left = append(left, k.body)
	}
	if strings.Join(left, ",") != "three" {
		t.Errorf("kept %q", left)
	}
}

// underReview opens a request of the sample whose commit the test moves,
// and tells what is sent of it as a review.
func underReview(t *testing.T) (a *App, tt *ui.Tester, head *string, sent *[][]forge.Draft) {
	s := gittest.Sample(t)
	a, tt = open(t, s)
	at := s.Git("rev-parse", "feature")
	head, sent = &at, &[][]forge.Draft{}
	a.Accounts = &Accounts{
		Detail: func(repo forge.Repo, number int) (*forge.PullDetail, error) {
			pull := forge.Pull{Number: number, Title: "Parse it all", Branch: "feature", Base: "main"}
			return &forge.PullDetail{Pull: pull, State: "open", Head: *head}, nil
		},
		Review: func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error {
			*sent = append(*sent, drafts)
			return nil
		},
	}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	a.openPull = 12
	return a, tt, head, sent
}

// keepOn keeps what is written on a line of the file open of the request.
func keepOn(a *App, v *viewing, line int, body string) {
	a.open = &openFile{path: "parser.go", at: fileAt{path: "parser.go", rev: v.detail.Head}}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: line}, newWriter(body)
	a.keepOnLine(v)
}

// What is kept on the lines of a request is of the commit it was at
// then: other commits pushed since, its numbers are of other lines of
// what the request is at now, and it is sent on the commit it was
// written on. Those of a commit are sent together.
func TestWhatIsKeptIsSentOnTheCommitItWasWrittenOn(t *testing.T) {
	a, tt, head, sent := underReview(t)
	v, first := a.viewing, *head
	keepOn(a, v, 1, "Before")
	*head = "0123456789012345678901234567890123456789"
	a.refreshPull()
	tt.Frame()
	if a.viewing != v || v.detail.Head != *head {
		t.Fatalf("not read anew: %+v", v.detail)
	}
	keepOn(a, v, 2, "After")
	keepOn(a, v, 3, "After too")
	// One kept before, written again, is of the commit it was written on still.
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("Before, again")
	a.keepOnLine(v)
	a.submitReview(v)
	tt.Frame()
	want := []forge.Draft{
		{At: forge.Place{Path: "parser.go", Line: 1}, Body: "Before, again", Head: first},
		{At: forge.Place{Path: "parser.go", Line: 2}, Body: "After"},
		{At: forge.Place{Path: "parser.go", Line: 3}, Body: "After too"},
	}
	if len(*sent) != 1 || len((*sent)[0]) != 3 {
		t.Fatalf("sent %+v", *sent)
	}
	for i, k := range (*sent)[0] {
		if k.Body != want[i].Body || k.Head != want[i].Head || k.At.Line != want[i].At.Line {
			t.Errorf("sent %+v, want %+v", k, want[i])
		}
	}
	if len(v.drafts) != 0 {
		t.Errorf("kept still: %+v", v.drafts)
	}
}

// What is kept for a request stays kept while another is looked at, and
// when the panel is closed: back at the request, it is there. What comes
// back for one being sent meanwhile is known to it.
func TestWhatIsKeptStaysWhileAnotherRequestIsLookedAt(t *testing.T) {
	a, tt, _, sent := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "Kept for later")
	a.showPull(&forge.Pull{Number: 13})
	tt.Frame()
	if a.viewing == v || a.viewing.pull.Number != 13 || len(a.viewing.drafts) != 0 {
		t.Fatalf("the other shows %+v", a.viewing)
	}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	if a.viewing != v || len(v.drafts) != 1 || v.detail == nil {
		t.Fatalf("back at it: %+v", a.viewing)
	}
	// Closed, and sent while it is.
	hold := a.Post
	var later []func()
	a.Post = func(f func()) { later = append(later, f) }
	a.submitReview(v)
	a.Post = hold
	a.view(nil)
	for _, f := range later {
		f()
	}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	if a.viewing != v || len(v.drafts) != 0 || v.submitting || len(*sent) != 1 {
		t.Errorf("after it was sent: kept %+v, sending %v, sent %d", a.viewing.drafts, a.viewing.submitting, len(*sent))
	}
}

// One kept that is being sent is not written again meanwhile: the host
// has it as it was, and what was written again would be kept as another.
func TestOneBeingSentIsNotWrittenAgain(t *testing.T) {
	a, _, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "As it is sent")
	v.submitting = true
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("Written again")
	a.keepOnLine(v)
	if len(v.drafts) != 1 || v.drafts[0].body != "As it is sent" || v.at == nil {
		t.Errorf("kept %+v, writing %+v", v.drafts, v.at)
	}
}

// What is kept stays whichever way the request is left: for a commit
// chosen in the graph, for another screen, for a commit looked at.
func TestWhatIsKeptStaysWhicheverWayTheRequestIsLeft(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "Kept for later")
	for name, leave := range map[string]func(){
		"a commit chosen":    func() { a.acrossChoose(a.offset(), 0) },
		"another screen":     func() { a.show(screenPulls) },
		"a commit looked at": func() { a.lookAt(a.commits[0].Hash) },
	} {
		leave()
		tt.Frame()
		if a.viewing != nil {
			t.Fatalf("%s: the request shows still", name)
		}
		a.showPull(&forge.Pull{Number: 12})
		tt.Frame()
		if a.viewing != v || len(v.drafts) != 1 {
			t.Fatalf("%s: back at it, %+v", name, a.viewing)
		}
	}
}

// What is written on a line is of the commit whose lines the user had
// before them: not of one the host told of since, whose files are not
// read yet. Sent at once or kept, it is sent on that one.
func TestWhatIsWrittenIsOfTheCommitWhoseLinesShow(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v, shown := a.viewing, "1111111111111111111111111111111111111111"
	var on []string
	a.Accounts.SayOnLine = func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error {
		on = append(on, body+" on "+d.Head)
		return nil
	}
	a.Accounts.LineComments = func(repo forge.Repo, number int) ([]forge.LineComment, error) { return nil, nil }
	a.open = &openFile{path: "parser.go", at: fileAt{path: "parser.go", rev: shown}}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1}, newWriter("Kept")
	a.keepOnLine(v)
	if len(v.drafts) != 1 || v.drafts[0].head != shown {
		t.Fatalf("kept %+v", v.drafts)
	}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 2}, newWriter("At once")
	a.sayOnLine(v)
	// One kept on an earlier commit, written again and sent at once
	// while the lines of the one the request is at show: where it was
	// written, which is told of the lines that showed then.
	v.drafts[0].at.OldLine = 41
	a.open = &openFile{path: "parser.go", at: fileAt{path: "parser.go", rev: v.detail.Head}}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("Kept, again")
	a.keepOnLine(v)
	if k := v.drafts[0]; k.body != "Kept, again" || k.at.OldLine != 41 || k.head != shown {
		t.Fatalf("written again, kept %+v", k)
	}
	a.Accounts.SayOnLine = func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error {
		on = append(on, body+" on "+d.Head+" beside "+strconv.Itoa(at.OldLine))
		return nil
	}
	v.at, v.lineIn = &lineAt{path: "parser.go", line: 1, draft: 1}, newWriter("Kept, again")
	a.sayOnLine(v)
	tt.Frame()
	if got := strings.Join(on, ", "); got != "At once on "+shown+", Kept, again on "+shown+" beside 41" {
		t.Errorf("sent %s", got)
	}
	// A file that is not of the request tells nothing of where it is.
	a.openPull = 0
	a.open = &openFile{path: "parser.go", at: fileAt{path: "parser.go", rev: "HEAD"}}
	if got := a.shownOf(v); got != v.detail.Head {
		t.Errorf("with a file of the working tree open, on %s", got)
	}
	if len(v.drafts) != 0 {
		t.Errorf("kept still %+v", v.drafts)
	}
}

// What is kept is of the requests of one repository at a host: the
// repository pushed elsewhere, a request there of the same number is
// another, and has none of it.
func TestWhatIsKeptIsNotOfARequestOfAnotherHost(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "Kept for later")
	hub := forge.Repo{Kind: forge.GitHub, Host: "github.com", Owner: "ada", Name: "engine"}
	a.hostedAt(hub)
	a.showPull(&forge.Pull{Number: 13})
	tt.Frame()
	keepOn(a, a.viewing, 1, "Of the other")
	a.openPull = 13
	// Where it is hosted could not be read, for once: nothing is known
	// to be elsewhere, and all of it is there when it is read again.
	a.hostedAt(forge.Repo{})
	a.hostedAt(hub)
	if a.viewing == nil || len(a.viewing.drafts) != 1 || len(a.kept) != 1 || a.open == nil {
		t.Fatalf("not read for once: viewing %+v, kept %v, open %v", a.viewing, a.kept, a.open)
	}
	a.hostedAt(forge.Repo{Kind: forge.GitLab, Host: "gitlab.com", Owner: "group", Name: "engine"})
	// The file of the request that was open shows no more: its lines
	// are not those of a request of the same number there.
	if a.viewing != nil || len(a.kept) != 0 || a.open != nil {
		t.Fatalf("elsewhere, viewing %+v, kept %v, open %v", a.viewing, a.kept, a.open)
	}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	if a.viewing == v || len(a.viewing.drafts) != 0 {
		t.Errorf("the request of the other host has %+v", a.viewing.drafts)
	}
}

// None is kept aside that has nothing kept any more.
func TestARequestWithNothingKeptAnyMoreIsNotKeptAside(t *testing.T) {
	a, tt, _, _ := underReview(t)
	v := a.viewing
	keepOn(a, v, 1, "Kept for later")
	a.showPull(&forge.Pull{Number: 13})
	tt.Frame()
	if a.kept[12] != v {
		t.Fatalf("kept %v", a.kept)
	}
	v.drafts = nil
	a.view(nil)
	if len(a.kept) != 0 {
		t.Errorf("kept %v", a.kept)
	}
}

// What a host says of a version it has no more is told as that: not as
// the host not being reached.
func TestAVersionTheHostHasNoMoreIsToldAsThat(t *testing.T) {
	a, _, _, _ := underReview(t)
	a.forge = forge.Repo{Kind: forge.GitLab, Host: "gitlab.com", Owner: "group", Name: "engine"}
	err := &forge.ErrSentSome{Sent: 1, Err: fmt.Errorf("gitlab.com: %w", forge.ErrNoVersion)}
	if got, want := a.forgeError(err), locales.ReviewNoVersion("gitlab.com"); got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

// A file of a request that is closed is of none any more: what is
// opened after it, a conflict to resolve, is not closed as its file
// when the repository is found hosted elsewhere.
func TestAFileClosedIsOfNoRequestAnyMore(t *testing.T) {
	a, _, _, _ := underReview(t)
	hub := forge.Repo{Kind: forge.GitHub, Host: "github.com", Owner: "ada", Name: "engine"}
	a.hostedAt(hub)
	a.openPull = 12
	a.closeDiff()
	if a.openPull != 0 {
		t.Fatalf("closed, the file is of request %d still", a.openPull)
	}
	a.resolve = &resolving{}
	a.hostedAt(forge.Repo{Kind: forge.GitLab, Host: "gitlab.com", Owner: "group", Name: "engine"})
	if a.resolve == nil {
		t.Error("the conflict being resolved was closed")
	}
}

// What is kept for a request is there when the app is opened again, for
// that request and no other; sent, it is kept no more.
func TestWhatIsKeptIsThereWhenTheAppIsOpenedAgain(t *testing.T) {
	a, tt, _, _ := underReview(t)
	keepOn(a, a.viewing, 1, "Kept over a restart")
	tt.Frame()

	again := New(a.repo)
	again.Go = func(f func()) { f() }
	again.Accounts = a.Accounts
	again.Load()
	at := ui.NewTester(again.View, 1200, 700)
	at.Frame()
	again.showPull(&forge.Pull{Number: 13})
	at.Frame()
	if n := len(again.viewing.drafts); n != 0 {
		t.Fatalf("another request has %d kept", n)
	}
	again.showPull(&forge.Pull{Number: 12})
	at.Frame()
	v := again.viewing
	if len(v.drafts) != 1 || v.drafts[0].body != "Kept over a restart" || v.drafts[0].head == "" {
		t.Fatalf("opened again, kept: %+v", v.drafts)
	}
	again.submitReview(v)
	at.Frame()

	third := New(a.repo)
	third.Go = func(f func()) { f() }
	third.Accounts = a.Accounts
	third.Load()
	tt3 := ui.NewTester(third.View, 1200, 700)
	tt3.Frame()
	third.showPull(&forge.Pull{Number: 12})
	tt3.Frame()
	if n := len(third.viewing.drafts); n != 0 {
		t.Errorf("sent, %d kept still", n)
	}
}

// What was sent is kept no more in the file at once, whether or not the
// repository is drawn again before the app is closed.
func TestWhatWasSentIsGoneFromTheFileAtOnce(t *testing.T) {
	a, tt, _, _ := underReview(t)
	keepOn(a, a.viewing, 1, "Sent before closing")
	tt.Frame()
	a.submitReview(a.viewing)

	again := New(a.repo)
	again.Go = func(f func()) { f() }
	again.Accounts = a.Accounts
	again.Load()
	again.showPull(&forge.Pull{Number: 12})
	if n := len(again.viewing.drafts); n != 0 {
		t.Errorf("opened again, %d kept still", n)
	}
}

// A file of what is kept that cannot be read as one is not written over
// with what is kept next: it is put aside as it is.
func TestAFileOfWhatIsKeptThatCannotBeReadIsPutAside(t *testing.T) {
	s := gittest.Sample(t)
	dir := filepath.Join(s.Dir, ".catree")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "drafts.json"), []byte("{\"host/o/n#7\": [{\"body\": \"cut sho"), 0o600)
	a, tt := open(t, s)
	a.Accounts = &Accounts{Detail: func(repo forge.Repo, number int) (*forge.PullDetail, error) {
		return &forge.PullDetail{Pull: forge.Pull{Number: number}, State: "open", Head: s.Git("rev-parse", "feature")}, nil
	}}
	a.showPull(&forge.Pull{Number: 12})
	tt.Frame()
	a.openPull = 12
	keepOn(a, a.viewing, 1, "Kept next")
	tt.Frame()
	aside, err := os.ReadFile(filepath.Join(dir, "drafts.unread.json"))
	if err != nil || !strings.Contains(string(aside), "cut sho") {
		t.Errorf("put aside: %q, %v", aside, err)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "drafts.json")); !strings.Contains(string(now), "Kept next") {
		t.Errorf("the file has %q", now)
	}
}
