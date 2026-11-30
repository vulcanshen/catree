package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// nameQuestion is what a model is asked for the name of a branch that
// is to hold changes not committed yet: the changes, the files that are
// new, and the names the other branches have, to be named as they are.
func nameQuestion(diff string, files, branches []string) (system, user string) {
	system = "You name git branches. Answer with the name alone, on one line: no explanation, no quotation marks, no code fence."
	var b strings.Builder
	b.WriteString("Suggest the name of a new branch for the changes below, which are not committed yet.\n\n")
	if len(branches) > 0 {
		b.WriteString("Name it the way the branches of the repository are named: the same prefixes, separators and case.\n<branches>\n" + strings.Join(branches, "\n") + "\n</branches>\n\n")
	}
	b.WriteString("Where they show no way, use two to five lowercase English words joined by hyphens. Say what the changes are for, not which files they touch. Use only letters, digits, hyphens, slashes, dots and underscores. Never invent a ticket or issue number: leave that part out when the others have one and nothing shows this one's.\n\n")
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

// named reads the name a model answered with: its first line, without
// what it may have put around it, its spaces made hyphens.
func named(text string) string {
	name, _, _ := strings.Cut(unfenced(text), "\n")
	name = strings.Trim(strings.TrimSpace(name), "`\"'")
	return strings.Join(strings.Fields(name), "-")
}

// noNameFromAI is why a model cannot be asked for the name of the branch
// now, "" when it can: there are changes not committed, which the branch
// made where the repository is would hold.
func (a *App) noNameFromAI() string {
	d := &a.dialog
	if d.at != "" && d.at != a.head || len(a.status) == 0 {
		return locales.OffNothingToName()
	}
	return ""
}

// nameBranch asks a model for the name of the branch being made, which
// is written where the user writes theirs, to be changed or not.
func (a *App) nameBranch() {
	h, d := a.AI, &a.dialog
	if !a.aiHere() || d.aiAsking || a.noNameFromAI() != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.aiAsking, d.aiStop, d.err = true, cancel, ""
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	var files, branches []string
	for _, e := range a.status {
		files = append(files, e.Path)
	}
	for _, ref := range a.refs {
		if ref.Kind == git.Branch && len(branches) < 40 {
			branches = append(branches, ref.Name)
		}
	}
	repo := a.repo
	a.Go(func() {
		diff, err := repo.Uncommitted()
		var text string
		if err == nil {
			q.System, q.User = nameQuestion(diff, files, branches)
			if !vendor.Local && h.Key != nil {
				q.Key = h.Key(vendor.ID)
			}
			text, err = h.Ask(ctx, q, nil)
		}
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			d := &a.dialog
			d.aiAsking, d.aiStop = false, nil
			name := named(text)
			switch {
			case stopped || errors.Is(err, context.Canceled) || !d.open:
			case err != nil:
				d.err = aiError(err)
			case name == "" || !repo.ValidBranchName(name):
				d.err = locales.AiNameUnusable()
			default:
				d.name = name
			}
		})
	})
}

// nameFromAI is, in the dialog that makes a branch, the button that asks
// a model for its name.
func (a *App) nameFromAI(c *ui.Context) {
	d := &a.dialog
	if !a.aiHere() || d.tag || d.rename != "" {
		return
	}
	if d.aiAsking {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			turning(c, a.aiColor())
			ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
			if ui.Button(c, locales.AiStop()).Clicked() && d.aiStop != nil {
				d.aiStop()
			}
		})
		return
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	tip := locales.AiNameTooltip(aiName(vendor))
	if vendor.Local {
		tip = locales.AiNameTooltipLocal()
	}
	if a.aiButton(c, locales.AiName(), tip, a.noNameFromAI()) {
		a.later(a.nameBranch)
	}
}

// joinedQuestion is what a model is asked for the one message of commits
// joined into one: their messages and what each changes, the oldest
// first, and the format set for the repository.
func joinedQuestion(messages []string, changes, language, format string) (system, user string) {
	system = "You write git commit messages. Answer with the commit message alone: no explanation before or after it, no quotation marks around it, no code fence."
	var b strings.Builder
	b.WriteString("These commits are being joined into one. Write the one commit message that says what they do together.\n\n")
	if format = strings.TrimSpace(format); format != "" {
		b.WriteString("The team set this format for commit messages. Follow it exactly, and fill in every part of it from the changes:\n<format>\n" + format + "\n</format>\n\n")
	} else {
		b.WriteString("Write a first line that says the whole of it, as short as the first lines of these messages. Then an empty line and a short body, two to five lines, on what the joined commit adds or changes and why: the changes tell what a message such as \"Apply suggestion\" does not. Leave the body out only when the commits change a line or two. Add no prefix such as feat: or refactor: unless these messages have one.\n\n")
	}
	b.WriteString("Say what the joined commit does, not the steps it took: a commit that only fixes or undoes part of another is not worth a line of its own. State only what the messages and the changes show. Never invent a ticket or issue number, a name or a reason: keep those the messages have.\n\n")
	if language != "" {
		b.WriteString("Write the message in " + language + ", whatever language the messages are in. Leave as they are the names of files and of things in the code.\n\n")
	} else {
		b.WriteString("Write it in the language the messages are written in.\n\n")
	}
	b.WriteString("The messages of the commits, the oldest first, each between <message> tags:\n")
	for _, m := range messages {
		b.WriteString("<message>\n" + m + "\n</message>\n")
	}
	if most := aiMostDiff / 2; len(changes) > most {
		changes = changes[:most]
		if i := strings.LastIndexByte(changes, '\n'); i > 0 {
			changes = changes[:i]
		}
		changes += "\n(The changes go on: the rest was too long to include.)"
	}
	b.WriteString("\nWhat each changes, in the same order:\n<changes>\n" + changes + "\n</changes>\n")
	return system, b.String()
}

// joined are the rows of a rework whose messages join that of row i:
// those over it, newer, that are joined to the one below with their
// message. None when row i is not one that others join.
func (d *rework) joined(i int) []int {
	if action := d.rows[i].action; action != git.Keep && action != git.Reword {
		return nil
	}
	var into []int
	for k := i - 1; k >= 0; k-- {
		switch d.rows[k].action {
		case git.Squash:
			into = append(into, k)
		case git.Fixup, git.Drop:
		default:
			return into
		}
	}
	return into
}

// joins are the rows of a rework that others are joined to with their
// messages.
func (d *rework) joins() []int {
	var rows []int
	for i := range d.rows {
		if len(d.joined(i)) > 0 {
			rows = append(rows, i)
		}
	}
	return rows
}

// writeJoined asks a model for the one message of each row others are
// joined to with theirs, and of those rows. The message becomes that of
// the row, to be changed, and the others are joined without theirs,
// which it says already.
func (a *App) writeJoined() {
	h, d := a.AI, &a.reworking
	if !a.aiHere() || d.aiBusy || len(d.joins()) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.aiBusy, d.aiStop, d.aiErr, d.aiGot = true, cancel, "", nil
	// The oldest first: the row itself, then those over it.
	type one struct {
		hash, subject, body string
		known               bool
		silent              bool // joined without its message: only what it changes is told
	}
	var groups [][]one
	for _, i := range d.joins() {
		row := d.rows[i]
		group := []one{{hash: row.Hash, subject: row.subject, body: row.body, known: row.action == git.Reword && row.known}}
		for k := i - 1; k >= 0; k-- {
			action := d.rows[k].action
			if action != git.Squash && action != git.Fixup && action != git.Drop {
				break
			}
			if action != git.Drop {
				group = append(group, one{hash: d.rows[k].Hash, subject: d.rows[k].Subject, silent: action == git.Fixup})
			}
		}
		groups = append(groups, group)
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	if !vendor.Local && h.Key != nil {
		q.Key = h.Key(vendor.ID)
	}
	repo, language, format := a.repo, a.aiLanguage(), a.repoSet().CommitFormat
	a.Go(func() {
		failed := ""
		var got []joinedGot
		for _, group := range groups {
			var messages []string
			var changes strings.Builder
			for _, cm := range group {
				body := cm.body
				if !cm.known {
					body = repo.Body(cm.hash)
				}
				if !cm.silent {
					messages = append(messages, strings.TrimSpace(cm.subject+"\n\n"+strings.TrimSpace(body)))
				}
				changes.WriteString(repo.Patch(cm.hash))
			}
			q.System, q.User = joinedQuestion(messages, changes.String(), language, format)
			text, err := h.Ask(ctx, q, nil)
			if ctx.Err() != nil {
				break
			}
			subject, body, _ := strings.Cut(unfenced(text), "\n")
			subject = strings.TrimSpace(subject)
			if err != nil {
				failed = aiError(err)
				break
			}
			if subject == "" {
				failed = locales.AiWroteNothing()
				break
			}
			one := joinedGot{target: group[0].hash, of: group[0].subject, subject: subject, body: strings.TrimSpace(body)}
			for _, cm := range group[1:] {
				one.others = append(one.others, cm.hash)
			}
			got = append(got, one)
		}
		cancel()
		a.Post(func() {
			d := &a.reworking
			if !d.aiBusy {
				return // stopped, or another dialog since
			}
			d.aiBusy, d.aiStop, d.aiErr = false, nil, failed
			if failed == "" {
				d.aiGot = got
			}
		})
	})
}

// A joinedGot is the one message a model wrote of a commit and of those
// joined to it: the commits, by their hashes, the first line the one
// they join had, and the message.
type joinedGot struct {
	target        string
	others        []string
	of            string
	subject, body string
}

// takeJoined makes what a model wrote the messages of the commits it
// wrote them of, to be changed there, and joins the others without
// theirs, which it says already.
func (a *App) takeJoined() {
	d := &a.reworking
	for _, got := range d.aiGot {
		for k := range d.rows {
			switch row := &d.rows[k]; {
			case row.Hash == got.target:
				row.action, row.subject, row.body = git.Reword, got.subject, got.body
				row.asked, row.known = true, true
			case slices.Contains(got.others, row.Hash) && row.action == git.Squash:
				row.action = git.Fixup
			}
		}
	}
	d.aiGot = nil
}

// joinedGotView is what a model wrote of the commits joined, in a dialog
// of its own over the one of the commits, which it leaves as it is:
// taken, it is theirs, to be changed there; left, nothing of it stays.
func (a *App) joinedGotView(c *ui.Context, d *rework) {
	open := d.open && len(d.aiGot) > 0
	if !open {
		return
	}
	ui.Modal(c, &open, func() {
		t, color := c.Theme(), a.aiColor()
		ui.Column(c).Gap(12).Width(fs(560)).Label(locales.AiJoinedGot()).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Icon(c, iconAI).FontSize(fs(15)).TextColor(color)
				ui.Text(c, locales.AiJoinedGot()).FontSize(fs(15)).Bold()
			})
			ui.Scroll(c.Key("written")).MaxHeight(fs(360)).FillWidth().Children(func() {
				ui.Column(c).Gap(10).FillWidth().Children(func() {
					for k, got := range d.aiGot {
						ui.Column(c.Key(k)).Gap(4).FillWidth().Children(func() {
							ui.Text(c, locales.AiJoinedFor(len(got.others), got.of)).FontSize(fs(12)).TextColor(t.TextMuted)
							ui.Column(c).Gap(6).Padding(8, 10).Radius(6).FillWidth().Border(1, theme.Mix(t.Background, color, 0.55)).
								Background(theme.Mix(t.Background, color, 0.08)).Children(func() {
								ui.Text(c, got.subject).Bold().Selectable()
								if got.body != "" {
									ui.Text(c, got.body).Selectable()
								}
							})
						})
					}
				})
			})
			ui.Text(c, locales.AiJoinedTakeTooltip()).FontSize(fs(12)).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.AiConflictLeave()).Clicked() {
					open = false
				}
				if ui.PrimaryButton(c, locales.AiConflictTake()).Clicked() {
					a.later(a.takeJoined)
				}
			})
		})
	})
	if !open {
		a.later(func() { a.reworking.aiGot = nil })
	}
}

// joinedFromAI is, at the foot of a rework, the button that asks a model
// for the one message of commits joined with theirs. It is there whether
// any are or not, off when none is: a button that came and went as what
// becomes of the commits is chosen would move them under the pointer.
func (a *App) joinedFromAI(c *ui.Context, d *rework) {
	if !a.aiHere() {
		return
	}
	if d.aiBusy {
		turning(c, a.aiColor())
		ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
		if ui.Button(c, locales.AiStop()).Clicked() && d.aiStop != nil {
			stop := d.aiStop
			a.later(func() {
				stop()
				a.reworking.aiBusy, a.reworking.aiStop = false, nil
			})
		}
		return
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	tip := locales.AiJoinedTooltip(aiName(vendor))
	if vendor.Local {
		tip = locales.AiJoinedTooltipLocal()
	}
	if a.aiButton(c, locales.AiJoined(), tip, why(len(d.joins()) == 0, locales.OffNothingJoined())) {
		a.later(a.writeJoined)
	}
}
