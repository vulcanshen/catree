package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// reset moves the branch checked out to a commit, in git's mode: soft,
// mixed or hard. A hard reset over changes not committed asks first,
// though undo brings them back with the branch: not for ever.
func (a *App) reset(mode string, cm git.Commit) {
	if mode == "hard" && len(a.status) > 0 {
		a.resetting = hardReset{open: true, commit: cm}
		return
	}
	a.reallyReset(mode, cm)
}

func (a *App) reallyReset(mode string, cm git.Commit) {
	if !a.settled() {
		return
	}
	if mode == "hard" && a.ops != nil {
		// The log's own, which keeps what the reset throws away.
		a.operate("", "", "", func() error { return a.ops.HardReset(cm.Hash[:7], cm.Hash) })
		return
	}
	a.operate("reset "+mode, cm.Hash[:7], "", func() error { return a.repo.Reset(mode, cm.Hash) })
}

// A hardReset asks whether to reset over uncommitted changes.
type hardReset struct {
	open   bool
	commit git.Commit
}

func (a *App) hardResetView(c *ui.Context) {
	d := &a.resetting
	answer := ui.AlertDialog(c, &d.open, locales.ResetAskTitle(), locales.ResetAskMessage(len(a.status)),
		locales.DialogCancel(), locales.ResetAskConfirm())
	if answer == 1 {
		cm := d.commit
		a.later(func() { a.reallyReset("hard", cm) })
	}
}

// resetMenu is the part of a commit's menu that resets the branch
// checked out to it.
func (a *App) resetMenu(m *ui.Menu, cm git.Commit) {
	branch := a.current()
	if branch == "" || cm.Hash == a.head || a.doing.Kind != "" {
		return
	}
	m.Submenu(locales.MenuReset(branch), func(m *ui.Menu) {
		for _, mode := range []struct{ name, label string }{
			{"soft", locales.MenuResetSoft()}, {"mixed", locales.MenuResetMixed()}, {"hard", locales.MenuResetHard()},
		} {
			if m.Item(mode.label).Chosen() {
				a.later(func() { a.reset(mode.name, cm) })
			}
		}
	})
}
