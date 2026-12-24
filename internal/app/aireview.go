package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/locales"
)

// A reviewFile is a file of a request as a model is shown it: the path
// it had before when it had another, and, for each of its lines that
// can be written on, the line of the file before it stands for, 0 when
// the request adds it.
type reviewFile struct {
	old   string
	lines map[int]int
}

var hunkAt = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)`)

// numbered writes a diff as a model is shown it, each line that can be
// written on before its number in the file as the request leaves it:
// counting the lines of a diff is what a model does worst. It tells
// which lines those are.
func numbered(diff string) (string, map[string]*reviewFile) {
	var b strings.Builder
	files := map[string]*reviewFile{}
	var f *reviewFile
	was, in := "", false
	o, n := 0, 0
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			f, in, was = nil, false, ""
		case !in && strings.HasPrefix(line, "--- "):
			was = strings.TrimPrefix(line[4:], "a/")
		case !in && strings.HasPrefix(line, "+++ "):
			path := strings.TrimPrefix(line[4:], "b/")
			if path == "/dev/null" {
				b.WriteString("\nFile removed: " + was + "\n")
				continue
			}
			f = &reviewFile{lines: map[int]int{}}
			if was != "/dev/null" && was != path {
				f.old = was
			}
			files[path] = f
			b.WriteString("\nFile: " + path + "\n")
		case strings.HasPrefix(line, "@@ "):
			m := hunkAt.FindStringSubmatch(line)
			if in = f != nil && m != nil; in {
				o, _ = strconv.Atoi(m[1])
				n, _ = strconv.Atoi(m[2])
				b.WriteString("...\n")
			}
		case in && strings.HasPrefix(line, "+"):
			f.lines[n] = 0
			fmt.Fprintf(&b, "%5d + %s\n", n, line[1:])
			n++
		case in && strings.HasPrefix(line, " "):
			f.lines[n] = o
			fmt.Fprintf(&b, "%5d   %s\n", n, line[1:])
			n, o = n+1, o+1
		case in && strings.HasPrefix(line, "-"):
			b.WriteString("      - " + line[1:] + "\n")
			o++
		}
	}
	return b.String(), files
}

// reviewQuestion is what a model is asked when it reads a request before
// the user does: the rules the user set for the repository, and what the
// request changes, its lines numbered.
func reviewQuestion(changes, title, language, rules string) (system, user string, cut bool) {
	system = "You review the changes of a pull request, which GitLab calls a merge request, against the rules a team set. Answer with JSON alone, no explanation and no code fence: an array of objects, each {\"file\": the path, \"line\": the number of the line, \"comment\": what to say there}. Answer [] when nothing in the changes breaks a rule."
	var b strings.Builder
	b.WriteString("Review the changes below against these rules, which the team set:\n<rules>\n" + strings.TrimSpace(rules) + "\n</rules>\n\n")
	b.WriteString("Comment only where the changes break one of the rules. Say nothing of what is fine: no praise, no summary, nothing the rules do not ask for.\n\n")
	b.WriteString("Each comment is on one line of a file as the request leaves it. The lines are shown with their numbers: one marked + is added, one with no mark is unchanged, and one marked - was removed and has no number. Give the number of the added line the comment is about, or of the nearest numbered line when it is about a removed one. Give the path as it is written after \"File:\". At most one comment on a line, and no more than 20 in all: keep those that matter most.\n\n")
	b.WriteString("In a comment, say which rule is broken and what to do instead, in one to three sentences. State only what the changes show: never guess at code you are not shown, and when a rule cannot be judged from what is shown, say nothing of it. Before you say that something is missing, such as a test or a check, look for it in every file shown: it is often in another file of the same request.\n\n")
	if language != "" {
		b.WriteString("Write the comments in " + language + ". Leave as they are the names of files and of things in the code.\n\n")
	} else {
		b.WriteString("Write the comments in the language the rules are written in.\n\n")
	}
	if title != "" {
		b.WriteString("The request is titled: " + title + "\n\n")
	}
	if len(changes) > aiMostDiff {
		changes, cut = changes[:aiMostDiff], true
		if i := strings.LastIndexByte(changes, '\n'); i > 0 {
			changes = changes[:i]
		}
		changes += "\n(The changes go on: the rest was too long to include.)"
	}
	b.WriteString("What the request changes:\n<changes>" + changes + "\n</changes>\n")
	return system, b.String(), cut
}

// An aiNote is something a model wants said on a line.
type aiNote struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Comment string `json:"comment"`
}

// reviewed reads what a model answered a review with, whatever it wrote
// around the list; false when there is no list to read.
func reviewed(text string) ([]aiNote, bool) {
	from, to := strings.IndexByte(text, '['), strings.LastIndexByte(text, ']')
	if from < 0 || to < from {
		return nil, false
	}
	var notes []aiNote
	if json.Unmarshal([]byte(text[from:to+1]), &notes) != nil {
		return nil, false
	}
	return notes, true
}

// keptFromAI makes of what a model wants said what is kept to be sent: on the
// lines it was shown, one on each. What it puts elsewhere is dropped,
// for neither host takes it.
func keptFromAI(notes []aiNote, files map[string]*reviewFile) []lineDraft {
	var drafts []lineDraft
	for _, note := range notes {
		f, body := files[note.File], strings.TrimSpace(note.Comment)
		if f == nil || body == "" {
			continue
		}
		before, ok := f.lines[note.Line]
		if !ok || slices.ContainsFunc(drafts, func(k lineDraft) bool { return k.path == note.File && k.line == note.Line }) {
			continue
		}
		drafts = append(drafts, lineDraft{path: note.File, line: note.Line, body: body, ai: true,
			at: forge.Place{Path: note.File, OldPath: f.old, Line: note.Line, OldLine: before}})
	}
	return drafts
}

// noReviewFromAI is why a model cannot be asked to read the request
// shown now, "" when it can.
func (a *App) noReviewFromAI(v *viewing) string {
	if v.submitting || !v.filesOf || v.base == "" {
		return locales.OffBusy()
	}
	return ""
}

// reviewFromAI has a model read the request shown against the rules the
// user set for the repository. What it would say is kept with what the
// user keeps to send: nothing is sent, and each is the user's to change
// or to take back.
func (a *App) reviewFromAI(v *viewing) {
	rules := strings.TrimSpace(a.repoSet().ReviewRules)
	if !a.aiHere() || rules == "" || v.aiReading || v.detail == nil || a.noReviewFromAI(v) != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.aiReading, v.aiStop, v.aiErr, v.aiSaid, v.aiCut = true, cancel, "", "", false
	q := a.aiQuestion()
	repo, from, to, title, language := a.repo, v.base, v.detail.Head, v.pull.Title, a.aiLanguage()
	done := func(drafts []lineDraft, said string, err error) {
		cancel()
		v.aiReading, v.aiStop = false, nil
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			v.aiErr = said
		default:
			// What it said the time before goes: it has read again. One
			// of the user's own being written again stays, at the place
			// it has among those left.
			if v.at != nil && v.at.draft > 0 {
				if n := v.at.draft; (n > len(v.drafts) || v.drafts[n-1].ai) && v.writing() {
					v.at.draft = 0 // written over since: the user's own now
				} else if n > len(v.drafts) || v.drafts[n-1].ai {
					v.at = nil
				} else {
					v.at.draft = 1
					for _, k := range v.drafts[:n-1] {
						if !k.ai {
							v.at.draft++
						}
					}
				}
			}
			for i := range drafts {
				drafts[i].head = to // the commit it read
			}
			v.drafts = append(slices.DeleteFunc(v.drafts, func(k lineDraft) bool { return k.ai }), drafts...)
			a.keepDrafts()
			v.aiSaid = said
		}
	}
	a.Go(func() {
		diff, err := repo.Changes(from, to)
		if err != nil {
			a.Post(func() { done(nil, a.explain(err), err) })
			return
		}
		changes, files := numbered(diff)
		var cut bool
		q.System, q.User, cut = reviewQuestion(changes, title, language, rules)
		text, err := a.ask(ctx, q, nil)
		a.Post(func() {
			switch notes, ok := reviewed(text); {
			case ctx.Err() != nil:
				done(nil, "", context.Canceled)
			case err != nil:
				done(nil, aiError(err), err)
			case !ok:
				done(nil, locales.AiReviewUnreadable(), errors.New("no list"))
			default:
				drafts := keptFromAI(notes, files)
				said := locales.AiReviewNothing()
				if len(drafts) > 0 {
					said = locales.AiReviewKept(strconv.Itoa(len(drafts)))
				}
				v.aiCut = cut
				done(drafts, said, nil)
			}
		})
	})
}

// reviewFromAIButton is, under a request, the button that has a model
// read it first. There is none where the user set no rules to read it
// against.
func (a *App) reviewFromAIButton(c *ui.Context, v *viewing) {
	if !a.aiShown() || strings.TrimSpace(a.repoSet().ReviewRules) == "" {
		return
	}
	if v.aiReading {
		ui.Row(c.Key("ai reading")).Gap(6).AlignItems(ui.Center).Children(func() {
			turning(c, a.aiColor())
			ui.Text(c, locales.AiWorking()).FontSize(fs(12)).TextColor(a.aiColor()).Grow(1).Shrink(1).SingleLine()
			if ui.Button(c, locales.AiStop()).Clicked() && v.aiStop != nil {
				v.aiStop()
			}
		})
		return
	}
	vendor := a.aiVendor()
	tip := locales.AiReviewTooltip(a.pullKind(), aiName(vendor))
	if vendor.Local {
		tip = locales.AiReviewTooltipLocal(a.pullKind())
	}
	if a.aiButton(c, locales.AiReview(), tip, a.noReviewFromAI(v)) {
		a.later(func() { a.reviewFromAI(v) })
	}
}

// reviewFromAINotes say how the reading of a model went: why it did not,
// how much it kept to be sent, and that it read a part only.
func (a *App) reviewFromAINotes(c *ui.Context, v *viewing) {
	t := c.Theme()
	if v.aiErr != "" {
		ui.Text(c, v.aiErr).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(4)
	}
	if v.aiSaid != "" && !v.aiReading {
		ui.Text(c, v.aiSaid).FontSize(fs(12)).TextColor(a.aiColor())
	}
	if v.aiCut && !v.aiReading && v.aiErr == "" {
		ui.Text(c, locales.AiCutReview()).FontSize(fs(12)).TextColor(t.Warning)
	}
}
