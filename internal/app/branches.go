package app

import (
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
	a.Go(func() {
		err := a.record(kind, label, do)
		a.Post(func() {
			a.busy = false
			a.reload(keep)
			if err != nil {
				a.notice = err.Error()
			}
		})
	})
}

// chosenHash is the commit selected, "" for none or the uncommitted
// changes.
func (a *App) chosenHash() string {
	if c := a.commitAt(a.chosen); c != nil {
		return c.Hash
	}
	return ""
}

func (a *App) checkout(branch string) {
	a.operate("checkout", branch, "", func() error { return a.repo.Checkout(branch) })
}

func (a *App) checkoutCommit(hash string) {
	a.operate("checkout", hash[:7], "", func() error { return a.repo.CheckoutCommit(hash) })
}

// deleteBranch deletes a branch, asking first when it has commits that
// are on nothing else, which would leave the graph with it.
func (a *App) deleteBranch(name string) {
	a.Go(func() {
		only, err := a.repo.OnlyOn(name)
		a.Post(func() {
			if err == nil && only > 0 {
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

// A branchDialog asks for the name of a branch to create at a commit, or
// the new name of one.
type branchDialog struct {
	open     bool
	rename   string // the branch to rename, "" to create one
	at       string // the commit to create it at
	name     string
	checkout bool
	err      string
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
	name := strings.TrimSpace(d.name)
	if name == d.rename && name != "" {
		d.open = false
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
	at, checkout, keep := d.at, d.checkout, ""
	if !checkout {
		keep = at
	}
	a.operate("create branch", name, keep, func() error { return a.repo.CreateBranch(name, at, checkout) })
}

func (a *App) branchDialogView(c *ui.Context) {
	d := &a.dialog
	ui.Modal(c, &d.open, func() {
		title, action := locales.BranchCreateTitle(), locales.BranchCreate()
		if d.rename != "" {
			title, action = locales.BranchRenameTitle(d.rename), locales.BranchRename()
		}
		ui.Column(c).Gap(12).Width(360).Children(func() {
			ui.Text(c, title).FontSize(15).Bold()
			if ui.TextInput(c, &d.name).Placeholder(locales.BranchName()).Label(locales.BranchName()).AutoFocus().FillWidth().Submitted() {
				a.later(a.submitBranch)
			}
			if d.rename == "" {
				ui.Checkbox(c, &d.checkout, locales.BranchCreateCheckout())
			}
			if d.err != "" {
				ui.Text(c, d.err).FontSize(12).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					d.open = false
				}
				if ui.PrimaryButton(c, action).Disabled(strings.TrimSpace(d.name) == "").Clicked() {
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
	if m.Item(locales.MenuCheckout(name)).Disabled(ref.Head).Chosen() {
		a.later(func() { a.checkout(name) })
	}
	if m.Item(locales.MenuRename()).Chosen() {
		a.later(func() { a.askRename(name) })
	}
	m.Separator()
	if m.Item(locales.MenuDelete(name)).Disabled(ref.Head).Chosen() {
		a.later(func() { a.deleteBranch(name) })
	}
}

// commitMenu is the menu of a commit's row in the graph.
func (a *App) commitMenu(m *ui.Menu, cm *git.Commit) {
	hash := cm.Hash
	for _, ref := range a.refsAt[hash] {
		if ref.Kind == git.Branch && !ref.Head {
			if name := ref.Name; m.Item(locales.MenuCheckout(name)).Chosen() {
				a.later(func() { a.checkout(name) })
			}
		}
	}
	if m.Item(locales.MenuCheckoutCommit()).Chosen() {
		a.later(func() { a.checkoutCommit(hash) })
	}
	m.Separator()
	if m.Item(locales.MenuCreateBranch()).Chosen() {
		a.later(func() { a.askNewBranch(hash) })
	}
}
