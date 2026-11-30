package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/git"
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
			ui.Text(c, locales.AiNaming()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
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
// joined into one: their messages, the oldest first, and the format set
// for the repository.
func joinedQuestion(messages []string, language, format string) (system, user string) {
	system = "You write git commit messages. Answer with the commit message alone: no explanation before or after it, no quotation marks around it, no code fence."
	var b strings.Builder
	b.WriteString("These commits are being joined into one. Write the one commit message that says what they do together.\n\n")
	if format = strings.TrimSpace(format); format != "" {
		b.WriteString("The team set this format for commit messages. Follow it exactly:\n<format>\n" + format + "\n</format>\n\n")
	} else {
		b.WriteString("Write it as these messages are written: the same tense, length, and prefixes if they have any.\n\n")
	}
	b.WriteString("Say what the joined commit does, not the steps it took: a commit that only fixes or undoes part of another is not worth a line of its own. State only what the messages say. Never invent a ticket or issue number, a name or a reason: keep those the messages have.\n\n")
	if language != "" {
		b.WriteString("Write the message in " + language + ", whatever language the messages are in. Leave as they are the names of files and of things in the code, and conventional prefixes such as feat or fix.\n\n")
	} else {
		b.WriteString("Write it in the language the messages are written in.\n\n")
	}
	b.WriteString("The messages of the commits, the oldest first, each between <message> tags:\n")
	for _, m := range messages {
		b.WriteString("<message>\n" + m + "\n</message>\n")
	}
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

// writeJoined asks a model for the one message of row i and of the rows
// joined to it. The message becomes that of the row, to be changed, and
// the others are joined without theirs, which it says already.
func (a *App) writeJoined(i int) {
	h, d := a.AI, &a.reworking
	into := d.joined(i)
	if !a.aiHere() || d.aiRow != "" || len(into) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	target := d.rows[i].Hash
	d.aiRow, d.aiStop, d.aiErr = target, cancel, ""
	// The oldest first: the row itself, then those over it.
	type one struct {
		hash, subject, body string
		known               bool
	}
	commits := []one{{target, d.rows[i].subject, d.rows[i].body, d.rows[i].action == git.Reword && d.rows[i].known}}
	others := map[string]bool{}
	for _, k := range into {
		commits = append(commits, one{hash: d.rows[k].Hash, subject: d.rows[k].Subject})
		others[d.rows[k].Hash] = true
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	repo, language, format := a.repo, a.aiLanguage(), a.repoSet().CommitFormat
	a.Go(func() {
		var messages []string
		for _, cm := range commits {
			body := cm.body
			if !cm.known {
				body = repo.Body(cm.hash)
			}
			messages = append(messages, strings.TrimSpace(cm.subject+"\n\n"+strings.TrimSpace(body)))
		}
		q.System, q.User = joinedQuestion(messages, language, format)
		if !vendor.Local && h.Key != nil {
			q.Key = h.Key(vendor.ID)
		}
		text, err := h.Ask(ctx, q, nil)
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			d := &a.reworking
			if d.aiRow != target {
				return // another dialog since
			}
			d.aiRow, d.aiStop = "", nil
			subject, body, _ := strings.Cut(unfenced(text), "\n")
			subject = strings.TrimSpace(subject)
			switch {
			case stopped || errors.Is(err, context.Canceled):
				return
			case err != nil:
				d.aiErr = aiError(err)
				return
			case subject == "":
				d.aiErr = locales.AiWroteNothing()
				return
			}
			for k := range d.rows {
				switch row := &d.rows[k]; {
				case row.Hash == target:
					row.action, row.subject, row.body = git.Reword, subject, strings.TrimSpace(body)
					row.asked, row.known = true, true
				case others[row.Hash] && row.action == git.Squash:
					row.action = git.Fixup
				}
			}
		})
	})
}

// joinedFromAI is, under a row of a rework that others are joined to
// with their messages, the button that asks a model for the one message
// of them all.
func (a *App) joinedFromAI(c *ui.Context, d *rework, i int) {
	if !a.aiHere() || len(d.joined(i)) == 0 {
		return
	}
	ui.Row(c.Key("ai")).Gap(6).AlignItems(ui.Center).FillWidth().Padding(0, 0, 3, max(0, d.inset)).Children(func() {
		if d.aiRow == d.rows[i].Hash {
			turning(c, a.aiColor())
			ui.Text(c, locales.AiWriting()).FontSize(fs(12)).TextColor(a.aiColor()).Shrink(1).SingleLine()
			if ui.Button(c, locales.AiStop()).Clicked() && d.aiStop != nil {
				d.aiStop()
			}
			return
		}
		vendor, _ := ai.VendorOf(a.Settings.AIVendor)
		tip := locales.AiJoinedTooltip(aiName(vendor))
		if vendor.Local {
			tip = locales.AiJoinedTooltipLocal()
		}
		if a.aiButton(c, locales.AiJoined(), tip, why(d.aiRow != "", locales.OffBusy())) {
			a.later(func() { a.writeJoined(i) })
		}
	})
}
