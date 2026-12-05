package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A summed is a commit a summary is asked of: its hash and its message.
type summed struct {
	hash, message string
}

// summing is the dialog that asks a model what a set of commits did, as
// release notes say it. What it writes shows there and nowhere else, to
// be copied: nothing of the repository is changed by it.
type summing struct {
	open    bool
	commits []summed // the oldest first
	busy    bool
	stop    func()
	err     string
	text    string
	cut     bool // not all of what they change was sent
	copied  bool
}

// summaryQuestion is what a model is asked of a set of commits: their
// messages, all of them, and what they change, as far as there is room.
func summaryQuestion(messages []string, changes, language string) (system, user string) {
	system = "You write the summary of a set of commits, as release notes read: what changed, for the people who use the software. Answer with the summary alone, in Markdown: nothing before or after it, no heading that names it, no code fence around it."
	var b strings.Builder
	b.WriteString("Summarize what the commits below did.\n\n")
	b.WriteString("Write one short line for each thing that changed, as a list. Several commits that do one thing are one line. Where the changes are of several kinds, put them under short headings such as what is new, what changed and what was fixed; with only a few lines, write the list alone. Start with what matters most to somebody who uses the software. Changes they would not notice, such as tests or code moved around, come last in one or two lines, or are left out when there is much else.\n\n")
	b.WriteString("Say what each change does, read from the changes themselves, rather than repeat the commit messages. State only what the commits and the changes show. Never invent a version number, a date, a ticket or issue number, or a name.\n\n")
	if language != "" {
		b.WriteString("Write it in " + language + ", whatever language the commit messages are in. Leave as they are the names of files and of things in the code.\n\n")
	} else {
		b.WriteString("Write it in the language the commit messages are written in.\n\n")
	}
	b.WriteString("The commits, the oldest first, each between <message> tags:\n")
	for _, m := range messages {
		b.WriteString("<message>\n" + strings.TrimSpace(m) + "\n</message>\n")
	}
	b.WriteString("\nWhat they change:\n<diff>\n" + changes + "\n</diff>\n")
	return system, b.String()
}

// askSummary opens the dialog on commits, by their hashes. Nothing is
// sent yet: that is asked there, where it says what is.
func (a *App) askSummary(hashes []string) {
	if !a.aiHere() || len(hashes) == 0 {
		return
	}
	// By when they were made, whatever order they were chosen in.
	args := append([]string{"log", "--no-walk", "--reverse", "--format=%H%x00%B%x01"}, hashes...)
	out, err := a.repo.Git(args...)
	if err != nil {
		a.notice = a.explain(err)
		return
	}
	d := summing{open: true}
	for _, one := range strings.Split(out, "\x01") {
		if hash, message, ok := strings.Cut(strings.TrimSpace(one), "\x00"); ok {
			d.commits = append(d.commits, summed{hash, strings.TrimSpace(message)})
		}
	}
	a.summing = d
}

// askSummarySince opens the dialog on the commits made since a tag, up
// to what is checked out.
func (a *App) askSummarySince(tag string) {
	a.askSummary(a.since(tag))
}

// since are the commits what is checked out has that a tag has not.
func (a *App) since(tag string) []string {
	out, _ := a.repo.Git("rev-list", "refs/tags/"+tag+"..HEAD")
	return strings.Fields(out)
}

// writeSummary asks a model for the summary of the commits of the
// dialog, which shows it as it is written.
func (a *App) writeSummary() {
	h, d := a.AI, &a.summing
	if !a.aiHere() || d.busy || len(d.commits) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.busy, d.stop, d.err, d.text, d.cut, d.copied = true, cancel, "", "", false, false
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	if !vendor.Local && h.Key != nil {
		q.Key = h.Key(vendor.ID)
	}
	repo, language, commits := a.repo, a.aiLanguage(), d.commits
	a.Go(func() {
		var messages []string
		var changes strings.Builder
		cut := false
		for _, cm := range commits {
			messages = append(messages, cm.message)
			if cut {
				continue
			}
			patch := repo.Patch(cm.hash)
			if changes.Len()+len(patch) > aiMostDiff {
				// Every message is told; what they change, as far as it goes.
				cut = true
				if room := aiMostDiff - changes.Len(); room > 0 {
					patch = patch[:room]
					if i := strings.LastIndexByte(patch, '\n'); i > 0 {
						patch = patch[:i]
					}
					changes.WriteString(patch)
				}
				changes.WriteString("\n(The changes go on: the rest was too long to include. The messages above are of all the commits.)")
				continue
			}
			changes.WriteString(patch)
		}
		q.System, q.User = summaryQuestion(messages, changes.String(), language)
		text, err := a.ask(ctx, q, func(sofar string) {
			a.Post(func() {
				if a.summing.busy {
					a.summing.text = sofar
				}
			})
		})
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			d := &a.summing
			if !d.busy || stopped {
				return // stopped, or another dialog since
			}
			d.busy, d.stop, d.cut = false, nil, cut
			switch text = strings.TrimSpace(unfenced(text)); {
			case err != nil:
				d.err, d.text = aiError(err), ""
			case text == "":
				d.err, d.text = locales.AiWroteNothing(), ""
			default:
				d.text = text
			}
		})
	})
}

// summaryView is the dialog of a summary. It is as high whatever it
// shows, so that nothing of it moves: the commits it is asked of, then
// in their place what a model writes of them.
func (a *App) summaryView(c *ui.Context) {
	d := &a.summing
	if !d.open {
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		t, color := c.Theme(), a.aiColor()
		title := locales.AiSummaryTitle(len(d.commits))
		ui.Column(c).Gap(12).Width(fs(620)).Label(title).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Icon(c, iconAI).FontSize(fs(15)).TextColor(color)
				ui.Text(c, title).FontSize(fs(15)).Bold()
			})
			vendor, _ := ai.VendorOf(a.Settings.AIVendor)
			about := locales.AiSummaryAbout(aiName(vendor))
			if vendor.Local {
				about = locales.AiSummaryAboutLocal()
			}
			ui.Text(c, about).FontSize(fs(12)).TextColor(t.TextMuted)
			wrote := d.text != ""
			box := ui.Column(c).Radius(6).FillWidth().Height(fs(340)).Border(1, t.Border)
			if wrote {
				box.Border(1, theme.Mix(t.Background, color, 0.55)).Background(theme.Mix(t.Background, color, 0.08))
			}
			box.Children(func() {
				ui.Scroll(c.Key(wrote)).Fill().Children(func() {
					ui.Column(c).Gap(4).Padding(8, 10).FillWidth().Children(func() {
						// What went wrong, in place of the rest; what was left
						// out, over what was written all the same.
						switch {
						case d.err != "":
							ui.Text(c, d.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
							return
						case wrote:
							if d.cut && !d.busy {
								ui.Text(c, locales.AiCutSummary()).FontSize(fs(12)).TextColor(t.Warning)
							}
							a.prose(c, d.text)
							return
						}
						// The newest at the top, as the graph has them.
						for k := len(d.commits) - 1; k >= 0; k-- {
							cm := d.commits[k]
							subject, _, _ := strings.Cut(cm.message, "\n")
							ui.Row(c.Key(cm.hash)).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
								ui.Text(c, short(cm.hash)).Font(mono()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
								ui.Text(c, subject).Grow(1).Shrink(1).MaxLines(1)
							})
						}
					})
				})
			})
			ui.Divider(c)
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				switch {
				case d.busy:
					turning(c, color)
					ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(color).Shrink(1).SingleLine()
					if ui.Button(c, locales.AiStop()).Clicked() && d.stop != nil {
						stop := d.stop
						a.later(func() {
							stop()
							a.summing.busy, a.summing.stop = false, nil
						})
					}
				case wrote:
					if a.aiButton(c, locales.AiSummaryAgain(), about, "") {
						a.later(a.writeSummary)
					}
				default:
					if a.aiButton(c, locales.AiSummaryWrite(), about, "") {
						a.later(a.writeSummary)
					}
				}
				ui.Spacer(c)
				if d.copied {
					ui.Text(c, locales.AiSummaryCopied()).FontSize(fs(12)).TextColor(t.TextMuted)
				}
				if ui.Button(c, locales.AiSummaryClose()).Clicked() {
					open = false
				}
				// There from the first, off: the buttons stay where they are.
				if unless(c, ui.PrimaryButton(c, locales.AiSummaryCopy()), why(!wrote || d.busy, locales.OffNoSummary())).Clicked() {
					c.WriteClipboard(d.text)
					d.copied = true
				}
			})
		})
	})
	if !open {
		a.later(func() {
			if stop := a.summing.stop; stop != nil {
				stop()
			}
			a.summing = summing{}
		})
	}
}
