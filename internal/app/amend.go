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
		message := a.repo.LastMessage()
		a.Post(func() {
			if a.amend && strings.TrimSpace(a.message) == "" {
				a.message = message
			}
		})
	})
}

// A reword asks for the new message of the commit checked out.
type reword struct {
	open    bool
	message string
}

func (a *App) askReword() {
	a.Go(func() {
		message := a.repo.LastMessage()
		a.Post(func() { a.rewording = reword{open: true, message: message} })
	})
}

func (a *App) submitReword() {
	d := &a.rewording
	message := d.message
	if strings.TrimSpace(message) == "" || a.busy {
		return // under way, nothing would be done of it: it stays to be said
	}
	d.open = false
	if !a.settled() {
		return
	}
	subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	a.operate("amend", subject, "", func() error { return a.repo.Amend(message, true) })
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
