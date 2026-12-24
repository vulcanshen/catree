package app

import (
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// later runs fn once the view is built: what a menu or a click chose
// while the rows were building changes the rows, so it waits for them.
func (a *App) later(fn func()) { a.pending = append(a.pending, fn) }

func (a *App) runPending() {
	for len(a.pending) > 0 {
		fn := a.pending[0]
		a.pending = a.pending[1:]
		fn()
	}
}

// operate runs an operation that moves refs, kept in the log to undo,
// then reads the repository again. What git says when it refuses shows in
// the toolbar. Keep is the commit to select after, HEAD when "".
func (a *App) operate(kind, label, keep string, do func() error) {
	if a.busy {
		return
	}
	a.busy = true
	// What was said of who answered last is of before this.
	a.aiSwitched = ""
	repo := a.repo
	repo.LetNetwork()
	a.Go(func() {
		err := a.record(kind, label, do)
		a.Post(func() {
			repo.LetNetwork() // what was given up is over
			a.busy, a.working, a.workingOn, a.progress, a.stopping = false, "", "", "", false
			a.reload(keep)
			// Given up by the user, it did not fail.
			if err != nil && !errors.Is(err, git.ErrStopped) && !errors.Is(err, errAsked) {
				a.notice = a.explain(err)
				a.failed(kindOf(kind), err, a.notice)
			}
		})
	})
}

// errAsked is what an operation ends with when it did nothing but ask
// the user how to go on: it is no step, and it did not fail.
var errAsked = errors.New("asked how to go on")

// chosenHash is the commit selected, "" for none or the uncommitted
// changes.
func (a *App) chosenHash() string {
	if c := a.commitAt(a.chosen); c != nil {
		return c.Hash
	}
	return ""
}

func (a *App) checkout(branch string) {
	if !a.settled() {
		return
	}
	a.operate("checkout", branch, "", func() error { return a.repo.Checkout(branch) })
}

func (a *App) checkoutCommit(hash string) {
	if !a.settled() {
		return
	}
	a.operate("checkout", hash[:7], "", func() error { return a.repo.CheckoutCommit(hash) })
}

// deleteBranch deletes a branch, asking first when it has commits that
// are on nothing else, which would leave the graph with it. Whether it
// has not known, it is left: git deletes it merged or not.
func (a *App) deleteBranch(name string) {
	a.Go(func() {
		only, err := a.repo.OnlyOn(name)
		a.Post(func() {
			if err != nil {
				a.notice = a.explain(err)
				a.failed(kindOf("delete branch"), err, a.notice)
				return
			}
			if only > 0 {
				a.deleting = deletion{open: true, branch: name, commits: only}
				return
			}
			a.reallyDelete(name)
		})
	})
}

func (a *App) reallyDelete(name string) {
	a.operate("delete branch", name, a.chosenHash(), func() error { return a.repo.DeleteBranch(name) })
}

// A deletion asks whether to delete a branch that alone has commits.
type deletion struct {
	open    bool
	branch  string
	commits int
}

func (a *App) deletionView(c *ui.Context) {
	d := &a.deleting
	answer := ui.AlertDialog(c, &d.open, locales.DeleteAskTitle(d.branch), locales.DeleteAskMessage(d.commits),
		locales.DialogCancel(), locales.DeleteAskConfirm())
	if answer == 1 {
		name := d.branch
		a.later(func() { a.reallyDelete(name) })
	}
}

func (a *App) checkoutRemote(remoteBranch string) {
	if !a.settled() {
		return
	}
	_, local, _ := strings.Cut(remoteBranch, "/")
	a.operate("checkout", local, "", func() error {
		_, err := a.repo.CheckoutRemote(remoteBranch)
		return err
	})
}

// merge merges a branch into the one checked out.
func (a *App) merge(name string) {
	if !a.settled() {
		return
	}
	a.operate("merge", name, "", func() error { return stopped(a.repo.Merge(name)) })
}

// cherryPick commits a commit's changes again on what is checked out,
// and revert commits their opposite.
func (a *App) cherryPick(cm git.Commit) {
	if !a.settled() {
		return
	}
	a.operate("cherry-pick", cm.Subject, "", func() error {
		return stopped(a.repo.CherryPick(cm.Hash))
	})
}

func (a *App) revert(cm git.Commit) {
	if !a.settled() {
		return
	}
	a.operate("revert", cm.Subject, "", func() error {
		return stopped(a.repo.Revert(cm.Hash))
	})
}

// stopped lets an operation stop at conflicts without that being an
// error: the row of the changes then shows them, to resolve.
func stopped(err error) error {
	if errors.Is(err, git.ErrConflicts) {
		return nil
	}
	return err
}

// current is the branch checked out, "" when HEAD is detached.
func (a *App) current() string {
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Head {
			return ref.Name
		}
	}
	return ""
}

// mergeItem is the menu item that merges a branch into the one checked
// out, when there is one, and it is another.
func (a *App) mergeItem(m *ui.Menu, name string) {
	into := a.current()
	if into == "" || into == name || a.doing.Kind != "" {
		return
	}
	if m.Item(locales.MenuMerge(name, into)).Chosen() {
		a.later(func() { a.merge(name) })
	}
	a.rebaseItem(m, name)
}

func (a *App) deleteTag(name string) {
	a.operate("delete tag", name, a.chosenHash(), func() error { return a.repo.DeleteTag(name) })
}

// A branchDialog asks for the name of a branch or a tag to create at a
// commit, or the new name of a branch.
type branchDialog struct {
	open     bool
	rename   string // the branch to rename, "" to create one
	tag      bool   // create a tag, not a branch
	at       string // the commit to create it at
	name     string
	message  string // of a tag: with one, it is annotated
	checkout bool
	err      string
	// A model being asked for the name, and the way to stop it.
	aiAsking bool
	aiStop   func()
}

func (a *App) askNewTag(at string) {
	a.dialog = branchDialog{open: true, tag: true, at: at}
}

func (a *App) askNewBranch(at string) {
	a.dialog = branchDialog{open: true, at: at, checkout: true}
}

func (a *App) askRename(branch string) {
	a.dialog = branchDialog{open: true, rename: branch, name: branch}
}

// submitBranch does what the dialog asks, or says why its name won't do.
func (a *App) submitBranch() {
	d := &a.dialog
	if a.busy {
		return // under way, nothing would be done of it: it stays to be said
	}
	name := strings.TrimSpace(d.name)
	if name == d.rename && name != "" {
		d.open = false
		return
	}
	if d.tag {
		if !a.repo.ValidTagName(name) {
			d.err = locales.TagNameInvalid()
			return
		}
		for _, ref := range a.refs {
			if ref.Kind == git.Tag && ref.Name == name {
				d.err = locales.TagNameTaken()
				return
			}
		}
		d.open = false
		at, message := d.at, d.message
		a.operate("create tag", name, at, func() error { return a.repo.CreateTag(name, at, message) })
		return
	}
	if !a.repo.ValidBranchName(name) {
		d.err = locales.BranchNameInvalid()
		return
	}
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && ref.Name == name {
			d.err = locales.BranchNameTaken()
			return
		}
	}
	d.open = false
	if from := d.rename; from != "" {
		a.operate("rename branch", from+" → "+name, a.chosenHash(), func() error { return a.repo.RenameBranch(from, name) })
		return
	}
	if d.checkout && !a.settled() {
		d.open = false
		return
	}
	at, checkout, keep := d.at, d.checkout, ""
	if !checkout {
		keep = at
	}
	a.operate("create branch", name, keep, func() error { return a.repo.CreateBranch(name, at, checkout) })
}

func (a *App) branchDialogView(c *ui.Context) {
	d := &a.dialog
	ui.Modal(c, &d.open, func() {
		title, action, name := locales.BranchCreateTitle(), locales.BranchCreate(), locales.BranchName()
		switch {
		case d.rename != "":
			title, action = locales.BranchRenameTitle(d.rename), locales.BranchRename()
		case d.tag:
			title, name = locales.TagCreateTitle(), locales.TagName()
		}
		ui.Column(c).Gap(12).Width(fs(360)).Children(func() {
			ui.Text(c, title).FontSize(fs(15)).Bold()
			if ui.TextInput(c, &d.name).Placeholder(name).Label(name).AutoFocus().FillWidth().Submitted() {
				a.later(a.submitBranch)
			}
			switch {
			case d.tag:
				ui.TextArea(c, &d.message).Placeholder(locales.TagMessage()).Label(locales.TagMessage()).Height(72).FillWidth()
			case d.rename == "":
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Checkbox(c, &d.checkout, locales.BranchCreateCheckout())
					ui.Spacer(c)
					a.nameFromAI(c)
				})
			}
			if d.err != "" {
				ui.Text(c, d.err).FontSize(fs(12)).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					d.open = false
				}
				if unless(c, ui.PrimaryButton(c, action), why(strings.TrimSpace(d.name) == "", locales.OffNoName())).Clicked() {
					a.later(a.submitBranch)
				}
			})
		})
	})
}

// branchMenu is the menu of a local branch, in the sidebar and on its
// label in the graph.
func (a *App) branchMenu(m *ui.Menu, ref git.Ref) {
	name := ref.Name
	if unlessItem(m.Item(locales.MenuCheckout(name)), why(ref.Head, locales.OffCheckedOut())).Chosen() {
		a.later(func() { a.checkout(name) })
	}
	// Of this branch alone, checked out or not.
	pull := m.Item(locales.MenuPull(name))
	if files := a.clash[name]; len(files) > 0 {
		pull.Tooltip(locales.ClashWarning(clashFiles(files))) // said where it is asked for
	}
	if unlessItem(pull, either(why(ref.Upstream == "", locales.OffNoUpstream()), why(a.busy, locales.OffBusy()))).Chosen() {
		a.later(func() { a.pullBranch(ref) })
	}
	if unlessItem(m.Item(locales.MenuPush(name)), why(a.busy, locales.OffBusy())).Chosen() {
		a.later(func() { a.pushBranch(ref) })
	}
	m.Separator()
	if m.Item(locales.MenuRename()).Chosen() {
		a.later(func() { a.askRename(name) })
	}
	if m.Item(locales.MenuNewWorktree()).Chosen() {
		a.later(func() { a.askNewWorktree(name) })
	}
	a.mergeItem(m, name)
	a.pullItems(m, ref)
	m.Separator()
	if unlessItem(m.Item(locales.MenuDelete(name)), why(ref.Head, locales.OffDeleteHead())).Chosen() {
		a.later(func() { a.deleteBranch(name) })
	}
}

// remoteMenu is the menu of a remote's branch.
func (a *App) remoteMenu(m *ui.Menu, ref git.Ref) {
	if name := ref.Name; m.Item(locales.MenuCheckout(name)).Chosen() {
		a.later(func() { a.checkoutRemote(name) })
	}
	a.mergeItem(m, ref.Name)
	a.pullItems(m, ref)
}

// tagMenu is the menu of a tag.
func (a *App) tagMenu(m *ui.Menu, ref git.Ref) {
	name := ref.Name
	if m.Item(locales.MenuDelete(name)).Chosen() {
		a.later(func() { a.deleteTag(name) })
	}
	// What was done since it: what release notes are written of.
	if a.aiShown() {
		if a.aiItem(m, locales.MenuSummarizeSince(), why(len(a.since(name)) == 0, locales.OffNothingSince())) {
			a.later(func() { a.askSummarySince(name) })
		}
	}
}

// refMenu gives the element of a ref its menu, and checks out a branch,
// a remote's too, at a double click. Where the ref is on something that
// has a menu of its own, as on a commit's row in the graph, more adds
// that menu under the ref's.
func (a *App) refMenu(e ui.Element, ref git.Ref, more ...func(m *ui.Menu)) {
	with := func(menu func(m *ui.Menu, ref git.Ref)) {
		e.ContextMenu(func(m *ui.Menu) {
			menu(m, ref)
			if ref.Kind != git.Stash {
				a.graphItems(m, ref)
			}
			for _, add := range more {
				m.Separator()
				add(m)
			}
		})
	}
	switch ref.Kind {
	case git.Branch:
		with(a.branchMenu)
		if e.RowDoubleClicked() && !ref.Head {
			a.later(func() { a.checkout(ref.Name) })
		}
	case git.Remote:
		with(a.remoteMenu)
		if e.RowDoubleClicked() {
			a.later(func() { a.checkoutRemote(ref.Name) })
		}
	case git.Tag:
		with(a.tagMenu)
	case git.Stash:
		with(a.stashMenu)
	}
}

// commitsMenu is the menu of several commits chosen in the graph: what is
// done with them together.
func (a *App) commitsMenu(m *ui.Menu, hashes []string) {
	in := 0
	for _, hash := range hashes {
		if a.comparing(hash) {
			in++
		}
	}
	if n := len(hashes) - in; n > 0 && m.Item(locales.MenuCompareAddMany(n)).Chosen() {
		a.later(func() { a.compareMany(hashes, true) })
	}
	if in > 0 && m.Item(locales.MenuCompareRemoveMany(in)).Chosen() {
		a.later(func() { a.compareMany(hashes, false) })
	}
	if a.aiShown() {
		m.Separator()
		if a.aiItem(m, locales.MenuSummarizeMany(len(hashes)), "") {
			a.later(func() { a.askSummary(hashes) })
		}
	}
}

// graphItems are the items of a ref's menu that say whether the graph
// shows its line: left out, or alone.
func (a *App) graphItems(m *ui.Menu, ref git.Ref) {
	m.Separator()
	key := ref.Full()
	if a.hidden[key] {
		if m.Item(locales.MenuUnhide()).Chosen() {
			a.later(func() { a.hide(ref, false) })
		}
	} else if m.Item(locales.MenuHide()).Chosen() {
		a.later(func() { a.hide(ref, true) })
	}
	solo, unsolo := locales.MenuSolo(), locales.MenuUnsolo()
	if ref.Kind == git.Tag {
		solo, unsolo = locales.MenuSoloTag(), locales.MenuUnsoloTag()
	}
	if a.solo[key] {
		if m.Item(unsolo).Chosen() {
			a.later(func() { a.alone(ref, false) })
		}
	} else if m.Item(solo).Chosen() {
		a.later(func() { a.alone(ref, true) })
	}
}

// commitMenu is the menu of a commit's row in the graph: what is done
// with the commit alone. What is done with a ref on it is in the menu of
// the ref's label, over this one.
func (a *App) commitMenu(c *ui.Context, m *ui.Menu, cm *git.Commit) {
	hash := cm.Hash
	if m.Item(locales.MenuCheckoutCommit()).Chosen() {
		a.later(func() { a.checkoutCommit(hash) })
	}
	if hash == a.head && a.doing.Kind == "" {
		if m.Item(locales.MenuReword()).Chosen() {
			a.later(a.askReword)
		}
	}
	// Picked to be seen beside others, on the screen that compares them.
	if a.comparing(hash) {
		if m.Item(locales.MenuCompareRemove()).Chosen() {
			a.later(func() { a.compareAdd(hash) })
		}
	} else if m.Item(locales.MenuCompareAdd()).Chosen() {
		a.later(func() { a.compareAdd(hash) })
	}
	// A merge has no one change to pick or to revert.
	one, picked := len(cm.Parents) < 2, *cm
	if unlessItem(m.Item(locales.MenuCherryPick()), either(why(!one, locales.OffMergeCommit()), why(hash == a.head, locales.OffIsHead()))).Chosen() {
		a.later(func() { a.cherryPick(picked) })
	}
	if unlessItem(m.Item(locales.MenuRevert()), why(!one, locales.OffMergeCommit())).Chosen() {
		a.later(func() { a.revert(picked) })
	}
	a.resetMenu(m, picked)
	a.reworkItem(m, hash)
	m.Separator()
	if m.Item(locales.MenuCreateBranch()).Chosen() {
		a.later(func() { a.askNewBranch(hash) })
	}
	if m.Item(locales.MenuCreateTag()).Chosen() {
		a.later(func() { a.askNewTag(hash) })
	}
	m.Separator()
	if m.Item(locales.MenuCopySHA()).Chosen() {
		c.WriteClipboard(hash)
	}
}
