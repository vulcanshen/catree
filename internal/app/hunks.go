package app

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/locales"
)

// partly reports whether the diff shown is of an uncommitted change that
// can be staged, or unstaged, a part at a time: a file changed on both
// sides, not one added or deleted whole.
func (a *App) partly() bool {
	e := a.openEntry
	if e == nil || a.doing.Kind != "" {
		return false
	}
	// A link is where it points, whole: a part of it written would go
	// into the file it points to.
	if at, err := os.Lstat(filepath.Join(a.repo.Dir, filepath.FromSlash(e.Path))); err == nil && at.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if a.openStaged {
		return e.Staged == 'M'
	}
	return e.Unstaged == 'M'
}

// hunkActions are the buttons on the change under the pointer, in the
// diff of an uncommitted change: one stages that change alone, or takes
// it alone out of what is staged, and one throws it away, of what is not
// staged.
func (a *App) hunkActions(c *ui.Context, bar ui.Element, h *editor.DiffHunkActions) {
	t := c.Theme()
	label := locales.HunkStage()
	if a.openStaged {
		label = locales.HunkUnstage()
	}
	index := h.Index
	button := func(key, label string) bool {
		btn := ui.ButtonBase(c).Key(key).Padding(1, t.Space(2)).Radius(t.Radius-2).
			Background(t.Surface).Border(1, t.Border).Label(label)
		btn.Children(func() { ui.Text(c, label).FontSize(max(11, t.FontSize-2)) })
		return btn.Clicked()
	}
	bar.Row().Gap(4).Children(func() {
		if button("hunk", label) {
			a.later(func() { a.applyPart(inHunk(a.diff, index)) })
		}
		if !a.openStaged && button("discard", locales.HunkDiscard()) {
			a.later(func() { a.discardPart(inHunk(a.diff, index)) })
		}
	})
}

// A chosen says of a line of a side of the diff whether it is among those
// an action is for.
type chosen func(side editor.DiffSide, line int) bool

// inHunk chooses the lines of the change with that number.
func inHunk(d *editor.DiffState, i int) chosen {
	if d == nil {
		return nil
	}
	hunks := d.Hunks()
	if i < 0 || i >= len(hunks) {
		return nil
	}
	h := hunks[i]
	return func(side editor.DiffSide, line int) bool {
		if side == editor.DiffOld {
			return line >= h.OldStart && line < h.OldEnd
		}
		return line >= h.NewStart && line < h.NewEnd
	}
}

// inLines chooses the lines selected by their numbers, which are of one
// side.
func inLines(r editor.DiffLineRange) chosen {
	return func(side editor.DiffSide, line int) bool { return side == r.Side && line >= r.Start && line <= r.End }
}

// selectedChanges is how many of the lines chosen are changes: lines the old side loses or the new side gains.
func (a *App) selectedChanges() (r editor.DiffLineRange, n int) {
	if a.diff == nil || !a.partly() {
		return r, 0
	}
	r, ok := a.diff.SelectedLines()
	if !ok {
		return r, 0
	}
	for _, h := range a.diff.Hunks() {
		from, to := h.NewStart, h.NewEnd
		if r.Side == editor.DiffOld {
			from, to = h.OldStart, h.OldEnd
		}
		n += max(0, min(to, r.End+1)-max(from, r.Start))
	}
	return r, n
}

// linesOf cuts a text into its lines as the diff counts them, each with
// what ends it: a line feed, a carriage return and one, or a carriage
// return alone. What is after the last is a line too, be it empty.
func linesOf(text string) []string {
	var lines []string
	from := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' || text[i] == '\r' && (i+1 == len(text) || text[i+1] != '\n') {
			lines = append(lines, text[from:i+1])
			from = i + 1
		}
	}
	return append(lines, text[from:])
}

// lineCount is how many lines a text has, as the diff counts them.
func lineCount(text string) int {
	lines := linesOf(text)
	if lines[len(lines)-1] == "" {
		return len(lines) - 1
	}
	return len(lines)
}

// part is the text between the two of a diff: the old one with the
// changes chosen, when with is set, or the new one without them. A line
// chosen on the old side is one the change deletes, and on the new side
// one it adds.
func part(oldText, newText string, hunks []editor.DiffHunk, of chosen, with bool) string {
	oldLines, newLines := linesOf(oldText), linesOf(newText)
	var b strings.Builder
	write := func(lines []string) {
		for _, line := range lines {
			b.WriteString(line)
		}
	}
	oldAt, newAt := 0, 0
	for _, h := range hunks {
		if with {
			write(oldLines[oldAt:h.OldStart])
		} else {
			write(newLines[newAt:h.NewStart])
		}
		// What is left of the old lines, then what there is of the new.
		for i := h.OldStart; i < h.OldEnd; i++ {
			if of(editor.DiffOld, i) != with {
				b.WriteString(oldLines[i])
			}
		}
		for i := h.NewStart; i < h.NewEnd; i++ {
			if of(editor.DiffNew, i) == with {
				b.WriteString(newLines[i])
			}
		}
		oldAt, newAt = h.OldEnd, h.NewEnd
	}
	if with {
		write(oldLines[oldAt:])
	} else {
		write(newLines[newAt:])
	}
	return b.String()
}

// applyHunk stages the change of the diff with that number, or unstages
// it.
func (a *App) applyHunk(i int) { a.applyPart(inHunk(a.diff, i)) }

// applyPart stages the changes chosen of the diff, or unstages them: the
// index gets the file with them in, or out.
func (a *App) applyPart(of chosen) {
	if a.diff == nil || !a.partly() || of == nil {
		return
	}
	e, staged := *a.openEntry, a.openStaged
	// Staged, old is HEAD and new the index, which loses the changes;
	// else old is the index, which gains them, and new the file.
	text := part(a.diffOld, a.diffNew, a.diff.Hunks(), of, !staged)
	a.changeKeeping(e.Path, staged, func() error { return a.repo.StageText(e.Path, text) })
}

// discardPart throws away the changes chosen of the diff of what is not
// staged: the file loses them. It is a step, as the discard of a file.
func (a *App) discardPart(of chosen) {
	if a.diff == nil || !a.partly() || a.openStaged || a.ops == nil || of == nil {
		return
	}
	e := *a.openEntry
	text := part(a.diffOld, a.diffNew, a.diff.Hunks(), of, false)
	a.changeKeeping(e.Path, false, func() error { return a.ops.DiscardText(e.Path, e.Path, text) })
}

// A linePick follows the presses of the pointer on the lines of a diff,
// which choose them: one line by a click, more by a drag or a click with
// Shift, from the line the press began at.
type linePick struct {
	width  float32 // of the diff, as last built
	held   bool    // a press lasts
	side   editor.DiffSide
	anchor int
	set    bool // the anchor is of a press on this diff
}

// lineAt is the line of the diff at a place in its box, and its side: by
// where the lines show, not by the caret, which a press on the number of
// a line takes to the start of the next.
func (a *App) lineAt(x, y float32, side editor.DiffSide, known bool) (editor.DiffSide, int) {
	d := a.diff
	if !known {
		left := d.SplitPercent
		if left == 0 {
			left = 50
		}
		side = editor.DiffNew
		if x < a.lines.width*left/100 {
			side = editor.DiffOld
		}
	}
	text := a.diffNew
	if side == editor.DiffOld {
		text = a.diffOld
	}
	count := lineCount(text)
	at := float64(y) + d.ScrollY()
	// The last line whose top is not under the place.
	line := sort.Search(count, func(i int) bool { return d.LineTop(side, i) > at }) - 1
	return side, max(line, 0)
}

// dragLines chooses the lines from where a press began to where the
// pointer is, in the box of the diff, while the press lasts: the diff is
// not shown the moves of the pointer, and asks where it is as it builds.
func (a *App) dragLines(x, y float32) {
	if l := &a.lines; l.held && a.diff != nil {
		_, line := a.lineAt(x, y, l.side, true)
		a.diff.SetSelectedLines(editor.DiffLineRange{Side: l.side, Start: min(l.anchor, line), End: max(l.anchor, line)}, true)
	}
}

// observeDiff sees what comes to the diff: the presses that choose its
// lines, when they can be staged alone, and the Undo and Redo of the
// menus, which the text of the diff, having the keyboard, would take for
// edits of its own, and has none.
func (a *App) observeDiff(ev ui.InputEvent) {
	l := &a.lines
	switch ev.Kind {
	case ui.InputPointerDown:
		// But on the scroll bar, at the end.
		if ev.Button != 0 || a.diff == nil || !a.partly() || ev.X > l.width-14 {
			return
		}
		side, line := a.lineAt(ev.X, ev.Y, 0, false)
		if !(ev.Mods&ui.Shift != 0 && l.set && l.side == side) {
			l.side, l.anchor, l.set = side, line, true
		}
		l.held = true
		a.diff.SetSelectedLines(editor.DiffLineRange{Side: side, Start: min(l.anchor, line), End: max(l.anchor, line)}, true)
	case ui.InputPointerUp:
		l.held = false
	case ui.InputCommand:
		switch ev.Text {
		case "undo":
			a.Undo()
		case "redo":
			a.Redo()
		}
	}
}

// linesBar says, over the diff of an uncommitted change, that its lines
// can be chosen, and has what to do with those chosen.
func (a *App) linesBar(c *ui.Context) {
	if !a.partly() {
		return
	}
	t := c.Theme()
	r, n := a.selectedChanges()
	// As high with the hint as with the buttons: the lines under it stay
	// where the pointer chose them.
	ui.Row(c).Height(fs(40)).Padding(0, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		if n == 0 {
			ui.Text(c, locales.LinesHint()).FontSize(fs(12)).TextColor(t.TextMuted).Grow(1).Shrink(1).MaxLines(1)
			return
		}
		ui.Text(c, locales.LinesSelected(n)).FontSize(fs(12)).Grow(1).Shrink(1).MaxLines(1)
		label := locales.LinesStage()
		if a.openStaged {
			label = locales.LinesUnstage()
		}
		if ui.Button(c, label).Clicked() {
			a.later(func() { a.applyPart(inLines(r)) })
		}
		if !a.openStaged && ui.Button(c, locales.LinesDiscard()).Clicked() {
			a.later(func() { a.discardPart(inLines(r)) })
		}
	})
	ui.Divider(c)
}

// changeKeeping changes the index as change does, then shows the same
// file again, on the same side, if it still has changes there.
func (a *App) changeKeeping(path string, staged bool, do func() error) {
	if a.busy {
		return
	}
	a.busy = true
	a.Go(func() {
		err := do()
		status, statusErr := a.repo.Status()
		doing := a.repo.Progress()
		a.Post(func() {
			a.busy = false
			a.commitErr = ""
			if err = firstError(err, statusErr); err != nil {
				a.commitErr = a.saying(applog.Git, err)
				return
			}
			a.closeDiff()
			a.setDoing(doing)
			a.setStatus(status)
			a.reopen(path, staged)
		})
	})
}

// reopen shows the diff of a file's uncommitted change, and selects its
// row in the list of its side.
func (a *App) reopen(path string, staged bool) {
	row := 0
	clash := false
	for _, e := range a.status {
		if !staged && e.Path == path {
			clash = e.Unstaged == 'U'
		}
	}
	for _, e := range a.status {
		side := e.Unstaged
		if staged {
			side = e.Staged
		}
		// The files in conflict are a list of their own.
		if side == 0 || (!staged && (side == 'U') != clash) {
			continue
		}
		if e.Path == path {
			if clash {
				a.clashRow = row
				a.clashes.Choose(row)
			} else if staged {
				a.stagedRow = row
				a.staged.Choose(row)
			} else {
				a.unstagedRow = row
				a.unstaged.Choose(row)
			}
			a.openChange(e, staged)
			return
		}
		row++
	}
}
