package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// A blame is a file line by line, each beside the commit that wrote it
// last, which replaces the graph.
type blame struct {
	file   fileAt
	rev    string // the commit the file is read at, "" for the work tree
	lines  []git.BlameLine
	err    error
	loaded bool
	list   ui.ListState
	row    int
}

// showBlame shows who wrote each line of a file: of what it was before,
// when it is deleted there.
func (a *App) showBlame(f fileAt) {
	a.closeDiff()
	rev := f.rev
	if f.gone {
		rev = "HEAD"
		if f.rev != "" {
			rev = f.rev + "^"
		}
	}
	b := &blame{file: f, rev: rev, row: -1}
	a.blame = b
	a.Go(func() {
		lines, err := a.repo.Blame(rev, f.path)
		a.Post(func() {
			if a.blame == b {
				b.lines, b.err, b.loaded = lines, err, true
			}
		})
	})
}

// The widths of what a line of a blame has before its text.
func blameAuthorW() float32 { return fs(120) }
func blameMarginW() float32 { return fs(64) + blameAuthorW() + fs(86) + 2*8 }

func (a *App) blameView(c *ui.Context) {
	t := c.Theme()
	b := a.blame
	about := locales.BlameNow()
	switch {
	case b.file.gone:
		about = locales.BlameBefore()
	case b.rev != "":
		about = locales.BlameAt(b.rev[:min(7, len(b.rev))])
	}
	ui.Column(c).Fill().Children(func() {
		a.viewBar(c, b.file.path, about, func() {
			if ui.Button(c, locales.HistoryButton()).Clicked() {
				a.later(func() { a.showHistory(b.file) })
			}
		})
		switch {
		case b.err != nil:
			message(c, b.err.Error(), t.Danger)
		case !b.loaded:
			message(c, locales.BlameLoading(), t.TextMuted)
		case len(b.lines) == 0:
			message(c, locales.BlameEmpty(), t.TextMuted)
		default:
			a.inList(c).Grow(1).FillWidth().Children(func() { a.blameList(c) })
		}
	})
}

func (a *App) blameList(c *ui.Context) {
	t := c.Theme()
	b := a.blame
	b.list.Selected = &b.row
	b.list.Label = func(i int) string { return b.lines[i].Text }
	digits := fs(float32(len(strconv.Itoa(len(b.lines))))*8 + 6)
	list := ui.List(c.Key("blame"), &b.list, len(b.lines)).Fill().Padding(2, listInset).Label(locales.BlameLabel())
	list.Rows(func(row ui.ListRow) {
		rc, i := row.Context, row.Index
		l := b.lines[i]
		// What a commit wrote in a run of lines is said on the first.
		first := i == 0 || b.lines[i-1].Hash != l.Hash
		muted := t.TextMuted
		if row.Selected() {
			muted = t.AccentText
		}
		line := ui.Row(rc).Height(fs(21)).AlignItems(ui.Center).Gap(8).Padding(0, 8)
		if first && i > 0 {
			line.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X, r.Y, r.X+r.W, r.Y, 1, t.Border)
			})
		}
		if l.Hash != "" {
			line.Tooltip(l.Subject)
			line.ContextMenu(func(m *ui.Menu) {
				if _, ok := a.rowOf[l.Hash]; ok && m.Item(locales.MenuShowInGraph()).Chosen() {
					a.later(func() { a.reveal(l.Hash) })
				}
				if m.Item(locales.MenuCopySHA()).Chosen() {
					rc.WriteClipboard(l.Hash)
				}
			})
		}
		line.Children(func() {
			switch {
			case !first:
				ui.Box(rc).Width(blameMarginW()).Shrink(0)
			case l.Hash == "":
				ui.Text(rc, locales.BlameUncommitted()).Italic().Width(blameMarginW()).Shrink(0).MaxLines(1).TextColor(muted)
			default:
				ui.Text(rc, l.Hash[:7]).Font(mono()).FontSize(fs(12)).Width(fs(64)).Shrink(0).MaxLines(1).TextColor(muted)
				ui.Text(rc, l.Author).Width(blameAuthorW()).Shrink(0).MaxLines(1).TextColor(muted)
				ui.Text(rc, l.When.Format("2006-01-02")).Width(fs(86)).Shrink(0).MaxLines(1).TextColor(muted)
			}
			ui.Text(rc, strconv.Itoa(i+1)).Font(mono()).FontSize(fs(12)).Width(digits).Shrink(0).TextAlign(ui.End).
				MaxLines(1).TextColor(muted)
			ui.Text(rc, strings.ReplaceAll(l.Text, "\t", "    ")).Font(mono()).FontSize(fs(12.5)).Grow(1).Shrink(1).MaxLines(1).
				PreserveSpaces()
		})
	})
	if list.Changed() && b.row >= 0 && b.row < len(b.lines) {
		if hash := b.lines[b.row].Hash; hash != "" {
			a.later(func() { a.pick(hash) })
		}
	}
}
