package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// How long the requests of a repository are believed before the host is
// asked again, when the repository is read again.
const pullsFor = 30 * time.Second

// pullKind is what the host of the repository calls a request to merge:
// PR on GitHub, MR on GitLab.
func (a *App) pullKind() string {
	if a.forge.Kind == forge.GitLab {
		return "MR"
	}
	return "PR"
}

// pullsChanged has the host asked again for its requests, now: one was
// opened, merged or made another, or the remotes were fetched. An answer
// on its way is not believed.
func (a *App) pullsChanged() {
	a.pullsAt = time.Time{}
	a.pullsOf++
	a.loadPulls()
}

// loadPulls asks the host for the requests that are open, now and then:
// they show in the sidebar, and on their branches.
func (a *App) loadPulls() {
	acc := a.Accounts
	if a.forge.Host == "" || acc == nil || acc.Pulls == nil || a.pullsAsking || time.Since(a.pullsAt) < pullsFor {
		return
	}
	a.pullsAsking = true
	repo, of := a.forge, a.pullsOf
	// With none to show yet, each page shows as it comes. Read again, the
	// list stays whole until all of the new one is there: it would shrink
	// to a page and grow back under the eyes.
	var sofar func([]forge.Pull)
	if len(a.pulls) == 0 {
		sofar = func(pulls []forge.Pull) {
			a.Post(func() {
				if of != a.pullsOf || repo != a.forge || !a.pullsAsking || len(pulls) < len(a.pulls) {
					return
				}
				a.pulls = pulls
				a.setRefs(a.refs)
			})
		}
	}
	a.Go(func() {
		pulls, err := acc.Pulls(repo, sofar)
		a.Post(func() {
			a.pullsAsking, a.pullsAt = false, time.Now()
			if of != a.pullsOf {
				// They changed while the host was answering: what it
				// said may be of before, so it is asked again.
				a.pullsAt = time.Time{}
				a.loadPulls()
				return
			}
			if err != nil || repo != a.forge {
				// Not said: a repository nobody may read has none to show.
				return
			}
			a.pulls = pulls
			a.setRefs(a.refs)
		})
	})
}

// Which requests the screen shows: those open, those merged, or those
// closed without it.
const (
	pullsOpen = iota
	pullsMerged
	pullsClosed
)

// past are the requests open no longer that were read, of those merged or
// of those closed: a page of the host after another, as the list is
// scrolled to its end.
type past struct {
	pulls  []forge.Pull
	page   int  // the last one read
	asked  bool // one was, at least
	more   bool // the host has more after it
	asking bool
	err    error
}

// pullsShown are the requests of the list the screen shows.
func (a *App) pullsShown() []forge.Pull {
	if a.pullsTab == pullsOpen {
		return a.pulls
	}
	return a.past[a.pullsTab-1].pulls
}

// loadPast asks the host for the next page of the requests open no
// longer that the screen shows, unless it is asking or has no more. A
// page with none of them, which GitHub may give, is followed by the next.
func (a *App) loadPast() {
	acc, tab := a.Accounts, a.pullsTab
	if tab == pullsOpen || a.forge.Host == "" || acc == nil || acc.Past == nil {
		return
	}
	p := &a.past[tab-1]
	if p.asking || p.asked && !p.more {
		return
	}
	p.asking = true
	repo, of, page := a.forge, a.pastOf, p.page+1
	state := forge.Merged
	if tab == pullsClosed {
		state = forge.Closed
	}
	a.Go(func() {
		pulls, more, err := acc.Past(repo, state, page)
		a.Post(func() {
			if of != a.pastOf || repo != a.forge {
				return // read for a list that is shown no longer
			}
			p.asking, p.asked, p.err = false, true, err
			if err != nil {
				p.more = false
				return
			}
			p.pulls, p.page, p.more = append(p.pulls, pulls...), page, more
			if len(pulls) == 0 && more && page%pastEmpty != 0 {
				a.loadPast()
			}
		})
	})
}

// pastEmpty is how many pages with none of those asked for are read one
// after another before the user is left to ask for more.
const pastEmpty = 10

// pullOf is the request that would merge a branch, nil for none.
func (a *App) pullOf(ref git.Ref) *forge.Pull {
	name := ref.Name
	switch ref.Kind {
	case git.Branch:
	case git.Remote:
		_, name, _ = strings.Cut(name, "/")
	default:
		return nil
	}
	for i := range a.pulls {
		if a.pulls[i].Branch == name && !a.pulls[i].Fork {
			return &a.pulls[i]
		}
	}
	return nil
}

// pullRef is the branch of a request as the repository has it: its own,
// or else the remote's.
func (a *App) pullRef(p *forge.Pull) *git.Ref {
	var found *git.Ref
	for i := range a.refs {
		ref := &a.refs[i]
		// By its number: the one asked about may be a copy of the one listed.
		if of := a.pullOf(*ref); (ref.Kind == git.Branch || ref.Kind == git.Remote) && of != nil && of.Number == p.Number {
			if ref.Kind == git.Branch {
				return ref
			}
			if found == nil {
				found = ref
			}
		}
	}
	return found
}

// browse opens a page in the user's browser.
func (a *App) browse(address string) {
	if a.OpenURL != nil {
		a.OpenURL(address)
	}
}

// pullRow is a request in the list of them: its number, its title, the
// branches it is between and who asks. A click shows it in the panel,
// and its branch in the graph; two open its page.
func (a *App) pullRow(row ui.ListRow, p *forge.Pull, width float32) {
	rc := row.Context
	t := rc.Theme()
	muted := t.TextMuted
	if row.Selected() {
		muted = t.AccentText
	}
	author, branches, _ := columns(width)
	line := ui.Row(rc).Height(rowH()).Padding(0, 12).Gap(8).AlignItems(ui.Center)
	if w := width - 2*listInset; w > 0 {
		line.Width(w)
	}
	words, swell := a.pullFind.words(), a.pullFind.swell(rc, row.Selected())
	line.Children(func() {
		found(rc, "#"+strconv.Itoa(p.Number), words, false, swell).Font(mono()).FontSize(fs(12)).TextColor(muted).Width(fs(52)).Shrink(0).SingleLine()
		// What it is, in a column of its own, in the colors of the panel:
		// open or a draft, and whether its branch is of another
		// repository, a copy of this one.
		ui.Row(rc).Width(fs(96)).Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
			switch {
			case p.State == forge.Merged:
				chipOf(rc, found(rc, locales.ReviewMerged(), words, false, swell), a.look.ui.Accent)
			case p.State == forge.Closed:
				chipOf(rc, found(rc, locales.ReviewClosed(), words, false, swell), t.Danger)
			case p.Draft:
				chipOf(rc, found(rc, locales.ReviewDraft(), words, false, swell), t.Warning)
			default:
				chipOf(rc, found(rc, locales.ReviewOpen(), words, false, swell), t.Success)
			}
			if p.Fork {
				chipOf(rc, found(rc, locales.PullFork(), words, false, swell), t.TextMuted)
			}
		})
		found(rc, p.Title, words, false, swell).SingleLine().Grow(1).Shrink(1).Basis(0)
		if branches {
			found(rc, p.Branch+" → "+p.Base, words, false, swell).FontSize(fs(12)).TextColor(muted).Width(fs(190)).Shrink(1).SingleLine()
		}
		if author {
			// Who, with their picture before their name, as a commit's.
			ui.Row(rc).Width(fs(130)).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
				a.face(rc, p.Author, a.accountKey(p.Author), a.pictureOf(*p), fs(16))
				found(rc, p.Author, words, false, swell).Grow(1).Shrink(1).Basis(0).SingleLine().TextColor(muted)
			})
		}
	})
	ref := a.pullRef(p)
	if line.RowClicked() {
		// Its branch in the graph, if it is here, and itself in the panel.
		a.later(func() {
			if ref != nil {
				a.reveal(ref.Hash)
			}
			a.showPull(p)
		})
	}
	if line.RowDoubleClicked() {
		a.browse(p.URL)
	}
	line.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.MenuPullBrowse(a.pullKind(), strconv.Itoa(p.Number))).Chosen() {
			a.browse(p.URL)
		}
		if ref != nil && !ref.Head {
			name := ref.Name
			if m.Item(locales.MenuCheckout(name)).Chosen() {
				if ref.Kind == git.Remote {
					a.later(func() { a.checkoutRemote(name) })
				} else {
					a.later(func() { a.checkout(name) })
				}
			}
		}
	})
}

// pullItems are the items of a branch's menu about its request: to open
// one, for a branch that has none. Those there are show in their list,
// and nowhere on the branches.
func (a *App) pullItems(m *ui.Menu, ref git.Ref) {
	if a.forge.Host == "" || a.OpenURL == nil || a.pullOf(ref) != nil {
		return
	}
	name, unpushed, ok := a.canOpenPull(ref)
	if !ok {
		return
	}
	if m.Item(locales.MenuPullNew(a.pullKind(), name)).Chosen() {
		if a.Accounts != nil && a.Accounts.Open != nil {
			a.later(func() { a.askPull(name, unpushed) })
		} else {
			a.browse(a.forge.NewPull(name))
		}
	}
}

// canOpenPull says whether a request can be opened for a branch, under
// which name, and whether the branch is to be pushed first: one of the
// remote, or one of the repository, which the app pushes itself when it
// opens the request itself. Not when there is no other branch to merge
// it into.
func (a *App) canOpenPull(ref git.Ref) (name string, unpushed, ok bool) {
	inApp := a.Accounts != nil && a.Accounts.Open != nil
	name = ref.Name
	switch {
	case ref.Kind == git.Remote:
		_, name, _ = strings.Cut(name, "/")
	case ref.Kind != git.Branch:
		return "", false, false
	case ref.Upstream == "":
		if !inApp {
			return "", false, false // not on the host yet: pushed first
		}
		unpushed = true
	case ref.Ahead > 0:
		unpushed = inApp // the host has not all of it: no request of what it has
	}
	if inApp && len(a.pullBases(name)) == 0 {
		return "", false, false
	}
	return name, unpushed, true
}

// pullBases are the branches of the remote a branch can be merged into:
// the others.
func (a *App) pullBases(branch string) []string {
	var bases []string
	for _, ref := range a.refs {
		if ref.Kind != git.Remote {
			continue
		}
		_, name, _ := strings.Cut(ref.Name, "/")
		if name != branch && name != "HEAD" && !slices.Contains(bases, name) {
			bases = append(bases, name)
		}
	}
	return bases
}
