package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/conflict"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// A resolving is a file in conflict, shown conflict by conflict in place
// of the graph, with the side picked for each.
type resolving struct {
	path string
	// The file as it was read, which what is resolved is of.
	was    string
	blocks []conflict.Block
	picks  []conflict.Pick // one for each conflict, in order
	// What is typed for a conflict in place of its sides, when typing is
	// set for it.
	typed  []string
	typing []bool
	// What a model was asked of each conflict, in order.
	ai []conflictAI
	// What failed when it was last saved, said over it.
	err string
}

func (r *resolving) picked() int {
	n := 0
	for i, p := range r.picks {
		if p != conflict.None || r.typing[i] {
			n++
		}
	}
	return n
}

// text is the file with each conflict as it is resolved.
func (r *resolving) text() string {
	var b strings.Builder
	n := 0
	for _, blk := range r.blocks {
		switch {
		case !blk.Conflict:
			b.WriteString(blk.Text)
		case r.typing[n]:
			b.WriteString(r.typed[n])
			// Lines whole, as the sides are.
			if r.typed[n] != "" && !strings.HasSuffix(r.typed[n], "\n") {
				b.WriteString("\n")
			}
		default:
			b.WriteString(conflict.Resolve([]conflict.Block{blk}, []conflict.Pick{r.picks[n]}))
		}
		if blk.Conflict {
			n++
		}
	}
	return b.String()
}

// openConflict shows a file in conflict to resolve, or its diff when it
// has no markers to pick between: a binary file, or one a side deleted.
func (a *App) openConflict(e git.StatusEntry) {
	a.closeDiff()
	a.resolveLoad++
	load := a.resolveLoad
	a.Go(func() {
		text, binary, err := a.repo.WorkFile(e.Path)
		blocks, ok := conflict.Parse(text)
		a.Post(func() {
			if load != a.resolveLoad {
				return
			}
			if err != nil || binary || !ok {
				a.openChangeDiff(e, false)
				// Its row stays the one chosen among those in conflict.
				row := 0
				for _, other := range a.status {
					if other.Path == e.Path {
						a.clashRow = row
						a.clashes.Choose(row)
					}
					if other.Unstaged == 'U' {
						row++
					}
				}
				return
			}
			n := 0
			for _, b := range blocks {
				if b.Conflict {
					n++
				}
			}
			r := &resolving{path: e.Path, was: text, blocks: blocks, picks: make([]conflict.Pick, n), typed: make([]string, n), typing: make([]bool, n), ai: make([]conflictAI, n)}
			// Left half resolved, and the file as it was: gone on with.
			if left := a.resolved[e.Path]; left != nil && left.was == text {
				r = left
			}
			delete(a.resolved, e.Path)
			a.resolve = r
		})
	})
}

// saveResolved writes the file with the sides picked and stages it,
// which tells git the conflict is resolved. It stays as it was resolved
// until then: what could not be written, or staged, is said over it, and
// nothing of what was picked or typed is lost.
func (a *App) saveResolved() {
	r := a.resolve
	if r == nil || r.picked() < len(r.picks) || a.busy {
		return
	}
	text := r.text()
	a.busy, r.err = true, ""
	a.Go(func() {
		// Resolved by hand elsewhere meanwhile, or given up: what is
		// there is not this file any more, and is left.
		now, _, err := a.repo.WorkFile(r.path)
		// Written already, and not staged then, it is this one still.
		if err == nil && now != r.was && now != text {
			err = told(locales.ConflictMoved())
		}
		wrote := false
		if err == nil {
			err = a.repo.WriteWorkFile(r.path, text)
			wrote = err == nil
		}
		if err == nil {
			err = a.repo.Stage(r.path)
		}
		status, statusErr := a.repo.Status()
		doing := a.repo.Progress()
		a.Post(func() {
			a.busy = false
			if wrote {
				r.was = text // what is there now is this
			}
			// Left meanwhile, it is no longer what shows: what failed
			// is said where the commit is written, and what the user
			// went to is not closed.
			left := a.resolve != r
			if err := firstError(err, statusErr); err != nil {
				r.err = a.saying(applog.Git, err)
				if left {
					// Told away from the file, it says which it is of.
					a.commitErr = r.path + ": " + r.err
				}
				return
			}
			a.commitErr = ""
			if !left {
				a.closeDiff()
			}
			delete(a.resolved, r.path)
			a.setDoing(doing)
			a.setStatus(status)
			if !left {
				// One resolved, the next shows.
				a.toConflict()
			}
		})
	})
}

// edges keeps the lines of a text nearest a conflict: the last of what
// is before one, the first of what is after, three of each, with a mark
// where lines are left out.
func edges(text string, before, after bool) string {
	const keep = 3
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	switch {
	case before && after && len(lines) > 2*keep+1:
		lines = append(append(append([]string{}, lines[:keep]...), "⋯"), lines[len(lines)-keep:]...)
	case before && !after && len(lines) > keep:
		lines = append([]string{"⋯"}, lines[len(lines)-keep:]...)
	case after && !before && len(lines) > keep:
		lines = append(append([]string{}, lines[:keep]...), "⋯")
	}
	return strings.Join(lines, "\n")
}

func (a *App) conflictView(c *ui.Context) {
	t := c.Theme()
	r := a.resolve
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(6, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
			a.sideButton(c)
			if ui.Button(c, a.backWord()).Clicked() {
				a.later(a.closeDiff)
			}
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, r.path).Bold().MaxLines(1)
				ui.Text(c, locales.ConflictProgress(r.picked(), len(r.picks))).FontSize(fs(12)).TextColor(t.TextMuted).MaxLines(1)
			})
			if unless(c, ui.PrimaryButton(c, locales.ConflictSave()), either(why(r.picked() < len(r.picks), locales.OffUnpicked()), why(a.busy, locales.OffBusy()))).Clicked() {
				a.later(a.saveResolved)
			}
		})
		ui.Divider(c)
		if r.err != "" {
			ui.Text(c, r.err).FontSize(fs(12)).TextColor(t.Danger).Selectable().MaxLines(8).Padding(8, 12)
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Padding(12).Gap(10).FillWidth().Children(func() {
				n := 0
				for i, b := range r.blocks {
					if !b.Conflict {
						code(c, edges(b.Text, i > 0, i < len(r.blocks)-1)).TextColor(t.TextMuted).Padding(0, 10)
						continue
					}
					a.conflictBlock(c.Key(i), b, r, n)
					n++
				}
			})
		})
	})
}

func code(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).Font(mono()).FontSize(fs(12)).FillWidth()
}

// codeOf shows lines of a file in the colors of its language, as the
// diff of the file has them: the view that shows Markdown colors what is
// between fences, and is given the lines so, without the box and the
// button it puts around them.
func (a *App) codeOf(c *ui.Context, path, text string) ui.Element {
	lang := ""
	if l := editor.LanguageFor(path); l != nil {
		lang = strings.ToLower(l.Name)
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	a.codeMarkdown.WrapCode = true
	a.codeMarkdown.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) { b.Body(c) }
	return markdown.View(c, fence+lang+"\n"+text+"\n"+fence, &a.codeMarkdown).FillWidth()
}

// conflictBlock shows a conflict's two sides next to each other, each
// with the button that picks it, one that keeps both, and one to type
// what the conflict becomes, starting from both.
func (a *App) conflictBlock(c *ui.Context, b conflict.Block, r *resolving, n int) {
	t := c.Theme()
	pick, typing := &r.picks[n], r.typing[n]
	side := func(title, text, use string, mine conflict.Pick, color ui.Color) {
		on := !typing && (*pick == mine || *pick == conflict.Both)
		box := ui.Column(c).Grow(1).Basis(0).Shrink(1).Gap(6).Padding(8, 10).Radius(6).Border(1, t.Border)
		if on {
			box.Border(1, color).Background(theme.Mix(t.Background, color, 0.14))
		}
		box.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).FillWidth().Children(func() {
				ui.Text(c, title).FontSize(fs(11)).Bold().TextColor(color).Grow(1).Shrink(1).MaxLines(1)
				if ui.Button(c, use).Clicked() {
					*pick, r.typing[n] = mine, false
				}
			})
			if text == "" {
				ui.Text(c, locales.ConflictNothing()).FontSize(fs(12)).Italic().TextColor(t.TextMuted)
			} else {
				a.codeOf(c, r.path, strings.TrimSuffix(text, "\n"))
			}
		})
	}
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Row(c).Gap(10).FillWidth().Children(func() {
			// In a rebase the sides are not those of a merge: the left is
			// what the commits are moved onto, the right the commit moved.
			if a.rebaseSides() {
				side(locales.ConflictBase(a.doing.Onto), b.Ours, locales.ConflictUseBase(), conflict.Ours, t.Accent)
				side(locales.ConflictYours(b.TheirsName), b.Theirs, locales.ConflictUseYours(), conflict.Theirs, t.Success)
			} else {
				side(locales.ConflictOurs(), b.Ours, locales.ConflictUseOurs(), conflict.Ours, t.Accent)
				side(locales.ConflictTheirs(b.TheirsName), b.Theirs, locales.ConflictUseTheirs(), conflict.Theirs, t.Success)
			}
		})
		ui.Row(c).Gap(8).FillWidth().Children(func() {
			ui.Spacer(c)
			if ui.Button(c, a.bothWords()).Clicked() {
				*pick, r.typing[n] = conflict.Both, false
			}
			if unless(c, ui.Button(c, locales.ConflictType()), why(typing, locales.OffTyping())).Clicked() {
				// From what is picked, or both: less to type.
				from := *pick
				if from == conflict.None {
					from = conflict.Both
				}
				r.typed[n] = strings.TrimSuffix(conflict.Resolve([]conflict.Block{b}, []conflict.Pick{from}), "\n")
				r.typing[n] = true
			}
			a.conflictFromAIButton(c, r, n)
			ui.Spacer(c)
		})
		a.conflictFromAI(c, r, n)
		if typing {
			ui.Text(c, locales.ConflictTyped()).FontSize(fs(11)).Bold().TextColor(t.Warning)
			lines := strings.Count(r.typed[n], "\n") + 1
			ui.TextArea(c, &r.typed[n]).Label(locales.ConflictTyped()).Font(mono()).FontSize(fs(12)).
				Height(fs(float32(min(max(lines, 3), 16))*18 + 16)).FillWidth()
		}
	})
}
