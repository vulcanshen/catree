package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// repoSet is what the user set for the repository shown.
func (a *App) repoSet() settings.Repo { return a.Settings.Repos[a.repo.Dir] }

// setRepo keeps what the user set for the repository shown: nothing of
// one all of whose settings are as they come.
func (a *App) setRepo(r settings.Repo) {
	// The settings of the other repositories are not this tab's to change
	// in place: the map is shared with what the others read.
	repos := map[string]settings.Repo{}
	for dir, of := range a.Settings.Repos {
		repos[dir] = of
	}
	if r == (settings.Repo{}) {
		delete(repos, a.repo.Dir)
	} else {
		repos[a.repo.Dir] = r
	}
	a.Settings.Repos = repos
	a.changed()
}

// aiHere tells whether a model can be asked in the repository shown:
// none is said not to be, and one that answered is set in the
// preferences.
func (a *App) aiHere() bool { return a.aiReady() }

// The pages of the settings of a repository.
const (
	repoIdentity = iota
	repoAI
)

// repoSettingsView is the dialog of what the user set for the repository
// shown, and for no other, as the dialog of the preferences is: a page
// for who its commits are by, and one for what a model does in it.
func (a *App) repoSettingsView(c *ui.Context) {
	ui.Modal(c, &a.repoSettingsUI, func() {
		title := locales.RepoSettingsTitle(filepath.Base(a.repo.Dir))
		ui.Column(c).Width(fs(560)).Label(title).Children(func() {
			ui.Text(c, title).FontSize(fs(13)).Bold().TextAlign(ui.Center).FillWidth().Margin(0, 0, 10, 0)
			a.pageTabs(c, []pageTab{
				{icon: iconIdentity, name: locales.SettingsIdentity(), at: repoIdentity},
				{icon: iconAI, name: locales.SettingsAi(), at: repoAI, ofAI: true},
			}, &a.repoSettingsTab)
			ui.Divider(c).Margin(10, 0, 0, 0)
			ui.Scroll(c.Key(a.repoSettingsTab)).Height(fs(settingsPageH)).FillWidth().Children(func() {
				ui.Column(c).Gap(14).FillWidth().Padding(20, 12, 8, 12).Children(func() {
					if a.repoSettingsTab == repoAI {
						a.repoAISettings(c)
					} else {
						a.repoIdentitySettings(c)
					}
				})
			})
			ui.Divider(c).Margin(0, 0, 10, 0)
			ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
				if ui.PrimaryButton(c, locales.SettingsDone()).Clicked() {
					a.repoSettingsUI = false
				}
			})
		})
	})
}

// repoAISettings is the page of what a model does in the repository:
// the language it writes in, and how it writes each thing it writes.
func (a *App) repoAISettings(c *ui.Context) {
	t, set := c.Theme(), a.repoSet()
	ui.Text(c, locales.RepoSettingsAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	v, ok := a.aiVendor(), a.aiReady()
	if !ok || a.AI == nil {
		// Nobody to ask yet: where one is chosen.
		setting(c, locales.SettingsAi(), func() {
			ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.RepoAiNobody()).TextColor(t.TextMuted)
			})
			if a.AI != nil && ui.Button(c, locales.RepoAiChoose()).AlignSelf(ui.Start).Clicked() {
				a.later(func() { a.repoSettingsUI, a.settingsUI, a.settingsTab = false, true, settingsAI })
			}
		})
		return
	}
	// The language it writes in here, when not the one set for every
	// repository: the two most teams write in.
	setting(c, locales.AiLanguage(), func() {
		options, chosen := []string{locales.RepoAiLanguageApp()}, locales.RepoAiLanguageApp()
		var tags []string
		for _, l := range aiLanguages {
			if l.tag == "en" || l.tag == "zh-Hant" {
				options, tags = append(options, l.name), append(tags, l.tag)
				if l.tag == set.AILanguage {
					chosen = l.name
				}
			}
		}
		if ui.Select(c.Key("language"), &chosen, options).Label(locales.AiLanguage()).Width(fs(300)).Changed() {
			set.AILanguage = ""
			if i := slices.Index(options, chosen); i > 0 {
				set.AILanguage = tags[i-1]
			}
			a.setRepo(set)
		}
		ui.Text(c, locales.RepoAiLanguageHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		// What leaves the computer, said where it is set.
		sends := locales.AiSends(aiName(v))
		if v.Local {
			sends = locales.AiSendsNothing()
		}
		ui.Text(c, sends).FontSize(fs(11)).TextColor(t.TextMuted)
	})
	// What is written of each thing it writes, and under it what for.
	written := func(key, name, hint, about string, text string, keep func(string)) {
		group(c)
		setting(c, name, func() {
			if ui.TextArea(c.Key(key), &text).Label(name).Placeholder(hint).
				Font(mono()).FontSize(fs(12)).Height(fs(120)).FillWidth().Changed() {
				keep(text)
			}
			ui.Text(c, about).FontSize(fs(11)).TextColor(t.TextMuted)
		})
	}
	written("commit", locales.RepoCommitFormat(), locales.RepoCommitFormatPlaceholder(), locales.RepoCommitFormatHint(), set.CommitFormat, func(text string) {
		set.CommitFormat = text
		a.setRepo(set)
	})
	written("pull", locales.RepoPullTemplate(a.pullKind()), locales.RepoPullTemplatePlaceholder(), locales.RepoPullTemplateHint(a.pullKind()), set.PullTemplate, func(text string) {
		set.PullTemplate = text
		a.setRepo(set)
	})
	written("review", locales.RepoReviewRules(), locales.RepoReviewRulesPlaceholder(), locales.RepoReviewRulesHint(a.pullKind()), set.ReviewRules, func(text string) {
		set.ReviewRules = text
		a.setRepo(set)
	})
}

// The most of what is staged that is sent to a model, in bytes: more
// than most read at once is of no use to any.
const aiMostDiff = 120_000

// commitQuestion is what a model is asked for a commit message: what is
// staged, the messages of the commits before, and the format the user
// set for the repository when there is one.
func commitQuestion(diff, branch, language string, messages []string, format string) (system, user string, cut bool) {
	system = "You write git commit messages. Answer with the commit message alone: no explanation before or after it, no quotation marks around it, no code fence."
	var b strings.Builder
	b.WriteString("Write the commit message for the staged changes below.\n\n")
	if format = strings.TrimSpace(format); format != "" {
		b.WriteString("The team set this format for commit messages. Follow it exactly, and fill in every part of it from the changes:\n<format>\n" + format + "\n</format>\n\n")
		b.WriteString("Where the format leaves a choice, such as the wording, do as the recent commit messages of the repository do.\n\n")
	} else {
		b.WriteString("Write it as the recent commit messages of the repository are written: the same tense, length, and prefixes if they have any.\n\n")
	}
	// The language is the user's to say, and theirs alone: what the
	// commits before are written in when they did not.
	if language != "" {
		b.WriteString("Write the message in " + language + ", whatever language the recent messages or the format are in. Leave as they are the names of files and of things in the code, and conventional prefixes such as feat or fix.\n\n")
	} else {
		b.WriteString("Write it in the language the recent commit messages are written in.\n\n")
	}
	// What it does not know it is not to make up: a format often asks
	// for the number of a ticket, which is in the name of the branch or
	// nowhere it can see.
	b.WriteString("State only what the changes, the branch name and the recent messages show. Never invent a ticket or issue number, a name or a reason: take it from the branch name or the changes when it is there, and leave that part of the format out when it is not.\n\n")
	if branch != "" {
		b.WriteString("Branch: " + branch + "\n\n")
	}
	if len(messages) > 0 {
		b.WriteString("Recent commit messages, the newest first, each between <message> tags:\n")
		for _, m := range messages {
			b.WriteString("<message>\n" + m + "\n</message>\n")
		}
		b.WriteString("\n")
	}
	if len(diff) > aiMostDiff {
		// At the end of a line, and said: the model is not to take the
		// part for the whole.
		diff, cut = diff[:aiMostDiff], true
		if i := strings.LastIndexByte(diff, '\n'); i > 0 {
			diff = diff[:i]
		}
		diff += "\n(The changes go on: the rest was too long to include.)"
	}
	b.WriteString("Staged changes:\n<diff>\n" + diff + "\n</diff>\n")
	return system, b.String(), cut
}

// unfenced is what a model wrote without the fence some put around it
// all the same.
func unfenced(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") && len(text) > 6 {
		if i := strings.IndexByte(text, '\n'); i > 0 {
			text = strings.TrimSpace(strings.TrimSuffix(text[i+1:], "```"))
		}
	}
	return text
}

// noMessageFromAI is why a model cannot be asked for the commit message
// now, "" when it can.
func (a *App) noMessageFromAI() string {
	if a.busy {
		return locales.OffBusy()
	}
	for _, e := range a.status {
		if e.Staged != 0 {
			return ""
		}
	}
	return locales.OffNothingStaged()
}

// writeMessage asks a model for the commit message of what is staged,
// which is written where the user writes theirs as it comes. What was
// there is kept, to be put back.
func (a *App) writeMessage() {
	if !a.aiHere() || a.aiWriting {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.aiWriting, a.aiStop, a.aiErr, a.aiCut = true, cancel, "", false
	a.aiWas, a.aiCanPutBack = a.message, false
	q := a.aiQuestion()
	format, repo, branch, language := a.repoSet().CommitFormat, a.repo, a.current(), a.aiLanguage()
	done := func(text string, err error) {
		cancel()
		a.aiWriting, a.aiStop = false, nil
		switch {
		case errors.Is(err, context.Canceled):
			a.message = a.aiWas // given up: as it was
		case err != nil:
			a.message, a.aiErr = a.aiWas, aiError(err)
		case strings.TrimSpace(text) == "":
			a.message, a.aiErr = a.aiWas, locales.AiWroteNothing()
		default:
			a.message = unfenced(text)
			a.aiCanPutBack = strings.TrimSpace(a.aiWas) != ""
		}
	}
	a.Go(func() {
		diff, err := repo.StagedDiff()
		if err != nil {
			a.Post(func() { done("", err) })
			return
		}
		var cut bool
		q.System, q.User, cut = commitQuestion(diff, branch, language, repo.Messages(15), format)
		a.Post(func() { a.aiCut = cut })
		text, err := a.ask(ctx, q, func(sofar string) {
			a.Post(func() {
				if a.aiWriting {
					a.message = sofar
				}
			})
		})
		if ctx.Err() != nil {
			err = context.Canceled
		}
		a.Post(func() { done(text, err) })
	})
}

// messageFromAI is, beside the button that commits, the one that asks a
// model for the message, and under them what came of it.
func (a *App) messageFromAI(c *ui.Context) {
	if !a.aiShown() {
		return
	}
	v := a.aiVendor()
	if a.aiWriting {
		// That it is being written shows until the first of it comes, and
		// after: a model may think a while before it writes.
		turning(c, a.aiColor())
		ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
		if ui.Button(c, locales.AiStop()).Clicked() {
			if a.aiStop != nil {
				a.aiStop()
			}
		}
		return
	}
	tip := locales.AiWriteTooltip(aiName(v))
	if v.Local {
		tip = locales.AiWriteTooltipLocal()
	}
	if a.aiButton(c, locales.AiWrite(), tip, a.noMessageFromAI()) {
		a.later(a.writeMessage)
	}
}

// aiHue names the color of what a model does, among those of the theme:
// its own, so that what asks one is told at a glance from what does not.
var aiHue = "sapphire"

// aiColor is the color of what a model does, in the theme shown.
func (a *App) aiColor() ui.Color {
	if a.theme == nil {
		return a.look.ui.Accent
	}
	return a.theme.Color(aiHue)
}

// aiButton is a button that asks a model: in the color of what a model
// does, with its mark. Off, it is as any button that is, and says why:
// so it is while no model is to be asked at all. While none that
// answered is set, it leads to where one is, and asks nothing.
func (a *App) aiButton(c *ui.Context, label, tip, off string) bool {
	state := a.aiState()
	switch state {
	case aiOff:
		off = locales.AiOffHint()
	case aiUnset:
		tip, off = locales.AiUnsetHint(), ""
	}
	if a.aiPressed(c, label, tip, off) {
		if state == aiUnset {
			a.later(a.aiOpenSettings)
			return false
		}
		return true
	}
	return false
}

// aiPressed draws the button of aiButton, and reports a click on it.
func (a *App) aiPressed(c *ui.Context, label, tip, off string) bool {
	t, color := c.Theme(), a.aiColor()
	b := ui.Button(c.Key("ai "+label), "").Label(label)
	tint := color
	if off != "" {
		tint = t.TextMuted
	} else {
		by := float32(0.14)
		if b.Hovered() {
			by = 0.26
		}
		b.Background(theme.Mix(t.Background, color, by)).BorderColor(theme.Mix(t.Background, color, 0.55))
	}
	b.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconAI).FontSize(fs(13)).TextColor(tint)
			ui.Text(c, label).TextColor(tint).SingleLine()
		})
	})
	return unlessTip(c, b, tip, off).Clicked()
}

// messageFromAINotes are what is said under the message once a model
// was asked for it: why it did not come, that it is of a part of what is
// staged, and the way back to what the user had written.
func (a *App) messageFromAINotes(c *ui.Context) {
	t := c.Theme()
	if a.aiErr != "" {
		ui.Text(c, a.aiErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(4)
	}
	if a.aiCut && !a.aiWriting && a.aiErr == "" {
		ui.Text(c, locales.AiCut()).FontSize(fs(12)).TextColor(t.Warning)
	}
	if a.aiCanPutBack && !a.aiWriting {
		link := ui.Text(c, locales.AiPutBack()).FontSize(fs(12)).TextColor(a.look.ui.Accent).AlignSelf(ui.Start).
			Role(ui.RoleButton).Label(locales.AiPutBack()).Cursor(ui.CursorPointer)
		if link.Hovered() {
			link.Underline()
		}
		if link.Clicked() {
			a.later(func() { a.message, a.aiCanPutBack, a.aiCut = a.aiWas, false, false })
		}
	}
}
