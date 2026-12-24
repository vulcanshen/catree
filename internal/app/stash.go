package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// The stashes move no branch, so they are not steps to undo: a stash is
// taken back by popping it.

// stash puts the uncommitted changes away.
func (a *App) applyStash(name string) {
	if !a.settled() {
		return
	}
	a.operate("", "", "", func() error { return stopped(a.repo.ApplyStash(name)) })
}

func (a *App) popStash(name string) {
	if !a.settled() {
		return
	}
	a.operate("", "", "", func() error { return stopped(a.repo.PopStash(name)) })
}

// stashNote is what tells a stash in a list: the name it was given,
// without the branch git writes before it, or what git wrote of one
// given none.
func stashNote(note string) string {
	if rest, ok := strings.CutPrefix(note, "On "); ok {
		if _, name, ok := strings.Cut(rest, ": "); ok && name != "" {
			return name
		}
	}
	return note
}

// lastStash is the newest stash, "" when there is none.
func (a *App) lastStash() string {
	for _, ref := range a.refs {
		if ref.Kind == git.Stash {
			return ref.Name
		}
	}
	return ""
}

// A dropping asks whether to delete a stash, which nothing brings back.
type dropping struct {
	open       bool
	name, note string
}

func (a *App) droppingView(c *ui.Context) {
	d := &a.dropping
	answer := ui.AlertDialog(c, &d.open, locales.StashDropAskTitle(), locales.StashDropAskMessage(d.note),
		locales.DialogCancel(), locales.DeleteAskConfirm())
	if answer == 1 {
		name := d.name
		a.later(func() {
			a.operate("", "", a.chosenHash(), func() error { return a.repo.DropStash(name) })
		})
	}
}

// stashMenu is the menu of a stash.
func (a *App) stashMenu(m *ui.Menu, ref git.Ref) {
	// By its commit: its name is its place among them, which another
	// pushed meanwhile changes.
	name := ref.Hash
	if m.Item(locales.MenuStashApply()).Chosen() {
		a.later(func() { a.applyStash(name) })
	}
	if m.Item(locales.MenuStashPop()).Chosen() {
		a.later(func() { a.popStash(name) })
	}
	m.Separator()
	if m.Item(locales.MenuStashDrop()).Chosen() {
		a.later(func() { a.dropping = dropping{open: true, name: name, note: ref.Note} })
	}
}
