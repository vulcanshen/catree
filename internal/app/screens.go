package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// What shows in place of the graph, by a button of the toolbar.
const (
	screenPulls  = "pulls"  // the requests to merge that are open
	screenReflog = "reflog" // where HEAD has been
)

// show shows a screen in place of the graph, or the graph again when
// the screen shows already.
func (a *App) show(screen string) {
	a.closeDiff()
	// The right panel is of the screen that shows: what was looked at in
	// the one left is not carried to the next, which starts with nothing
	// chosen, and the graph shows again what is chosen in it.
	a.view(nil)
	a.peek = ""
	defer a.showDetail()
	if a.screen == screen {
		a.screen = ""
		return
	}
	a.screen = screen
	switch screen {
	case screenPulls:
		a.pullList, a.pullAt = ui.ListState{}, -1
		a.pullsChanged() // asked again: the user looks at them now
		// Those open no longer are read anew as well, when they show.
		a.past, a.pastOf = [2]past{}, a.pastOf+1
		a.loadPast()
	case screenReflog:
		a.reflogList, a.reflogAt = ui.ListState{}, -1
		a.loadReflog()
	case screenCompare:
		a.loadCompare()
	}
}

// pullsName is what the requests are called on the toolbar: as the host
// of the repository calls them, or both names without one.
func (a *App) pullsName() string {
	if a.forge.Host == "" {
		return "PR/MR"
	}
	return a.pullKind()
}

// pullsButton is the name with how many are open, when there are any.
func (a *App) pullsButton() string {
	if len(a.pulls) == 0 {
		return a.pullsName()
	}
	return a.pullsName() + " (" + strconv.Itoa(len(a.pulls)) + ")"
}

// screenBar is the bar over a screen: the way back to the graph, and
// what the screen is of.
func (a *App) screenBar(c *ui.Context, title, about string, more func()) {
	ui.Row(c).Padding(6, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
		a.sideButton(c)
		if ui.Button(c, a.backWord()).Clicked() {
			a.later(func() { a.screen = "" })
		}
		ui.Column(c).Grow(1).Shrink(1).Children(func() {
			ui.Text(c, title).Bold().MaxLines(1)
			if about != "" {
				ui.Text(c, about).FontSize(fs(12)).TextColor(c.Theme().TextMuted).MaxLines(1)
			}
		})
		if more != nil {
			more()
		}
	})
	ui.Divider(c)
}

// pullsView lists the requests to merge that are open on the host.
func (a *App) pullsView(c *ui.Context) {
	t := c.Theme()
	kind := a.pullsName()
	about := ""
	if a.forge.Host != "" {
		about = a.forge.Host + "/" + a.forge.Path()
	}
	ui.Column(c).Fill().Children(func() {
		shown := a.pullsShown()
		title := locales.SidebarPulls(kind)
		switch a.pullsTab {
		case pullsMerged:
			title = locales.PullsTitleMerged(kind)
		case pullsClosed:
			title = locales.PullsTitleClosed(kind)
		}
		a.screenBar(c, title, about, func() {
			// Which of them: those open, or those that are no longer.
			if a.Accounts != nil && a.Accounts.Past != nil && a.forge.Host != "" {
				if chooseWords(c.Key("pulls-tab"), &a.pullsTab, locales.PullsTabs(kind), locales.ReviewOpen(), locales.ReviewMerged(), locales.ReviewClosed()) {
					a.later(func() {
						a.pullList, a.pullAt = ui.ListState{}, -1
						a.view(nil)
						a.loadPast()
					})
				}
			}
			// The search is there whether or not any is read yet: it does not
			// come and go as they are.
			if a.forge.Host != "" {
				a.finderField(c, &a.pullFind, "find-pulls", locales.PullsFind(kind), a.pullsFound, a.pullAt, func(row int) {
					a.pullAt = row
					a.pullFind.goTo(&a.pullList, a.pullsFound(), row)
				})
			}
			// One for the branch checked out, when it has none.
			for _, ref := range a.refs {
				if ref.Kind != git.Branch || !ref.Head || a.pullOf(ref) != nil || a.Accounts == nil || a.Accounts.Open == nil {
					continue
				}
				if name, unpushed, ok := a.canOpenPull(ref); ok {
					if ui.Button(c, locales.MenuPullNew(kind, name)).Shrink(0).Clicked() {
						a.later(func() { a.askPull(name, unpushed) })
					}
				}
			}
		})
		// Others may have been chosen in the bar just now: those found are
		// told of them already, and the rows must be of the same.
		shown = a.pullsShown()
		if a.forge.Host == "" {
			message(c, locales.PullsNoHost(), t.TextMuted)
			return
		}
		if a.signedOut() {
			// Signed out, a repository anyone may read still shows its own.
			ui.Row(c).Padding(8, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, locales.SidebarSignInTooltip(kind)).TextColor(t.TextMuted).Grow(1).Shrink(1).Basis(0)
				if ui.PrimaryButton(c, locales.SidebarSignIn(a.forge.Host)).Shrink(0).Clicked() {
					a.settingsUI, a.settingsTab = true, settingsAccounts
				}
			})
			ui.Divider(c)
		}
		// Of those open no longer, a page of the host is read at a time:
		// the next when the last of them shows.
		var old *past
		if a.pullsTab != pullsOpen {
			old = &a.past[a.pullsTab-1]
		}
		switch {
		case old != nil && old.err != nil && len(shown) == 0:
			message(c, a.forgeError(old.err), t.Danger)
			return
		case old != nil && len(shown) == 0 && (old.asking || !old.asked):
			waiting(c, locales.PullsLoadingPast(kind))
			return
		case old != nil && len(shown) == 0 && a.pullsTab == pullsMerged:
			message(c, locales.PullsNoneMerged(kind), t.TextMuted)
			return
		case old != nil && len(shown) == 0:
			message(c, locales.PullsNoneClosed(kind), t.TextMuted)
			return
		case len(shown) == 0 && (a.pullsAsking || a.pullsAt.IsZero()) && !a.signedOut():
			waiting(c, locales.PullsLoading(kind))
			return
		case len(shown) == 0:
			message(c, locales.PullsNone(kind), t.TextMuted)
			return
		}
		rows, real, took := a.pullFind.show(&a.pullList, &a.pullAt, a.pullsFound(), len(shown))
		if rows == 0 {
			message(c, locales.FindNone(), t.TextMuted)
			return
		}
		a.inList(c).Grow(1).FillWidth().Children(func() {
			a.pullList.Key = func(i int) any { return shown[real(i)].Number }
			a.pullList.Label = func(i int) string { return shown[real(i)].Title }
			list := ui.List(c.Key("pulls"), &a.pullList, rows).Fill().Padding(2, listInset).Label(locales.SidebarPulls(kind))
			took()
			width := a.widthOf(c, list, "pulls")
			list.Rows(func(row ui.ListRow) {
				at := real(row.Index)
				a.pullRow(row, &shown[at], width)
				if old != nil && at == len(shown)-1 && old.more && !old.asking {
					a.later(a.loadPast)
				}
			})
		})
	})
}

// pullsFound are the requests that have what is searched for: in their
// number, their title, their branches, who asks, or what they are.
func (a *App) pullsFound() []int {
	words := a.pullFind.words()
	var rows []int
	for i, p := range a.pullsShown() {
		// What it is can be searched for too, as its row says it.
		is := locales.ReviewOpen()
		switch {
		case p.State == forge.Merged:
			is = locales.ReviewMerged()
		case p.State == forge.Closed:
			is = locales.ReviewClosed()
		case p.Draft:
			is = locales.ReviewDraft()
		}
		if p.Fork {
			is += " " + locales.PullFork()
		}
		if words != "" && has(words, "#"+strconv.Itoa(p.Number), p.Title, p.Branch, p.Base, p.Author, is) {
			rows = append(rows, i)
		}
	}
	return rows
}

// reflogFound are the places HEAD has been that have what is searched
// for: in what git noted, their number, or at the start of their commit.
func (a *App) reflogFound() []int {
	words := a.reflogFind.words()
	var rows []int
	for i, e := range a.reflog {
		if words != "" && (has(words, e.Selector, e.Said) || strings.HasPrefix(e.Hash, words)) {
			rows = append(rows, i)
		}
	}
	return rows
}

// loadReflog reads where HEAD has been.
func (a *App) loadReflog() {
	a.Go(func() {
		entries, err := a.repo.Reflog()
		a.Post(func() { a.reflog, a.reflogErr, a.reflogRead = entries, err, true })
	})
}

// lookAt shows a commit in the right panel: chosen in the graph too
// when the graph has it, which what was reset away from is not in.
func (a *App) lookAt(hash string) {
	a.view(nil)
	a.peek = hash
	if i, ok := a.rowOf[hash]; ok {
		a.choose(i + a.offset())
	}
	a.showDetail()
}

// reflogView lists where HEAD has been, newest first: what a reset or a
// rebase left behind is found here, and gone back to.
func (a *App) reflogView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		a.screenBar(c, locales.ReflogTitle(), locales.ReflogAbout(), func() {
			if len(a.reflog) > 0 {
				a.finderField(c, &a.reflogFind, "find-reflog", locales.ReflogFind(), a.reflogFound, a.reflogAt, func(row int) {
					a.reflogAt = row
					a.reflogFind.goTo(&a.reflogList, a.reflogFound(), row)
					a.lookAt(a.reflog[row].Hash)
				})
			}
		})
		switch {
		case a.reflogErr != nil:
			message(c, a.reflogErr.Error(), t.Danger)
			return
		case !a.reflogRead:
			waiting(c, locales.ReflogLoading())
			return
		case len(a.reflog) == 0:
			message(c, locales.ReflogNone(), t.TextMuted)
			return
		}
		rows, real, took := a.reflogFind.show(&a.reflogList, &a.reflogAt, a.reflogFound(), len(a.reflog))
		if rows == 0 {
			message(c, locales.FindNone(), t.TextMuted)
			return
		}
		a.inList(c).Grow(1).FillWidth().Children(func() {
			a.reflogList.Label = func(i int) string { return a.reflog[real(i)].Said }
			list := ui.List(c.Key("reflog"), &a.reflogList, rows).Fill().Padding(2, listInset).Label(locales.ReflogTitle())
			moved := took()
			width := a.widthOf(c, list, "reflog")
			_, date, _ := columns(width)
			list.Rows(func(row ui.ListRow) {
				rc, e := row.Context, a.reflog[real(row.Index)]
				// Of the list, whose row chosen has its own colors.
				lt := rc.Theme()
				muted := lt.TextMuted
				if row.Selected() {
					muted = lt.AccentText
				}
				line := ui.Row(rc).Height(rowH()).Padding(0, 12).Gap(8).AlignItems(ui.Center)
				if w := width - 2*listInset; w > 0 {
					line.Width(w)
				}
				// What was done, then what git noted of it.
				did, rest, _ := strings.Cut(e.Said, ": ")
				words, swell := a.reflogFind.words(), a.reflogFind.swell(rc, row.Selected())
				line.Children(func() {
					found(rc, e.Selector, words, false, swell).Font(mono()).FontSize(fs(12)).TextColor(muted).Width(fs(92)).Shrink(0).SingleLine()
					found(rc, did, words, false, swell).Bold().Shrink(0).SingleLine()
					found(rc, rest, words, false, swell).Basis(0).Grow(1).Shrink(1).SingleLine()
					if date && !e.When.IsZero() {
						ui.Text(rc, e.When.Format("2006-01-02 15:04")).Width(fs(124)).Shrink(0).SingleLine().TextColor(muted)
					}
					found(rc, e.Hash[:7], words, true, swell).Font(mono()).FontSize(fs(12)).Width(fs(64)).Shrink(0).SingleLine().TextColor(muted)
				})
				hash := e.Hash
				line.ContextMenu(func(m *ui.Menu) {
					if _, ok := a.rowOf[hash]; ok && m.Item(locales.MenuShowInGraph()).Chosen() {
						a.later(func() { a.screen = ""; a.reveal(hash) })
					}
					if m.Item(locales.MenuCheckoutCommit()).Chosen() {
						a.later(func() { a.checkoutCommit(hash) })
					}
					a.resetMenu(m, git.Commit{Hash: hash, Subject: e.Said})
					m.Separator()
					if m.Item(locales.MenuCreateBranch()).Chosen() {
						a.later(func() { a.askNewBranch(hash) })
					}
					m.Separator()
					if m.Item(locales.MenuCopySHA()).Chosen() {
						rc.WriteClipboard(hash)
					}
				})
			})
			if (list.Changed() || moved) && a.reflogAt >= 0 && a.reflogAt < len(a.reflog) {
				hash := a.reflog[a.reflogAt].Hash
				a.later(func() { a.lookAt(hash) })
			}
		})
	})
}
