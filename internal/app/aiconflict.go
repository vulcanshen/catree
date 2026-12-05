package app

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/conflict"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A conflictAI is what a model was asked of one conflict: while it is,
// the way to stop it; then what it would put there and why, or why
// nothing came.
type conflictAI struct {
	asking bool
	stop   func()
	has    bool
	lines  string
	why    string
	err    string
}

// aiMostAround is how many lines on each side of a conflict a model is
// shown, to tell what the conflict is in.
const aiMostAround = 40

// theirsOf names the side being brought in as a model is told of it.
func theirsOf(b conflict.Block) string {
	if b.TheirsName == "" {
		return "the other side"
	}
	return b.TheirsName
}

// conflictQuestion is what a model is asked of one conflict: what each
// side has there, the lines around it, and the file it is in. The sides
// are named to it by ours and theirs.
func conflictQuestion(path, before, after string, b conflict.Block, ours, theirs, language string) (system, user string) {
	system = "You resolve one git merge conflict. Answer in exactly this form and with nothing else:\n<why>\nOne or two sentences on what you kept of each side, and why. It must say what <result> really has: check each value against it.\n</why>\n<result>\nThe lines that replace the conflict, as they are to be in the file.\n</result>"
	var w strings.Builder
	w.WriteString("Resolve the conflict below, in the file " + path + ".\n\n")
	w.WriteString("Keep what each side meant to do when both can be kept together. When they cannot, keep the side that fits the lines around the conflict, and say in <why> what is lost. Write no line that neither side has, beyond what joining them takes. Keep the indentation and the style of the file. Leave out the conflict markers, and change nothing outside the conflict: the lines around it are shown only to tell what it is in. When both sides are to go, leave <result> empty.\n\n")
	w.WriteString("Write what is in <why> in " + language + ", for the person who will decide: plainly, without \"we\". Call the sides " + ours + ", in the words of that language, and " + theirs + ", never ours or theirs. Leave as they are the names of things in the code, each between backticks.\n\n")
	last := func(text string) string {
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		return strings.Join(lines[max(len(lines)-aiMostAround, 0):], "\n")
	}
	first := func(text string) string {
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		return strings.Join(lines[:min(len(lines), aiMostAround)], "\n")
	}
	if before != "" {
		w.WriteString("The lines before the conflict:\n<before>\n" + last(before) + "\n</before>\n\n")
	}
	w.WriteString("What " + ours + " has there:\n<ours>\n" + b.Ours + "</ours>\n\n")
	w.WriteString("What is being brought in (" + theirs + ") has there:\n<theirs>\n" + b.Theirs + "</theirs>\n\n")
	if after != "" {
		w.WriteString("The lines after the conflict:\n<after>\n" + first(after) + "\n</after>\n")
	}
	return system, w.String()
}

// aiSays is the language a model is told to speak to the user in, which
// is not what it writes for the repository: the one set, or else the
// app's own.
func (a *App) aiSays() string {
	if told := a.aiLanguage(); told != "" {
		return told
	}
	tag := i18n.Locale()
	for _, l := range aiLanguages {
		if tag == l.tag || strings.HasPrefix(tag, l.tag+"-") {
			return l.told
		}
	}
	return "English"
}

// conflictAnswer reads what a model answered of a conflict: the lines it
// would put there, whole, and why. False when it has none to read, or
// left the marks of a conflict in them.
func conflictAnswer(text string) (lines, why string, ok bool) {
	from, to := strings.Index(text, "<result>"), strings.LastIndex(text, "</result>")
	if from < 0 || to < from {
		return "", "", false
	}
	lines = strings.Trim(text[from+len("<result>"):to], "\r\n")
	if fenced := unfenced(lines); fenced != strings.TrimSpace(lines) {
		lines = fenced
	}
	for _, line := range strings.Split(lines, "\n") {
		// Not the line of equal signs: a heading of Markdown is one.
		for _, mark := range []string{"<<<<<<<", ">>>>>>>"} {
			if _, is := conflictMark(line, mark); is {
				return "", "", false
			}
		}
	}
	if a, b := strings.Index(text, "<why>"), strings.Index(text, "</why>"); a >= 0 && b > a {
		why = strings.TrimSpace(text[a+len("<why>") : b])
	}
	return lines, why, true
}

// conflictMark tells whether a line is a mark of a conflict, as git
// writes one: the mark alone, or with a name after a space.
func conflictMark(line, mark string) (string, bool) {
	rest, ok := strings.CutPrefix(line, mark)
	if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\r' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// askConflict asks a model what the conflict of that number, of the file
// being resolved, is to become. What it answers is shown under the
// conflict, to be taken or not: nothing is picked for the user.
func (a *App) askConflict(n int) {
	h, r := a.AI, a.resolve
	if !a.aiHere() || r == nil || n >= len(r.ai) || r.ai[n].asking {
		return
	}
	// The conflict of that number, and what is around it.
	var b conflict.Block
	before, after := "", ""
	at := -1
	for i, blk := range r.blocks {
		if !blk.Conflict {
			continue
		}
		if at++; at == n {
			b = blk
			if i > 0 && !r.blocks[i-1].Conflict {
				before = r.blocks[i-1].Text
			}
			if i+1 < len(r.blocks) && !r.blocks[i+1].Conflict {
				after = r.blocks[i+1].Text
			}
		}
	}
	if len(b.Ours)+len(b.Theirs) > aiMostDiff {
		r.ai[n] = conflictAI{err: locales.AiConflictTooLong()}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.ai[n] = conflictAI{asking: true, stop: cancel}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	q := ai.Question{Base: a.aiBase(), Model: a.Settings.AIModel}
	ours, theirs := a.sidesTold(b)
	q.System, q.User = conflictQuestion(r.path, before, after, b, ours, theirs, a.aiSays())
	if !vendor.Local && h.Key != nil {
		q.Key = h.Key(vendor.ID)
	}
	a.Go(func() {
		text, err := a.ask(ctx, q, nil)
		stopped := ctx.Err() != nil
		cancel()
		a.Post(func() {
			if a.resolve != r {
				return // another file since
			}
			lines, why, ok := conflictAnswer(text)
			switch {
			case stopped || errors.Is(err, context.Canceled):
				r.ai[n] = conflictAI{}
			case err != nil:
				r.ai[n] = conflictAI{err: aiError(err)}
			case !ok:
				r.ai[n] = conflictAI{err: locales.AiConflictUnreadable()}
			default:
				r.ai[n] = conflictAI{has: true, lines: lines, why: why}
			}
		})
	})
}

// conflictFromAIButton is, under a conflict, the button that asks a
// model what it is to become.
func (a *App) conflictFromAIButton(c *ui.Context, r *resolving, n int) {
	if !a.aiHere() || n >= len(r.ai) {
		return
	}
	vendor, _ := ai.VendorOf(a.Settings.AIVendor)
	tip := locales.AiConflictTooltip(aiName(vendor))
	if vendor.Local {
		tip = locales.AiConflictTooltipLocal()
	}
	if a.aiButton(c, locales.AiConflict(), tip, why(r.ai[n].asking, locales.OffBusy())) {
		a.later(func() { a.askConflict(n) })
	}
}

// conflictFromAI is what shows under a conflict of what a model was
// asked of it: that it is being asked, why nothing came, or what it
// would put there and why, with the way to take it, which is to have
// typed it, and the way to leave it.
func (a *App) conflictFromAI(c *ui.Context, r *resolving, n int) {
	if n >= len(r.ai) {
		return
	}
	t, got, color := c.Theme(), &r.ai[n], a.aiColor()
	switch {
	case got.asking:
		ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
			turning(c, color)
			ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(color).Shrink(1).SingleLine()
			if ui.Button(c, locales.AiStop()).Clicked() && got.stop != nil {
				got.stop()
			}
		})
	case got.err != "":
		ui.Text(c, got.err).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(4)
	case got.has:
		ui.Column(c).Gap(6).Padding(8, 10).Radius(6).FillWidth().Border(1, theme.Mix(t.Background, color, 0.55)).
			Background(theme.Mix(t.Background, color, 0.08)).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Icon(c, iconAI).FontSize(fs(13)).TextColor(color)
				ui.Text(c, locales.AiConflictGot()).FontSize(fs(11)).Bold().TextColor(color).Grow(1).Shrink(1).MaxLines(1)
				if ui.PrimaryButton(c, locales.AiConflictTake()).Tooltip(locales.AiConflictTakeTooltip()).Clicked() {
					lines := got.lines
					a.later(func() {
						r.typed[n], r.typing[n] = lines, true
						r.ai[n] = conflictAI{}
					})
				}
				if ui.Button(c, locales.AiConflictLeave()).Clicked() {
					a.later(func() { r.ai[n] = conflictAI{} })
				}
			})
			// Why, in words; then, apart and as code is shown, the lines
			// themselves: one is read, the other is what goes in the file.
			if got.why != "" {
				a.prose(c.Key("why"), got.why)
			}
			if got.lines == "" {
				ui.Text(c, locales.AiConflictNothing()).FontSize(fs(12)).Italic().TextColor(t.TextMuted)
				return
			}
			ui.Text(c, locales.AiConflictLines()).FontSize(fs(11)).Bold().TextColor(t.TextMuted)
			ui.Column(c).FillWidth().Padding(4, 2).Radius(6).Border(1, t.Border).Background(t.Background).Children(func() {
				a.codeOf(c.Key("lines"), r.path, got.lines)
			})
		})
	}
}
