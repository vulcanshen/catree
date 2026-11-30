package app

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// lfsKept is which files Git LFS keeps, as far as was asked: the files
// the lists show are asked of as they show, once each.
type lfsKept struct {
	is, asked map[string]bool
	want      []string
}

// lfsMark is, after the path of a file in a list, the mark of one Git
// LFS keeps. Whether it does is asked the first time the file shows.
func (a *App) lfsMark(c *ui.Context, path string, selected bool) {
	k := &a.lfs
	if k.asked == nil {
		k.is, k.asked = map[string]bool{}, map[string]bool{}
	}
	if !k.asked[path] {
		k.asked[path] = true
		if k.want = append(k.want, path); len(k.want) == 1 {
			a.later(a.askLFS) // once for all that show in this frame
		}
	}
	if !k.is[path] {
		return
	}
	t := c.Theme()
	// In the color of what is chosen, outlined: a file that is not what
	// it looks to be in the repository is to be seen at a glance.
	accent := a.look.ui.Accent // the lists tone theirs down
	color, back, edge := accent, theme.Mix(t.Background, accent, 0.20), theme.Mix(t.Background, accent, 0.60)
	if selected {
		color, back, edge = t.AccentText, theme.Mix(t.Accent, t.AccentText, 0.25), t.AccentText
	}
	ui.Row(c).Padding(1, 6).Radius(4).Shrink(0).Background(back).Border(1, edge).Tooltip(locales.LfsTooltip()).Children(func() {
		ui.Text(c, "LFS").FontSize(fs(11)).Bold().TextColor(color).SingleLine()
	})
}

// askLFS asks git which of the files that showed Git LFS keeps.
func (a *App) askLFS() {
	k := &a.lfs
	paths, repo := k.want, a.repo
	k.want = nil
	if len(paths) == 0 {
		return
	}
	a.Go(func() {
		kept := repo.LFS(paths)
		a.Post(func() {
			if a.repo != repo || a.lfs.is == nil {
				return
			}
			for path := range kept {
				a.lfs.is[path] = true
			}
		})
	})
}

// An lfsChange is what a diff shows of a file Git LFS keeps: how large
// it was and is, -1 for a side it is not on. Its lines are elsewhere.
type lfsChange struct {
	before, after int64
}

// lfsOf tells whether what a diff would show is a file Git LFS keeps:
// the repository has a pointer in its place, on one side or on both, and
// the work tree the file itself.
func (a *App) lfsOf(of *openFile, before, after string, binary bool) *lfsChange {
	was, wasPointer := git.LFSPointer(before)
	is, isPointer := git.LFSPointer(after)
	if !wasPointer && !isPointer {
		return nil
	}
	ch := &lfsChange{before: -1, after: -1}
	if wasPointer {
		ch.before = was
	} else if before != "" {
		return nil // text made a file of LFS: its lines are to be read
	}
	switch {
	case isPointer:
		ch.after = is
	case after != "":
		return nil // a file of LFS made text
	case binary && a.openEntry != nil:
		// The file itself, in the work tree, against its pointer.
		if info, err := os.Stat(filepath.Join(a.repo.Dir, filepath.FromSlash(of.path))); err == nil {
			ch.after = info.Size()
		}
	}
	return ch
}

// sized writes a size as people read one.
func sized(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f, u := float64(n), 0
	for f >= 1024 && u < len(units)-1 {
		f, u = f/1024, u+1
	}
	if u == 0 {
		return strconv.FormatInt(n, 10) + " B"
	}
	return strconv.FormatFloat(f, 'f', 1, 64) + " " + units[u]
}

// lfsView is what shows in place of the lines of a file Git LFS keeps.
func (a *App) lfsView(c *ui.Context, ch *lfsChange) {
	t := c.Theme()
	what := ""
	switch {
	case ch.before >= 0 && ch.after >= 0 && ch.before == ch.after:
		what = locales.DiffLfsSame(sized(ch.after))
	case ch.before >= 0 && ch.after >= 0:
		what = locales.DiffLfsChanged(sized(ch.before), sized(ch.after))
	case ch.after >= 0:
		what = locales.DiffLfsAdded(sized(ch.after))
	default:
		what = locales.DiffLfsRemoved(sized(ch.before))
	}
	ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, what)
		ui.Text(c, locales.DiffLfsHint()).FontSize(fs(12)).TextColor(t.TextMuted)
	})
}
