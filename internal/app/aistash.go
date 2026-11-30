package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/locales"
)

// A stashing is the dialog that puts what is not committed away: with a
// name to find it by, or none.
type stashing struct {
	open     bool
	name     string
	err      string
	aiAsking bool
	aiStop   func()
}

// askStash opens the dialog.
func (a *App) askStash() {
	if !a.wip || a.held() != "" {
		return
	}
	a.stashing = stashing{open: true}
}

// submitStash puts the changes away under the name written, or under
// none.
func (a *App) submitStash() {
	d := &a.stashing
	if !d.open || d.aiAsking {
		return
	}
	name := strings.Join(strings.Fields(d.name), " ")
	a.stashing = stashing{}
	a.operate("", "", "", func() error { return a.repo.Stash(name) })
}

// stashQuestion is what a model is asked for the name of a stash: the
// changes put away, the files among them, and how the last commits are
// written, for the language.
func stashQuestion(diff string, files, messages []string, language string) (system, user string) {
	system = "You name git stashes. Answer with the name alone, on one line: no explanation, no quotation marks, no code fence, no period at its end."
	var b strings.Builder
	b.WriteString("The changes below are being put away in a stash. Write a short phrase, eight words at most, that says what they are, so that the stash is found again in a list. Say what the changes do or were for, not which files they touch. State only what the changes show.\n\n")
	if language != "" {
		b.WriteString("Write it in " + language + ". Leave as they are the names of things in the code.\n\n")
	} else if len(messages) > 0 {
		b.WriteString("Write it in the language these recent commit messages are written in:\n")
		for _, m := range messages {
			subject, _, _ := strings.Cut(m, "\n")
			b.WriteString("- " + subject + "\n")
		}
		b.WriteString("\n")
	}
	if len(files) > 0 {
		b.WriteString("The files changed:\n" + strings.Join(files, "\n") + "\n\n")
	}
	if most := aiMostDiff / 4; len(diff) > most {
		diff = diff[:most]
		if i := strings.LastIndexByte(diff, '\n'); i > 0 {
			diff = diff[:i]
		}
		diff += "\n(The changes go on: the rest was too long to include.)"
	}
	b.WriteString("The changes:\n<diff>\n" + diff + "\n</diff>\n")
	return system, b.String()
}

// stashNamed reads the name a model answered with: its first line,
// without what it may have put around it.
func stashNamed(text string) string {
	name, _, _ := strings.Cut(unfenced(text), "\n")
	name = strings.TrimRight(strings.Trim(strings.TrimSpace(name), "`\"'"), ".。")
	return strings.Join(strings.Fields(name), " ")
}

// nameStash asks a model for the name of the stash being made, which is
// written where the user writes theirs, to be changed or not.
func (a *App) nameStash() {
	h, d := a.AI, &a.stashing
	if !a.aiHere() || d.aiAsking {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.aiAsking, d.aiStop, d.err = true, cancel, ""
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	var files []string
	for _, e := range a.status {
		files = append(files, e.Path)
	}
	repo, language := a.repo, a.aiLanguage()
	a.Go(func() {
		diff, err := repo.Uncommitted()
		var text string
		if err == nil {
			q.System, q.User = stashQuestion(diff, files, repo.Messages(5), language)
			if !vendor.Local && h.Key != nil {
				q.Key = h.Key(vendor.ID)
			}
			text, err = h.Ask(ctx, q, nil)
		}
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			d := &a.stashing
			d.aiAsking, d.aiStop = false, nil
			name := stashNamed(text)
			switch {
			case stopped || errors.Is(err, context.Canceled) || !d.open:
			case err != nil:
				d.err = aiError(err)
			case name == "":
				d.err = locales.AiWroteNothing()
			default:
				d.name = name
			}
		})
	})
}

// stashingView is the dialog that puts the changes away. The name is
// where the pointer is, so that Enter alone does as the button did
// before there was a name to give.
func (a *App) stashingView(c *ui.Context) {
	d := &a.stashing
	if !d.open {
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Gap(12).Width(fs(400)).Label(locales.StashTitle()).Children(func() {
			ui.Text(c, locales.StashTitle()).FontSize(fs(15)).Bold()
			if ui.TextInput(c, &d.name).Placeholder(locales.StashName()).Label(locales.StashName()).AutoFocus().FillWidth().Submitted() {
				a.later(a.submitStash)
			}
			ui.Text(c, locales.StashNameHint()).FontSize(fs(12)).TextColor(c.Theme().TextMuted)
			if d.err != "" {
				ui.Text(c, d.err).FontSize(fs(12)).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				a.stashNameFromAI(c)
				ui.Spacer(c)
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					open = false
				}
				if unless(c, ui.PrimaryButton(c, locales.StashDo()), why(d.aiAsking, locales.OffBusy())).Clicked() {
					a.later(a.submitStash)
				}
			})
		})
	})
	if !open {
		a.later(func() {
			if stop := a.stashing.aiStop; stop != nil {
				stop()
			}
			a.stashing = stashing{}
		})
	}
}

// stashNameFromAI is, in the dialog that puts the changes away, the
// button that asks a model for a name.
func (a *App) stashNameFromAI(c *ui.Context) {
	d := &a.stashing
	if !a.aiHere() {
		return
	}
	if d.aiAsking {
		turning(c, a.aiColor())
		ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
		if ui.Button(c, locales.AiStop()).Clicked() && d.aiStop != nil {
			d.aiStop()
		}
		return
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	tip := locales.AiStashNameTooltip(aiName(vendor))
	if vendor.Local {
		tip = locales.AiStashNameTooltipLocal()
	}
	if a.aiButton(c, locales.AiName(), tip, "") {
		a.later(a.nameStash)
	}
}
