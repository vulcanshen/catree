package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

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
	if a.openStaged {
		return e.Staged == 'M'
	}
	return e.Unstaged == 'M'
}

// hunkActions is the button on the change under the pointer, in the
// diff of an uncommitted change: it stages that change alone, or takes
// it alone out of what is staged.
func (a *App) hunkActions(c *ui.Context, bar ui.Element, h *editor.DiffHunkActions) {
	t := c.Theme()
	label := locales.HunkStage()
	if a.openStaged {
		label = locales.HunkUnstage()
	}
	index := h.Index
	bar.Row().Children(func() {
		btn := ui.ButtonBase(c).Key("hunk").Padding(1, t.Space(2)).Radius(t.Radius-2).
			Background(t.Surface).Border(1, t.Border).Label(label)
		btn.Children(func() { ui.Text(c, label).FontSize(max(11, t.FontSize-2)) })
		if btn.Clicked() {
			a.later(func() { a.applyHunk(index) })
		}
	})
}

// applyHunk stages the change of the diff with that number, or unstages
// it: the index gets the file with that change in, or out.
func (a *App) applyHunk(i int) {
	if a.diff == nil || !a.partly() {
		return
	}
	hunks := a.diff.Hunks()
	if i < 0 || i >= len(hunks) {
		return
	}
	h, e, staged := hunks[i], *a.openEntry, a.openStaged
	oldLines, newLines := strings.SplitAfter(a.diffOld, "\n"), strings.SplitAfter(a.diffNew, "\n")
	var text string
	if staged {
		// Old is HEAD and new the index, which loses the change.
		text = join(newLines[:h.NewStart], oldLines[h.OldStart:h.OldEnd], newLines[h.NewEnd:])
	} else {
		// Old is the index, which gains the change, and new the file.
		text = join(oldLines[:h.OldStart], newLines[h.NewStart:h.NewEnd], oldLines[h.OldEnd:])
	}
	a.changeKeeping(e.Path, staged, func() error { return a.repo.StageText(e.Path, text) })
}

func join(parts ...[]string) string {
	var b strings.Builder
	for _, part := range parts {
		for _, line := range part {
			b.WriteString(line)
		}
	}
	return b.String()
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
				a.commitErr = err.Error()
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
	for _, e := range a.status {
		side := e.Unstaged
		if staged {
			side = e.Staged
		}
		if side == 0 {
			continue
		}
		if e.Path == path {
			if staged {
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
