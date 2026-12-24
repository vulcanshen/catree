package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/locales"
)

// pullQuestion is what a model is asked for the title and the
// description of a request to merge: what its branch brings, the
// messages of its commits, and the template the user set for the
// repository when there is one.
func pullQuestion(diff, branch, base, language string, messages []string, template string) (system, user string, cut bool) {
	system = "You write the title and the description of a pull request, which GitLab calls a merge request. Answer with the title alone on the first line, then an empty line, then the description in Markdown. Nothing before or after them, no label such as \"Title:\", no code fence around them."
	var b strings.Builder
	b.WriteString("Write the title and the description of the request to merge the branch " + branch + " into " + base + ".\n\n")
	if template = strings.TrimSpace(template); template != "" {
		b.WriteString("The team set this template for descriptions. Follow it exactly, and fill in every part of it from the changes:\n<template>\n" + template + "\n</template>\n\n")
	} else {
		b.WriteString("In the description, say what the request changes and why, as far as the commits and the changes tell; keep it short, and use a list when there are several things. Do not open by saying which branch is merged into which: that is known. Say what the code does now, read from the changes themselves, rather than repeat the commit messages.\n\n")
	}
	b.WriteString("The title is one line, short, with no period at its end.\n\n")
	b.WriteString("State only what the changes, the branch name and the commit messages show. Never invent a ticket or issue number, a name, a reason or a test that was run: take it from the branch name, the commits or the changes when it is there, and leave that part of the template out when it is not.\n\n")
	if language != "" {
		b.WriteString("Write both in " + language + ", whatever language the commit messages or the template are in. Leave as they are the names of files and of things in the code.\n\n")
	} else {
		b.WriteString("Write both in the language the commit messages are written in.\n\n")
	}
	if len(messages) > 0 {
		b.WriteString("The commits of the branch, the newest first, each between <message> tags:\n")
		for _, m := range messages {
			b.WriteString("<message>\n" + m + "\n</message>\n")
		}
		b.WriteString("\n")
	}
	if len(diff) > aiMostDiff {
		diff, cut = diff[:aiMostDiff], true
		if i := strings.LastIndexByte(diff, '\n'); i > 0 {
			diff = diff[:i]
		}
		diff += "\n(The changes go on: the rest was too long to include.)"
	}
	b.WriteString("What the branch changes:\n<diff>\n" + diff + "\n</diff>\n")
	return system, b.String(), cut
}

// titled parts what a model wrote of a request into its title, the
// first line, and its description, the rest.
func titled(text string) (title, body string) {
	title, body, _ = strings.Cut(unfenced(text), "\n")
	title = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(title), "#"))
	for _, label := range []string{"Title:", "title:"} {
		title = strings.TrimSpace(strings.TrimPrefix(title, label))
	}
	return title, strings.TrimSpace(body)
}

// noPullFromAI is why a model cannot be asked to write the request now,
// "" when it can.
func (a *App) noPullFromAI() string {
	d := &a.drafting
	switch {
	case d.busy:
		return locales.OffBusy()
	case d.base == "":
		return locales.OffNoBase()
	}
	return ""
}

// writePull asks a model for the title and the description of the
// request being opened, which are written where the user writes theirs
// as they come. What was there is kept, to be put back.
func (a *App) writePull() {
	d := &a.drafting
	if !a.aiHere() || d.aiWriting || a.noPullFromAI() != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.aiWriting, d.aiStop, d.aiErr, d.aiCut = true, cancel, "", false
	d.wasTitle, d.wasBody, d.canPutBack = d.title, d.body.text(), false
	q := a.aiQuestion()
	template, repo, branch, base, language := a.repoSet().PullTemplate, a.repo, d.branch, d.base, a.aiLanguage()
	// Given up and another begun, what comes is of none that is open.
	body := d.body
	mine := func() bool { return a.drafting.body == body }
	back := func() {
		d := &a.drafting
		d.title = d.wasTitle
		d.body.set(d.wasBody)
	}
	done := func(text string, err error) {
		cancel()
		if !mine() {
			return
		}
		d := &a.drafting
		d.aiWriting, d.aiStop = false, nil
		title, body := titled(text)
		switch {
		case errors.Is(err, context.Canceled):
			back() // given up: as it was
		case err != nil:
			back()
			d.aiErr = aiError(err)
		case title == "":
			back()
			d.aiErr = locales.AiWroteNothing()
		default:
			d.title = title
			d.body.set(body)
			d.canPutBack = strings.TrimSpace(d.wasBody) != ""
		}
	}
	a.Go(func() {
		messages, diff, err := repo.Since(base, branch)
		if err != nil {
			a.Post(func() {
				done("", nil)
				if mine() {
					a.drafting.aiErr = a.explain(err)
				}
			})
			return
		}
		var cut bool
		q.System, q.User, cut = pullQuestion(diff, branch, base, language, messages, template)
		a.Post(func() {
			if mine() {
				a.drafting.aiCut = cut
			}
		})
		text, err := a.ask(ctx, q, func(sofar string) {
			a.Post(func() {
				d := &a.drafting
				if !mine() || !d.aiWriting {
					return
				}
				if title, body := titled(sofar); title != "" {
					d.title = title
					d.body.set(body)
				}
			})
		})
		if ctx.Err() != nil {
			err = context.Canceled
		}
		a.Post(func() { done(text, err) })
	})
}

// pullFromAI is, in the dialog that opens a request, the button that
// asks a model for its title and its description.
func (a *App) pullFromAI(c *ui.Context) {
	d := &a.drafting
	if !a.aiShown() {
		return
	}
	v := a.aiVendor()
	if d.aiWriting {
		turning(c, a.aiColor())
		ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
		if ui.Button(c, locales.AiStop()).Clicked() {
			if d.aiStop != nil {
				d.aiStop()
			}
		}
		return
	}
	tip := locales.AiPullTooltip(a.pullKind(), aiName(v))
	if v.Local {
		tip = locales.AiPullTooltipLocal(a.pullKind())
	}
	if a.aiButton(c, locales.AiWrite(), tip, a.noPullFromAI()) {
		a.later(a.writePull)
	}
}

// pullFromAINotes are what is said under the description once a model
// was asked for it: why it did not come, that it is of a part of what
// the branch changes, and the way back to what the user had written.
func (a *App) pullFromAINotes(c *ui.Context) {
	d, t := &a.drafting, c.Theme()
	if d.aiErr != "" {
		ui.Text(c, d.aiErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(4)
	}
	if d.aiCut && !d.aiWriting && d.aiErr == "" {
		ui.Text(c, locales.AiCutPull()).FontSize(fs(12)).TextColor(t.Warning)
	}
	if d.canPutBack && !d.aiWriting {
		link := ui.Text(c, locales.AiPutBack()).FontSize(fs(12)).TextColor(a.look.ui.Accent).AlignSelf(ui.Start).
			Role(ui.RoleButton).Label(locales.AiPutBack()).Cursor(ui.CursorPointer)
		if link.Hovered() {
			link.Underline()
		}
		if link.Clicked() {
			a.later(func() {
				d := &a.drafting
				d.title, d.canPutBack, d.aiCut = d.wasTitle, false, false
				d.body.set(d.wasBody)
			})
		}
	}
}
