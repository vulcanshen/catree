package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/locales"
)

// offerLastMessage puts the message of the last commit in the field,
// for an amend that keeps it or changes it.
func (a *App) offerLastMessage() {
	a.Go(func() {
		head, message := a.repo.Head(), a.repo.LastMessage()
		a.Post(func() {
			// The commit to amend is then the one whose message this
			// is; over a message written by hand it stays the one that
			// showed as the box was ticked.
			if a.amend && strings.TrimSpace(a.message) == "" {
				a.message, a.amendSaid, a.amendOf = message, message, head
			}
		})
	})
}

// sameSaid is a message as it is told from another: however its lines
// end, and whatever is around it.
func sameSaid(message string) string {
	return strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n"))
}

// takeBackOffered empties the field of the message offered of a commit,
// when it still is that: it is of that commit, not of the next one made
// nor of another one amended, nor of a merge. Changed by hand, it is the
// user's; it is known still, were it to come back as it was, as put back
// after a model wrote another.
func (a *App) takeBackOffered() {
	if a.amendSaid != "" && sameSaid(a.message) == sameSaid(a.amendSaid) {
		a.message, a.amendSaid = "", ""
	}
}

// A reword asks for the new message of the commit checked out.
type reword struct {
	open    bool
	message string
	head    string // the commit it is the message of
	moved   bool   // a commit was made since: it is not that one's
}

func (a *App) askReword() {
	a.Go(func() {
		head, message := a.repo.Head(), a.repo.LastMessage()
		a.Post(func() { a.rewording = reword{open: true, message: message, head: head} })
	})
}

func (a *App) submitReword() {
	d := &a.rewording
	message := d.message
	if strings.TrimSpace(message) == "" || a.busy {
		return // under way, nothing would be done of it: it stays to be said
	}
	// Of the commit it was read from: with one made since, what was
	// written stays here, to be taken from.
	head := d.head
	if d.moved = a.repo.Head() != head; d.moved {
		return
	}
	d.open = false
	if !a.settled() {
		return
	}
	subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	a.operate("amend", subject, "", func() error {
		// Of the commit it was read from, not of one made since.
		if a.repo.Head() != head {
			return told(locales.BranchMoved())
		}
		return a.repo.Amend(message, true)
	})
}

func (a *App) rewordView(c *ui.Context) {
	d := &a.rewording
	ui.Modal(c, &d.open, func() {
		ui.Column(c).Gap(12).Width(fs(420)).Children(func() {
			ui.Text(c, locales.RewordTitle()).FontSize(fs(15)).Bold()
			if a.pushed() {
				ui.Text(c, locales.AmendPushed()).FontSize(fs(12)).TextColor(c.Theme().Warning)
			}
			ui.TextArea(c, &d.message).Placeholder(locales.CommitMessage()).Label(locales.CommitMessage()).
				AutoFocus().Height(120).FillWidth()
			if d.moved {
				ui.Text(c, locales.BranchMoved()).FontSize(fs(12)).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					d.open = false
				}
				if unless(c, ui.PrimaryButton(c, locales.RewordSave()), why(strings.TrimSpace(d.message) == "", locales.OffNoMessage())).Clicked() {
					a.later(a.submitReword)
				}
			})
		})
	})
}
