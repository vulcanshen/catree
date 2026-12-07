package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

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
