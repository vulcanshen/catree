package app

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A viewing is a request to merge shown in the right panel: what the
// host says of it, and what it changes, which git tells once it has its
// commit.
type viewing struct {
	pull    forge.Pull
	detail  *forge.PullDetail
	err     string
	base    string // the commit its changes are told from: where it left its base
	files   []git.FileChange
	filesOf bool   // they were read
	noFiles string // why they could not be
	list    ui.ListState
	row     int
	// Asking whether to merge it, and how; and doing so.
	asking  bool
	how     string
	merging bool
	said    string // why the host refused to
	// Making it a draft, or ready.
	changing bool
	// What shows under it: the files it changes, or what was written on
	// it, which is read apart; what the user is writing there, what of
	// forge.Say* is being sent, and why the host would not take it.
	tab     int
	talk    []forge.Comment
	talkOf  bool
	talkErr string
	saying  *writer
	lineWas string // what was on the line being written when it was opened
	reading bool   // it shows as it will read, where it is written
	sending string
	sayErr  string
	// What was written on the lines of what it changes; where the user
	// writes on one, nil for nowhere, what they write, and how it goes.
	lines    []forge.LineComment
	at       *lineAt
	lineIn   *writer
	lineRead bool
	lineBusy bool
	lineErr  string
	// refused is what the host said when it refused something asked of
	// a talk (to settle it, to make what it suggests so), which is not
	// something written: by talk, each shows under its own.
	refused map[string]string
	// unfolded are the settled talks shown in full, and settling the one
	// being said settled, or not after all.
	unfolded map[string]bool
	settling string
	// applyAt is the suggestion asked about, as lineSaid names it, and
	// applying while the host makes it; reopen is the file to show again
	// once the request is read anew, as the commit made leaves it.
	applyAt  string
	applying bool
	reopen   string
	// taken are the lines of a file of the request taken by their numbers,
	// to be written on together.
	taken   *editor.DiffLineRange
	takenIn string
	// drafts are what was written on the lines of the request and kept to
	// be sent together; submitting while they are.
	drafts     []lineDraft
	submitting bool
	// read counts the times it was read anew: what an earlier reading
	// brings is no longer of it.
	read int
	// A model reading it against the rules of the repository, and the way
	// to stop it; how that went, and that it read a part only.
	aiReading bool
	aiStop    func()
	aiSaid    string
	aiErr     string
	aiCut     bool
}

// The tabs under a request.
const (
	tabFiles = iota
	tabTalk
)

// loadTalk reads what was written on the request shown.
func (a *App) loadTalk(v *viewing) {
	a.loadLines(v)
	acc := a.Accounts
	if acc == nil || acc.Comments == nil {
		return
	}
	repo, number := a.forge, v.pull.Number
	a.Go(func() {
		talk, err := acc.Comments(repo, number)
		a.Post(func() {
			if a.viewing != v {
				return
			}
			v.talkOf, v.talkErr = true, ""
			if err != nil {
				if v.talk == nil {
					v.talkErr = a.forgeFailed(err)
				}
				return
			}
			v.talk = talk
		})
	})
}

// say sends what the user wrote on the request shown: a comment, or a
// review that approves it or asks for changes. Then what is there now is
// read again, and who approved.
func (a *App) say(v *viewing, what string) {
	acc := a.Accounts
	body := strings.TrimSpace(v.saying.text())
	// An approval, given or taken back, is said beside Merge, away from
	// what is being written: it sends none of it, and leaves it there.
	verdict := what == forge.SayApprove || what == forge.SayWithdraw
	if verdict {
		body = ""
	}
	if acc == nil || acc.Say == nil || v.sending != "" || body == "" && !verdict {
		return
	}
	v.sending, v.sayErr, v.said = what, "", ""
	repo, number := a.forge, v.pull.Number
	a.Go(func() {
		err := acc.Say(repo, number, what, body)
		var talk []forge.Comment
		var terr error
		if err == nil && acc.Comments != nil {
			talk, terr = acc.Comments(repo, number)
		}
		a.Post(func() {
			v.sending = ""
			if err != nil && verdict {
				v.said = a.forgeFailed(err) // where it was asked
				return
			}
			if err != nil {
				v.sayErr = a.forgeFailed(err)
				return
			}
			if !verdict {
				v.saying.set("")
				v.reading = false
			}
			if terr == nil && talk != nil {
				v.talk, v.talkOf = talk, true
			}
			if a.viewing == v && what != forge.SayComment {
				a.refreshPull() // who approved it shows over the files too
			}
		})
	})
}

// noReview is why the account cannot review a request: a review is of
// what somebody else wrote, once they say it is ready.
func (a *App) noReview(v *viewing) string {
	return either(why(a.mine(v.detail.Author), locales.OffOwn(a.pullKind())), why(v.detail.Draft, locales.OffDraft(a.pullKind())))
}

// talkView is what was written on a request, and where the user writes.
func (a *App) talkView(c *ui.Context, v *viewing) {
	t := c.Theme()
	ui.Scroll(c.Key("talk")).Grow(1).Basis(0).FillWidth().Children(func() {
		ui.Column(c).Padding(10, 12).Gap(12).FillWidth().Children(func() {
			switch {
			case !v.talkOf:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					turning(c, t.TextMuted)
					ui.Text(c, locales.ReviewLoading()).TextColor(t.TextMuted)
				})
			case v.talkErr != "":
				ui.Text(c, v.talkErr).TextColor(t.Danger).Selectable()
			case len(v.talk) == 0 && v.detail.Body == "":
				ui.Text(c, locales.ReviewNoTalk()).TextColor(t.TextMuted)
			}
			// What its author wrote of it comes first, as on the host.
			said := v.talk
			if d := v.detail; d.Body != "" {
				said = append([]forge.Comment{{Author: d.Author, Avatar: d.Avatar, Body: d.Body}}, said...)
			}
			for i, m := range said {
				cc := c.Key("said " + strconv.Itoa(i))
				ui.Column(cc).Gap(4).FillWidth().Children(func() {
					ui.Row(cc).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
						a.face(cc, m.Author, a.accountKey(m.Author), a.pictureOf(forge.Pull{Author: m.Author, Avatar: m.Avatar}), fs(18))
						ui.Text(cc, m.Author).Bold().Shrink(1).SingleLine()
						switch m.State {
						case forge.ReviewApproved:
							chip(cc, locales.ReviewSaidApproved(), t.Success)
						case forge.ReviewChanges:
							chip(cc, locales.ReviewSaidChanges(), t.Danger)
						}
						ui.Spacer(cc)
						if !m.When.IsZero() {
							ui.Text(cc, m.When.Local().Format("2006-01-02 15:04")).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
						}
					})
					if m.Body != "" {
						a.prose(cc, m.Body)
					}
				})
			}
			a.outdatedTalk(c, v)
		})
	})
	if a.Accounts.Say == nil || v.detail.State != "open" {
		return
	}
	ui.Divider(c)
	ui.Column(c).Padding(2, 12, 12, 12).Gap(6).FillWidth().Children(func() {
		busy := v.sending != ""
		if v.saying == nil {
			v.saying = newWriter("")
		}
		// Made higher by the bar over it: it grows up, into the talk.
		high := a.grip(c, "saying-grip", &a.sayHigh, fs(64), -1)
		a.writerView(c, "saying", v.saying, locales.ReviewSay(), busy, high, &v.reading)
		if v.sayErr != "" {
			ui.Text(c, v.sayErr).FontSize(fs(12)).TextColor(t.Danger).Selectable()
		}
		empty := strings.TrimSpace(v.saying.text()) == ""
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
			button := func(what, name, doing string, primary bool, off string) {
				if v.sending == what {
					busyButton(c, "saying-"+what, doing)
					return
				}
				make := ui.Button
				if primary {
					make = ui.PrimaryButton
				}
				if unless(c, make(c, name), either(why(busy, locales.OffBusy()), off)).Clicked() {
					a.later(func() { a.say(v, what) })
				}
			}
			nothing := why(empty, locales.OffEmpty())
			button(forge.SayComment, locales.ReviewComment(), locales.ReviewSending(), true, nothing)
			// Asking for changes says which: it is beside what is written.
			// The approval is beside Merge.
			if a.forge.Kind != forge.GitLab {
				button(forge.SayChanges, locales.ReviewAskChanges(), locales.ReviewSending(), false, either(a.noReview(v), nothing))
			}
		})
	})
}

// view makes a request the one shown in the right panel, nil for none.
// The one shown until then is kept aside when the user has something
// kept to be sent with it, or is writing on one of its lines, or
// something asked of it is under way or was refused: looking at another
// request, or closing the panel, loses none of it, and what the host
// answers meanwhile is there on coming back.
func (a *App) view(v *viewing) {
	with := func(v *viewing) bool {
		return len(v.drafts) > 0 || v.submitting || v.lineBusy || v.lineErr != "" || v.settling != "" || v.applying || len(v.refused) > 0 ||
			v.at != nil && v.lineIn != nil && strings.TrimSpace(v.lineIn.text()) != "" ||
			v.saying != nil && strings.TrimSpace(v.saying.text()) != "" || v.sayErr != "" ||
			v.merging || v.changing || v.sending != "" || v.aiReading ||
			v.said != "" || v.aiErr != "" || v.aiSaid != ""
	}
	// Those with nothing kept any more, sent since, are let go.
	maps.DeleteFunc(a.kept, func(_ int, k *viewing) bool { return !with(k) })
	if was := a.viewing; was != nil && was != v && with(was) {
		if a.kept == nil {
			a.kept = map[int]*viewing{}
		}
		a.kept[was.pull.Number] = was
	}
	a.viewing = v
}

// hostedAt is told where the repository is hosted, as its remotes have
// it now. Elsewhere than it was, the requests are others: those read are
// forgotten, and with them the one shown and what was kept for any,
// whose numbers are of other requests there.
func (a *App) hostedAt(hosted forge.Repo) {
	if a.forge == hosted {
		return
	}
	a.forge, a.pulls, a.pullsAt = hosted, nil, time.Time{}
	a.past, a.pastOf = [2]past{}, a.pastOf+1
	// Nowhere is what a remote that could not be read for once tells
	// too: only where it is known to be elsewhere is what the user kept
	// let go.
	if was := a.keptAt; hosted != (forge.Repo{}) {
		if a.keptAt = hosted; was != (forge.Repo{}) && was != hosted {
			if a.viewing != nil {
				a.viewing.read++ // what comes back for it is of the one before
				a.viewing = nil
			}
			a.kept = nil
			if a.openPull != 0 {
				a.closeDiff() // a file of a request there
				a.openPull = 0
			}
		}
	}
	if a.Hosted != nil {
		a.Hosted()
	}
}

// showPull shows a request in the right panel: asked of the host, and of
// git for the files it changes.
func (a *App) showPull(p *forge.Pull) {
	acc := a.Accounts
	if acc == nil || acc.Detail == nil {
		return
	}
	if was := a.viewing; was == nil || was.pull.Number != p.Number {
		// Another than the one shown: as it was left, if it was with
		// something kept.
		a.view(a.kept[p.Number])
		delete(a.kept, p.Number)
	}
	v := &viewing{pull: *p, row: -1, saying: newWriter("")}
	// With what was kept for it when the app was open last.
	a.readDrafts()
	v.drafts = slices.Clone(a.draftsOn[a.draftsOf(p.Number)])
	if was := a.viewing; was != nil && was.pull.Number == p.Number {
		// The same one, read anew, is the same still: where the user
		// was, what they were writing and had kept, and what is being
		// done with it, whose answers come to it. Only what the host and
		// git tell of it is read again.
		v = was
		v.pull, v.detail, v.err = *p, nil, ""
		v.base, v.files, v.filesOf, v.noFiles = "", nil, false, ""
		v.list, v.row = ui.ListState{}, -1
		v.taken, v.takenIn, v.reopen = nil, "", ""
		v.read++
	}
	a.view(v)
	read := v.read
	a.loadTalk(v)
	repo, number := a.forge, p.Number
	a.Go(func() {
		d, err := acc.Detail(repo, number)
		a.Post(func() {
			if a.viewing != v || v.read != read {
				return
			}
			if err != nil {
				v.err = a.forgeFailed(err)
				return
			}
			v.detail, v.pull = d, d.Pull
		})
		if err != nil {
			return
		}
		// Its commit, wherever its branch is, then what it changes since
		// it left its base.
		base, files, ferr := a.repo.Aside().PullFiles(repo.PullRef(number), d.Head, d.Base)
		a.Post(func() {
			if a.viewing != v || v.read != read {
				return
			}
			v.filesOf = true
			if ferr != nil {
				v.noFiles = a.explain(ferr)
				return
			}
			v.base, v.files = base, files
			for _, fc := range files {
				if fc.Path == v.reopen {
					a.openPullFile(v, fc)
				}
			}
		})
	})
}

// refreshPull asks the host again for the request shown, which stays
// as it is until the host answers: with a fetch, what it has become
// since shows without choosing it again.
func (a *App) refreshPull() {
	v, acc := a.viewing, a.Accounts
	if v == nil || v.detail == nil || v.merging || acc == nil || acc.Detail == nil {
		return
	}
	repo, number, read := a.forge, v.pull.Number, v.read
	a.loadTalk(v)
	a.Go(func() {
		d, err := acc.Detail(repo, number)
		a.Post(func() {
			if a.viewing != v || v.read != read || v.detail == nil || err != nil {
				return // left, or asked anew since: that reading tells of it
			}
			if d.Head != v.detail.Head {
				// Other commits: other files, read as for one chosen anew.
				a.showPull(&d.Pull)
				return
			}
			v.detail, v.pull = d, d.Pull
		})
	})
}

// forgeError says in the user's words why a host did not do what it was
// asked.
func (a *App) forgeError(err error) string {
	if why, ok := forge.Why(err); ok {
		return locales.ForgeRefused(a.forge.Host, why)
	}
	if errors.Is(err, forge.ErrRefused) {
		return locales.ForgeSignIn(a.forge.Host)
	}
	if errors.Is(err, forge.ErrNoVersion) {
		return locales.ReviewNoVersion(a.forge.Host)
	}
	return locales.AccountUnreachable(err.Error())
}

// openPullFile shows what a request changes in a file.
func (a *App) openPullFile(v *viewing, fc git.FileChange) {
	head, base := v.detail.Head, v.base
	a.openEntry, a.history, a.blame = nil, nil, nil
	of := openFile{fc.Path, fc.OldPath, commitFile(head, fc), locales.ReviewBefore(v.pull.Base), locales.ReviewAfter(v.pull.Branch)}
	a.openDiff(of, func() (before, after string, binary bool, err error) {
		var binBefore, binAfter bool
		if fc.Status != 'A' {
			path := fc.Path
			if fc.OldPath != "" {
				path = fc.OldPath
			}
			before, binBefore, err = a.repo.File(base, path)
		}
		if err == nil && fc.Status != 'D' {
			after, binAfter, err = a.repo.File(head, fc.Path)
		}
		return before, after, binBefore || binAfter, err
	})
	a.openPull = v.pull.Number // what was written on its lines shows under them
}

// chip is a word on a color: the state of something.
func chip(c *ui.Context, text string, color ui.Color) { chipOf(c, ui.Text(c, text), color) }

// chipOf makes a chip of a text built already: one a search marked.
func chipOf(c *ui.Context, text ui.Element, color ui.Color) {
	t := c.Theme()
	text.FontSize(fs(11)).Bold().TextColor(color).Padding(1, 7).Radius(fs(9)).Shrink(0).SingleLine().
		Background(theme.Mix(t.Background, color, 0.2))
}

// pullView is the right panel for a request: what it is, whether it can
// be merged, what ran on it and who approved, then the files it changes.
func (a *App) pullView(c *ui.Context) {
	t := c.Theme()
	v := a.viewing
	p, d, kind := v.pull, v.detail, a.pullKind()
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Padding(12).Gap(8).FillWidth().Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, kind+" #"+strconv.Itoa(p.Number)).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(0)
				switch {
				case d != nil && d.State == "merged":
					chip(c, locales.ReviewMerged(), a.look.ui.Accent)
				case d != nil && d.State == "closed":
					chip(c, locales.ReviewClosed(), t.Danger)
				case p.Draft:
					chip(c, locales.ReviewDraft(), t.Warning)
				default:
					chip(c, locales.ReviewOpen(), t.Success)
				}
				ui.Spacer(c)
				// Closed, the panel is the commit's again: over the list
				// of requests there is none to go back to, and another
				// row, or the graph, is one click away.
				if a.screen != screenPulls && closeButton(c, locales.ReviewClose(), t.TextMuted) {
					a.later(func() { a.view(nil) })
				}
			})
			ui.Text(c, p.Title).FontSize(fs(15)).Bold().Selectable()
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				a.face(c, p.Author, a.accountKey(p.Author), a.pictureOf(p), fs(20))
				ui.Text(c, p.Author).TextColor(t.TextMuted).Grow(1).Shrink(1).Basis(0).SingleLine()
			})
			// From which branch into which: each on a line of its own, after
			// the mark branches have in the sidebar and in the color it has in
			// the graph, an arrow from the one to the other. One beside the
			// other broke in two where the panel was narrow; a long name is
			// cut short at the edge instead, and said whole under the pointer.
			ui.Column(c).Gap(1).FillWidth().Label(p.Branch + " → " + p.Base).Children(func() {
				for i, name := range []string{p.Branch, p.Base} {
					if i > 0 {
						ui.Text(c, "↓").FontSize(fs(11)).TextColor(t.TextMuted).Width(fs(14)).TextAlign(ui.Center)
					}
					color := a.branchColor(name)
					ui.Row(c.Key(i)).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Box(c).Size(fs(14), fs(14)).Shrink(0).Draw(func(p *ui.Painter, b ui.Rect) {
							drawTrail(p, b.X+b.W/2, b.Y+b.H/2, b.W, color)
						})
						ui.Text(c, name).Font(mono()).FontSize(fs(11)).Padding(2, 7).Radius(4).Shrink(1).SingleLine().Tooltip(name).
							Border(1, color).TextColor(color).Background(theme.Mix(t.Background, color, 0.12))
					})
				}
			})
			if v.err != "" {
				ui.Text(c, v.err).TextColor(t.Danger).Selectable()
			}
			if d == nil {
				if v.err == "" {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						turning(c, t.TextMuted)
						ui.Text(c, locales.ReviewLoading()).TextColor(t.TextMuted)
					})
				}
				return
			}
			// With what was written on it showing, what its author wrote
			// is the first of it, below, and the room is left to the talk.
			talking := v.tab == tabTalk && a.Accounts.Comments != nil
			if d.Body != "" && !talking {
				ui.Divider(c) // under what the request is, over what was written of it
				ui.Scroll(c).MaxHeight(fs(200)).FillWidth().Children(func() {
					a.prose(c, d.Body)
				})
			}
			a.pullActions(c, v)
			if !talking {
				a.pullChecks(c, d)
			}
		})
		ui.Divider(c)
		if d != nil && a.Accounts.Comments != nil {
			// What it changes, or what was written on it.
			talk := locales.ReviewTabTalk()
			if n := len(v.talk); n > 0 {
				talk = locales.ReviewTabTalkOf(strconv.Itoa(n))
			}
			ui.Row(c).Padding(8, 12, 0, 12).FillWidth().Children(func() {
				chooseWords(c.Key("pull-tab"), &v.tab, locales.ReviewTabs(), locales.ReviewTabFiles(), talk)
			})
		}
		switch {
		case d == nil:
		case v.tab == tabTalk && a.Accounts.Comments != nil:
			a.talkView(c, v)
		case !v.filesOf:
			ui.Row(c).Gap(8).Padding(12).AlignItems(ui.Center).Children(func() {
				turning(c, t.TextMuted)
				ui.Text(c, locales.ReviewLoadingFiles()).TextColor(t.TextMuted)
			})
		case v.noFiles != "":
			ui.Text(c, locales.ReviewNoFiles(v.noFiles)).TextColor(t.TextMuted).Padding(12)
		default:
			sectionTitle(c, locales.DetailFiles(len(v.files)))
			v.list.Selected = &v.row
			v.list.Label = func(i int) string { return v.files[i].Path }
			a.inList(c).Grow(1).FillWidth().Children(func() {
				ui.List(c.Key("pull-files"), &v.list, len(v.files)).Fill().Padding(0, listInset).Label(locales.DetailFilesLabel()).
					Rows(func(row ui.ListRow) {
						fc := v.files[row.Index]
						said := func() {
							a.linesMark(row.Context, v.linesOn(fc.Path))
							a.keptMark(row.Context, v.keptOn(fc.Path))
						}
						if a.fileLine(row, fc.Status, fc.Path, said).RowClicked() {
							a.openPullFile(v, fc)
						}
					})
			})
		}
	})
	a.mergeAskView(c, v)
}

// pullActions are what can be done with a request, and whether the host
// would merge it.
func (a *App) pullActions(c *ui.Context, v *viewing) {
	t := c.Theme()
	d := v.detail
	open := d.State == "open"
	if open {
		text, color := "", t.TextMuted
		switch {
		case d.Draft:
			// Whatever the host would do with it once it is ready.
			// In the color of the mark that says it is one.
			text, color = locales.ReviewStillDraft(a.pullKind()), t.Warning
		case d.Denied:
			text = locales.ReviewNoRight()
		case d.Merge == forge.MergeReady:
			text, color = locales.ReviewCanMerge(), t.Success
		case d.Merge == forge.MergeConflict:
			text, color = locales.ReviewConflicts(d.Base), t.Danger
		case d.Merge == forge.MergeBlocked:
			text, color = locales.ReviewBlocked(), t.Warning
		}
		if text != "" {
			ui.Text(c, text).FontSize(fs(12)).TextColor(color)
		}
	}
	if v.said != "" {
		ui.Text(c, v.said).FontSize(fs(12)).TextColor(t.Danger).Selectable()
	}
	a.reviewFromAINotes(c, v)
	// Two to a line, each as wide as the other: a button whose words
	// change, as the approval given and taken back, moves none of them.
	ui.Grid(c).Columns(2).Gap(8).FillWidth().Children(func() {
		if open && a.Accounts.Merge != nil && v.merging {
			busyButton(c, "merging", locales.ReviewMerging())
		} else if open && a.Accounts.Merge != nil {
			merge := unless(c, ui.PrimaryButton(c, locales.ReviewMerge()), either(
				why(d.Draft, locales.ReviewStillDraft(a.pullKind())), why(d.Denied, locales.ReviewNoRight()),
				why(d.Merge == forge.MergeConflict, locales.ReviewConflicts(d.Base))))
			// Off, it opens no menu of the ways to.
			ways := merge.PopoverMenuButton
			if merge.off {
				ways = func(func(*ui.Menu), ...ui.PopoverMenuButtonOptions) ui.Element { return merge.Element }
			}
			ways(func(m *ui.Menu) {
				ways := []struct{ how, name string }{
					{forge.ByMerge, locales.ReviewByMerge()}, {forge.BySquash, locales.ReviewBySquash()}, {forge.ByRebase, locales.ReviewByRebase()},
				}
				if a.forge.Kind == forge.GitLab {
					ways = ways[:2] // the project decides the rest
				}
				for _, way := range ways {
					if m.Item(way.name).Chosen() {
						v.asking, v.how = true, way.how
					}
				}
			})
		}
		// What was written on its lines and kept is sent from here, at
		// once: it is of the request, whichever file shows.
		if n := len(v.drafts); n > 0 && open && a.Accounts.Review != nil {
			if v.submitting {
				busyButton(c, "submitting", locales.ReviewSubmitting())
			} else if ui.PrimaryButton(c, locales.ReviewSubmit(strconv.Itoa(n))).Clicked() {
				a.later(func() { a.submitReview(v) })
			}
		}
		if open && a.Accounts.Review != nil {
			a.reviewFromAIButton(c, v)
		}
		// What the account thinks of it is said beside what is done with
		// it, from its files as from what was written on it; given once,
		// it is taken back from where it was given.
		if open && a.Accounts.Say != nil {
			given := slices.ContainsFunc(d.Reviews, func(r forge.Review) bool {
				return r.State == forge.ReviewApproved && a.mine(r.User)
			})
			what, name, off := forge.SayApprove, locales.ReviewApprove(), a.noReview(v)
			if given {
				what, name, off = forge.SayWithdraw, locales.ReviewWithdraw(), ""
			}
			if v.sending == what {
				busyButton(c, "saying-"+what, locales.ReviewSending())
			} else if unless(c, ui.Button(c, name), either(why(v.sending != "", locales.OffBusy()), off)).Clicked() {
				a.later(func() { a.say(v, what) })
			}
		}
		// A draft is made ready, and back, by who may merge it or wrote it.
		if open && a.Accounts.SetDraft != nil && (!d.Denied || a.mine(d.Author)) {
			name := locales.ReviewMakeDraft()
			if d.Draft {
				name = locales.ReviewMarkReady()
			}
			if v.changing {
				busyButton(c, "changing", locales.ReviewChanging())
			} else if unless(c, ui.Button(c, name), why(v.merging, locales.OffBusy())).Clicked() {
				a.later(func() { a.setDraft(v, !d.Draft) })
			}
		}
		if ref := a.pullRef(&v.pull); ref != nil && !ref.Head && !v.pull.Fork {
			name := ref.Name
			if unlessTip(c, ui.Button(c, locales.ReviewCheckout()), locales.MenuCheckout(name), why(a.busy, locales.OffBusy())).Clicked() {
				if ref.Kind == git.Remote {
					a.later(func() { a.checkoutRemote(name) })
				} else {
					a.later(func() { a.checkout(name) })
				}
			}
		}
		if ui.Button(c, locales.ReviewBrowse()).Clicked() {
			a.browse(v.pull.URL)
		}
	})
}

// pullChecks are what ran on the commit of a request, and who approved
// it or wants changes: a line each, whose page a click opens.
func (a *App) pullChecks(c *ui.Context, d *forge.PullDetail) {
	t := c.Theme()
	if len(d.Checks) == 0 && len(d.Reviews) == 0 {
		return
	}
	// Who reviewed it and what was run on it are two things, side by
	// side, each under its name: alone, either has all the width.
	part := func(key, name string, rows func()) {
		ui.Column(c.Key(key)).Grow(1).Shrink(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			// Named, so that the list is not taken for more of what is written.
			ui.Text(c, name).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
			ui.Scroll(c).MaxHeight(fs(132)).FillWidth().Children(func() {
				ui.Column(c).Gap(1).FillWidth().Children(rows)
			})
		})
	}
	ui.Row(c.Key("reviews-checks")).Gap(12).AlignItems(ui.Start).FillWidth().Children(func() {
		if len(d.Reviews) > 0 {
			part("reviews", locales.ReviewReviews(), func() {
				for _, r := range d.Reviews {
					mark, color, text := "✓", t.Success, locales.ReviewApprovedBy(r.User)
					if r.State == forge.ReviewChanges {
						mark, color, text = "±", t.Danger, locales.ReviewChangesBy(r.User)
					}
					ui.Row(c.Key("review "+r.User)).Gap(8).Padding(2, 4).AlignItems(ui.Center).FillWidth().Tooltip(text).Children(func() {
						ui.Text(c, mark).Bold().TextColor(color).Width(fs(12)).Shrink(0).TextAlign(ui.Center)
						ui.Text(c, text).SingleLine().Grow(1).Shrink(1).Basis(0)
					})
				}
			})
		}
		if len(d.Reviews) > 0 && len(d.Checks) > 0 {
			ui.Box(c).Width(1).AlignSelf(ui.Stretch).Shrink(0).Background(t.Border)
		}
		if len(d.Checks) > 0 {
			part("checks", locales.ReviewChecks(), func() {
				for i, ck := range d.Checks {
					mark, color := "•", t.Warning
					switch ck.State {
					case forge.CheckPassed:
						mark, color = "✓", t.Success
					case forge.CheckFailed:
						mark, color = "✕", t.Danger
					case forge.CheckSkipped:
						mark, color = "–", t.TextMuted
					}
					line := ui.Row(c.Key("check "+strconv.Itoa(i))).Gap(8).Padding(2, 4).Radius(4).AlignItems(ui.Center).FillWidth()
					if ck.URL != "" {
						line.Cursor(ui.CursorPointer).Tooltip(locales.ReviewCheckBrowse())
						if line.Hovered() {
							line.Background(theme.Mix(t.Background, t.Text, 0.08))
						}
						if line.Clicked() {
							a.browse(ck.URL)
						}
					}
					line.Children(func() {
						ui.Text(c, mark).Bold().TextColor(color).Width(fs(12)).Shrink(0).TextAlign(ui.Center)
						ui.Text(c, ck.Name).SingleLine().Grow(1).Shrink(1).Basis(0)
					})
				}
			})
		}
	})
}

// mergeAskView asks before a request is merged: on the host, for all to
// see, and not to be taken back from here.
func (a *App) mergeAskView(c *ui.Context, v *viewing) {
	how := map[string]string{
		forge.ByMerge: locales.ReviewByMerge(), forge.BySquash: locales.ReviewBySquash(), forge.ByRebase: locales.ReviewByRebase(),
	}[v.how]
	answer := ui.AlertDialog(c, &v.asking, locales.ReviewMergeAsk(a.pullKind(), strconv.Itoa(v.pull.Number), v.pull.Base),
		locales.ReviewMergeAbout(how, a.forge.Host), locales.DialogCancel(), locales.ReviewMerge())
	if answer == 1 {
		a.later(func() { a.mergePull(v) })
	}
}

// mergePull merges a request on the host, then fetches what that made.
func (a *App) mergePull(v *viewing) {
	acc := a.Accounts
	if acc == nil || acc.Merge == nil || v.merging {
		return
	}
	v.merging, v.said = true, ""
	repo, number, how := a.forge, v.pull.Number, v.how
	a.Go(func() {
		err := acc.Merge(repo, number, how)
		a.Post(func() {
			v.merging = false
			if err != nil {
				v.said = a.forgeFailed(err)
				return
			}
			// The host has a commit more, and a request fewer.
			// The fetch asks for both again; the files it changed stay
			// shown, which are no change any more once they are merged.
			a.fetch()
		})
	})
}

// mine reports whether an account of the host is the one signed in.
func (a *App) mine(login string) bool {
	if a.Accounts == nil || login == "" {
		return false
	}
	return strings.EqualFold(a.account(a.forge.Host).login, login)
}

// setDraft makes the request shown a draft, or ready, on the host, then
// asks the host what it is now.
func (a *App) setDraft(v *viewing, draft bool) {
	acc := a.Accounts
	if acc == nil || acc.SetDraft == nil || v.changing || v.detail == nil {
		return
	}
	v.changing, v.said = true, ""
	repo, d := a.forge, v.detail
	a.Go(func() {
		err := acc.SetDraft(repo, d, draft)
		// What it is now is read before the button is one again: it
		// would offer what was just done.
		var now *forge.PullDetail
		if err == nil && acc.Detail != nil {
			now, _ = acc.Detail(repo, d.Number)
		}
		a.Post(func() {
			v.changing = false
			if err != nil {
				v.said = a.forgeFailed(err)
				return
			}
			if now != nil {
				v.detail, v.pull = now, now.Pull
			}
			// The list says it too.
			a.pullsChanged()
		})
	})
}

// prose shows what somebody wrote of a commit or of a request, as
// Markdown reads: with a new line where they began one, as the hosts
// show it.
func (a *App) prose(c *ui.Context, text string) {
	// A link goes to the browser as every page the app opens does: a page
	// of the web, and nothing else that somebody may have written there.
	a.markdown.OnLink = func(address string) {
		if strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://") {
			a.browse(address)
		}
	}
	markdown.View(c, brokenLines(text), &a.markdown).FillWidth()
}

// brokenLines ends each line of a text as Markdown breaks one: with two
// spaces, but in code between fences, which is shown as it is.
func brokenLines(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	fenced := false
	for i, line := range lines {
		if at := strings.TrimSpace(line); strings.HasPrefix(at, "```") || strings.HasPrefix(at, "~~~") {
			fenced = !fenced
			continue
		}
		if !fenced && strings.TrimSpace(line) != "" && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			lines[i] = strings.TrimRight(line, " ") + "  "
		}
	}
	return strings.Join(lines, "\n")
}

// turning is the icon of Fetch going round, the way its arrows point: what
// the app shows wherever something is under way.
func turning(c *ui.Context, color ui.Color) {
	e := ui.Icon(c, iconFetch).FontSize(fs(14)).TextColor(color)
	e.Rotate(-e.Loop("turn", time.Second, ui.Linear) * 360)
}

// busyButton stands for a button while what it started is under way: it
// turns as the icon of Fetch does, and says what is being done.
func busyButton(c *ui.Context, key, doing string) {
	ui.PrimaryButton(c.Key(key), "").Label(doing).Disabled(true).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			turning(c, c.Theme().AccentText)
			ui.Text(c, doing).SingleLine()
		})
	})
}

// waiting fills a view with what is being read, and the icon that turns.
func waiting(c *ui.Context, text string) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Padding(24).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			turning(c, t.TextMuted)
			ui.Text(c, text).TextColor(t.TextMuted)
		})
	})
}

// A drafting is the dialog that opens a request for a branch.
type drafting struct {
	open    bool
	branch  string
	title   string
	body    *writer
	reading bool // the body shows as it will read, where it is written
	base    string
	bases   []string
	draft   bool
	push    bool // the host has not the branch yet: it is pushed first
	busy    bool
	pushed  bool // while busy: the branch is there, the request is asked for
	err     string
	// A model writing its title and its description: while it does, the
	// way to stop it; what was written before, and whether that can be
	// put back; why it did not come; and that it is of a part of what
	// the branch changes.
	aiWriting  bool
	aiStop     func()
	wasTitle   string
	wasBody    string
	canPutBack bool
	aiErr      string
	aiCut      bool
}

// askPull opens the dialog for a branch: named after its last commit,
// into the branch the others start from. A branch the host has not yet
// is pushed when the request is opened.
func (a *App) askPull(branch string, unpushed bool) {
	// Closed with something written, by a key or a click beside it, and
	// opened for the same branch: as it was left.
	if was := &a.drafting; !was.open && !was.busy && was.branch == branch && was.body != nil && strings.TrimSpace(was.body.text()) != "" {
		was.open, was.push, was.err = true, unpushed, ""
		return
	}
	d := drafting{open: true, branch: branch, title: branch, push: unpushed, bases: a.pullBases(branch), body: newWriter("")}
	// Its last commit: as the repository has it, or else the remote.
	found := false
	for _, ref := range a.refs {
		name := ref.Name
		if ref.Kind == git.Remote {
			_, name, _ = strings.Cut(name, "/")
		} else if ref.Kind != git.Branch {
			continue
		}
		if name != branch || found && ref.Kind == git.Remote {
			continue
		}
		if i, ok := a.rowOf[ref.Hash]; ok {
			d.title, found = a.commits[i].Subject, true
		}
	}
	for _, usual := range []string{"main", "master", "develop"} {
		if d.base == "" && slices.Contains(d.bases, usual) {
			d.base = usual
		}
	}
	if d.base == "" && len(d.bases) > 0 {
		d.base = d.bases[0]
	}
	a.drafting = d
}

// submitPull opens the request on the host, then shows it.
func (a *App) submitPull() {
	d := &a.drafting
	acc := a.Accounts
	if acc == nil || acc.Open == nil || d.busy || strings.TrimSpace(d.title) == "" || d.base == "" {
		return
	}
	d.busy, d.pushed, d.err = true, !d.push, ""
	repo := a.forge
	n := forge.NewPull{Title: strings.TrimSpace(d.title), Body: strings.TrimSpace(d.body.text()), Branch: d.branch, Base: d.base, Draft: d.draft}
	push := d.push
	// Given up and another begun, what is answered is not of the one
	// that is open: it is said beside, and that one left as it is.
	body := d.body
	mine := func() bool { return a.drafting.body == body }
	a.Go(func() {
		if push {
			if err := a.repo.Aside().PushNew(n.Branch); err != nil {
				a.Post(func() {
					if !mine() {
						a.notice = a.explain(err)
						return
					}
					d := &a.drafting
					d.busy, d.err = false, a.explain(err)
				})
				return
			}
			a.Post(func() {
				if mine() {
					a.drafting.pushed = true
				}
			})
		}
		made, err := acc.Open(repo, n)
		a.Post(func() {
			if push {
				a.Load()
			}
			if !mine() {
				if err != nil {
					a.notice = a.forgeFailed(err)
					return
				}
				a.pulls = append([]forge.Pull{*made}, a.pulls...)
				a.setRefs(a.refs)
				a.pullsChanged()
				return
			}
			d := &a.drafting
			d.busy = false
			if push {
				d.push = false // it is there now, whatever the host says next
			}
			if err != nil {
				d.err = a.forgeFailed(err)
				return
			}
			*d = drafting{} // opened: what was written is the request's now
			// It shows at once, then the host says what it has now: the
			// list the app had may be of a while ago.
			a.pulls = append([]forge.Pull{*made}, a.pulls...)
			a.setRefs(a.refs)
			a.pullsChanged()
			a.showPull(made)
		})
	})
}

func (a *App) draftView(c *ui.Context) {
	d := &a.drafting
	ui.Modal(c, &d.open, func() {
		t := c.Theme()
		kind := a.pullKind()
		ui.Column(c).Gap(12).Width(fs(560)).Label(locales.DraftTitle(kind, d.branch)).Children(func() {
			ui.Text(c, locales.DraftTitle(kind, d.branch)).FontSize(fs(15)).Bold()
			setting(c, locales.DraftInto(), func() {
				ui.Select(c, &d.base, d.bases).Label(locales.DraftInto()).Width(fs(240)).Disabled(d.busy)
			})
			setting(c, locales.DraftName(), func() {
				ui.TextInput(c, &d.title).Label(locales.DraftName()).AutoFocus().Disabled(d.busy).FillWidth()
			})
			setting(c, locales.DraftBody(), func() {
				// Made higher by the bar under it: the dialog grows with it.
				high := a.bodyHigh
				if high == 0 {
					high = fs(150)
				}
				a.writerView(c, "body", d.body, locales.DraftBodyHint(), d.busy, high, &d.reading)
				a.grip(c, "body-grip", &a.bodyHigh, fs(150), 1)
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Checkbox(c, &d.draft, locales.DraftAsDraft()).Disabled(d.busy)
					ui.Spacer(c)
					a.pullFromAI(c)
				})
				a.pullFromAINotes(c)
			})
			if d.push {
				ui.Text(c, locales.DraftPush(d.branch, kind)).FontSize(fs(12)).TextColor(t.TextMuted)
			}
			if d.err != "" {
				ui.Text(c, d.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					// Given up, where a key or a click beside it only
					// closes it: what was written is too.
					if d.open = false; !d.busy {
						if d.aiStop != nil {
							d.aiStop() // a model asked to write it is asked no more
						}
						d.body, d.title = newWriter(""), ""
					}
				}
				if d.busy && !d.pushed {
					busyButton(c, "opening", locales.Pushing())
				} else if d.busy {
					busyButton(c, "opening", locales.DraftOpening(kind))
				} else if unless(c, ui.PrimaryButton(c, locales.DraftOpen(kind)), either(why(d.aiWriting, locales.OffBusy()), either(why(strings.TrimSpace(d.title) == "", locales.OffNoTitle()), why(d.base == "", locales.OffNoBase())))).Clicked() {
					a.later(a.submitPull)
				}
			})
		})
	})
}
