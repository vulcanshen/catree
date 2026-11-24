package app

import (
	"math"
	"math/bits"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/graph"
	"github.com/vulcanshen/catree/locales"
)

// A sideRow is a row of the sidebar: a section's title, or a ref.
type sideRow struct {
	title string
	ref   *git.Ref
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	a.sideUI.Selected = &a.sideRow
	a.sideUI.Header = func(i int) bool { return a.side[i].ref == nil }
	a.sideUI.Label = func(i int) string {
		if r := a.side[i].ref; r != nil {
			return r.Name
		}
		return a.side[i].title
	}
	ui.List(c.Key("sidebar"), &a.sideUI, len(a.side)).Fill().Label(locales.SidebarLabel()).Background(a.look.sidebar).
		Rows(func(row ui.ListRow) {
			rc, r := row.Context, a.side[row.Index]
			if r.ref == nil {
				sectionTitle(rc, r.title).FillWidth().Background(a.look.sidebar)
				return
			}
			line := ui.Row(rc).Padding(4, 12, 4, 6).Gap(4).AlignItems(ui.Center).FillWidth().Children(func() {
				// A paw print before the branch checked out: the cat stands there.
				head, color := r.ref.Head, t.Accent
				if a.look.ui != nil {
					color = a.look.ui.Accent // the lists tone theirs down
				}
				ui.Box(rc).Size(13, 13).Draw(func(p *ui.Painter, b ui.Rect) {
					if head {
						drawPaw(p, b.X+b.W/2, b.Y+b.H/2, b.W, 0, color)
					}
				})
				name := ui.Text(rc, r.ref.Name).MaxLines(1).Shrink(1)
				if r.ref.Head {
					name.Bold()
				}
				if r.ref.Note != "" {
					ui.Text(rc, r.ref.Note).MaxLines(1).Grow(1).Shrink(1).TextColor(t.TextMuted)
				}
			})
			if line.RowClicked() {
				a.reveal(r.ref.Hash)
			}
			a.refMenu(line, *r.ref)
		})
}

// sectionTitle is the small heading over a list.
func sectionTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(11).Bold().TextColor(c.Theme().TextMuted).Padding(10, 12, 4, 12)
}

const (
	rowH     = 30
	laneW    = 30
	maxLanes = 14 // lanes drawn; wider rows are clipped
)

func (a *App) graphView(c *ui.Context) {
	t := c.Theme()
	rows := min(a.offset()+len(a.commits), a.graph.Len())
	if rows == 0 {
		msg := locales.GraphLoading()
		if a.loaded {
			msg = locales.GraphEmpty()
		}
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, msg).TextColor(t.TextMuted)
		})
		return
	}
	graphW := float32(min(a.graph.Lanes(), maxLanes))*laneW + laneW
	a.list.Key = func(i int) any {
		if cm := a.commitAt(i); cm != nil {
			return cm.Hash
		}
		return wipKey
	}
	a.list.Label = func(i int) string {
		if cm := a.commitAt(i); cm != nil {
			return cm.Subject
		}
		return locales.WipTitle()
	}
	a.list.Selected = &a.chosen
	list := ui.List(c.Key("graph"), &a.list, rows).Fill().Label(locales.GraphLabel())
	list.Rows(func(row ui.ListRow) {
		rc, i := row.Context, row.Index
		cm := a.commitAt(i)
		muted := t.TextMuted
		if row.Selected() {
			muted = t.AccentText // on the selection's color
		}
		line := ui.Row(rc).Height(rowH).AlignItems(ui.Center).Gap(8).Padding(0, 12, 0, 0)
		if cm != nil {
			line.ContextMenu(func(m *ui.Menu) { a.commitMenu(rc, m, cm) })
		}
		line.Children(func() {
			ui.Box(rc).Size(graphW, rowH).Draw(func(p *ui.Painter, r ui.Rect) {
				lk := rowLook{dots: a.Settings.DotNodes(), lines: a.Settings.PlainLines(), hollow: cm == nil}
				if cm != nil {
					lk.merge, lk.seed = len(cm.Parents) > 1, cm.Hash
				}
				p.Clip(r, 0, func() { drawRow(p, r, &a.graph, i, lk, a.color) })
			})
			if cm == nil {
				ui.Text(rc, locales.WipTitle()).Italic().MaxLines(1).Shrink(1)
				ui.Text(rc, locales.WipFiles(len(a.status))).Grow(1).Shrink(1).MaxLines(1).TextColor(muted)
				return
			}
			for _, ref := range a.refsAt[cm.Hash] {
				a.refMenu(refBadge(rc, ref, row.Selected(), a.refColor(ref)), ref)
			}
			ui.Text(rc, cm.Subject).Grow(1).Shrink(1).MaxLines(1)
			ui.Text(rc, cm.Author).Width(130).MaxLines(1).TextColor(muted)
			ui.Text(rc, cm.When.Format("2006-01-02")).Width(78).TextColor(muted)
			ui.Text(rc, cm.Hash[:7]).Font("monospace").FontSize(12).Width(60).TextColor(muted)
		})
	})
	if list.Changed() {
		a.showDetail()
	}
}

// refBadge shows a ref beside its commit: a branch, a remote's too, with
// a paw print of the color of its commit's lane, and a tag with a tag.
// Selected says the row has the selection's color behind it.
func refBadge(c *ui.Context, ref git.Ref, selected bool, lane ui.Color) ui.Element {
	t := c.Theme()
	b := ui.Row(c).AlignItems(ui.Center).Gap(3).Padding(1, 6, 1, 4).Radius(4).Shrink(1)
	text, mark, bold := t.Text, lane, false
	switch {
	case selected:
		b.Border(1, t.AccentText)
		text, mark, bold = t.AccentText, t.AccentText, ref.Head
	case ref.Head:
		b.Background(lane)
		text, mark, bold = t.Background, t.Background, true
	case ref.Kind == git.Tag:
		b.Border(1, t.Warning)
		mark = t.Warning
	case ref.Kind == git.Remote:
		b.Border(1, t.Border)
		text = t.TextMuted
	default:
		b.Border(1, lane)
	}
	return b.Children(func() {
		if ref.Kind == git.Tag {
			ui.Box(c).Size(12, 12).Draw(func(p *ui.Painter, r ui.Rect) {
				drawTag(p, r.X+r.W/2, r.Y+r.H/2, r.H, mark)
			})
		} else {
			ui.Box(c).Size(10, 10).Draw(func(p *ui.Painter, r ui.Rect) {
				drawPaw(p, r.X+r.W/2, r.Y+r.H/2, r.W, 0, mark)
			})
		}
		name := ui.Text(c, ref.Name).FontSize(11).MaxLines(1).Shrink(1).TextColor(text)
		if bold {
			name.Bold()
		}
	})
}

// A rowLook is how a row of the graph is drawn.
type rowLook struct {
	dots   bool   // commits are dots, rather than paw prints
	lines  bool   // the paths are lines, rather than trails of prints
	hollow bool   // the row of changes not yet committed
	merge  bool   // a commit with several parents
	seed   string // what mixes the colors of a merge's print: its hash
}

// drawRow draws a row of the graph: the lanes passing by, the paths to
// and from its commit, and the commit itself. Nothing is painted behind
// them, so a row looks the same selected, under the pointer or neither.
//
// The paths are trails of small paw prints going up, toward the newer
// commits, a step left then a step right; or lines. Where a trail comes
// to the commit from another lane, it crosses the lower half of the row
// sideways. A commit is a paw print, lighter for changes not yet
// committed, and a merge a larger one, of the colors of the two branches
// it joins; or a dot, a ring for changes not yet committed. Either paths
// go with either commits.
//
// Color gives the color of a tag of the graph: that of a branch.
func drawRow(p *ui.Painter, r ui.Rect, g *graph.Graph, i int, lk rowLook, color func(tag int32) ui.Color) {
	x := func(lane int32) float32 { return r.X + laneW + float32(lane)*laneW }
	top, mid, bottom := r.Y, r.Y+r.H/2, r.Y+r.H
	own := g.Lane(i)
	// How far from its middle the commit reaches: lines stop there, as
	// nothing behind the commit hides them.
	reach := float32(nodePaw)/2 + 1
	switch {
	case lk.dots:
		reach = 0 // a dot sits on its line
	case lk.merge:
		reach = mergePaw/2 + 1
	}

	// The paths that cross to the commit from other lanes. They cross
	// where the lanes have a step, crossStep, which the lanes crossed
	// leave to them: one print there, not two.
	type crossing struct {
		from, to float32 // the middle of the parent's lane, and where the commit begins
		c        ui.Color
	}
	const crossStep = stepsPerRow/2 + 0 // the first of the lower half
	stepY := func(k int) float32 { return top + r.H*(float32(k)+0.5)/stepsPerRow }
	var crossings []crossing
	joined := int32(-1) // the tag of the first path that comes from another lane
	for _, e := range g.Edges(i) {
		if e.Part != graph.Bottom || e.To == own {
			continue
		}
		if joined < 0 {
			joined = e.Tag
		}
		if e.To >= maxLanes && own >= maxLanes {
			continue
		}
		side := float32(1) // the side of the commit the parent's lane is on
		if e.To < own {
			side = -1
		}
		crossings = append(crossings, crossing{
			from: x(e.To), to: x(own) + side*reach,
			c: color(e.Tag),
		})
	}

	// crossed reports whether a path crosses the lane at lx.
	crossed := func(lx float32) bool {
		for _, k := range crossings {
			if lx >= min(k.from, k.to)-1 && lx <= max(k.from, k.to)+1 {
				return true
			}
		}
		return false
	}
	// The part of a lane from y0 down to y1. In a trail, the commit is
	// the step of its own lane.
	straight := func(lane int32, y0, y1 float32, c ui.Color) {
		if lk.lines {
			if lane == own { // up to the commit, or down from it
				if y0 < mid {
					y1 = min(y1, mid-reach)
				} else {
					y0 = max(y0, mid+reach)
				}
			}
			p.Line(x(lane), y0, x(lane), y1, 2, c)
			return
		}
		if lane == own {
			return
		}
		// Left, right, left, right: an even number to a row, so the next
		// row starts on the same foot.
		for k := range stepsPerRow {
			if y := stepY(k); y > y0 && y < y1 && !(k == crossStep && crossed(x(lane))) {
				step(p, x(lane), y, 0, k%2 == 0, c)
			}
		}
	}
	for m := g.Through(i) & (1<<maxLanes - 1); m != 0; m &= m - 1 {
		lane := int32(bits.TrailingZeros64(m))
		straight(lane, top, bottom, color(g.ThroughTag(i, lane)))
	}
	for _, e := range g.Edges(i) {
		if e.From >= maxLanes && e.To >= maxLanes {
			continue
		}
		xf, xt := x(e.From), x(e.To)
		switch {
		case e.Part == graph.Top:
			straight(e.From, top, mid, color(e.Tag))
		case e.From == e.To:
			straight(e.To, mid, bottom, color(e.Tag))
		case lk.lines:
			side := float32(1)
			if xt < xf {
				side = -1
			}
			var path ui.Path
			path.MoveTo(xf+side*reach, mid).QuadTo(xt, mid, xt, bottom)
			p.StrokePath(&path, 2, color(e.Tag))
		}
	}
	if !lk.lines {
		// The trails crossing to the commit: sideways steps from the
		// parent's lane, as close as those of a lane, up to the commit.
		const gap = float32(rowH) / stepsPerRow
		for _, k := range crossings {
			dir := float32(1) // the way the steps go
			heading := math.Pi / 2
			if k.to < k.from {
				dir, heading = -1, -math.Pi/2
			}
			n := 0
			for sx := k.from; (k.to-sx)*dir > stepPaw/2; sx += dir * gap {
				step(p, sx, stepY(crossStep), heading, n%2 == 0, k.c)
				n++
			}
		}
	}

	c := color(g.Tag(i))
	other := c // of the path that comes from another lane
	if joined >= 0 {
		other = color(joined)
	}
	switch {
	case lk.dots:
		var dot ui.Path
		dot.Circle(x(own), mid, 4)
		if lk.hollow {
			var ring ui.Path
			p.StrokePath(ring.Circle(x(own), mid, 3.25), 1.5, c)
		} else {
			p.FillPath(&dot, c)
		}
	case lk.merge:
		drawMixedPaw(p, x(own), mid, mergePaw, c, other, lk.seed)
	case joined >= 0 && !lk.hollow:
		// A path comes to it from another lane: of the colors of both
		// lanes, as a merge is, though no larger than any commit.
		drawMixedPaw(p, x(own), mid, nodePaw, c, other, lk.seed)
	default:
		if lk.hollow {
			c.A = 110
		}
		drawPaw(p, x(own), mid, nodePaw, 0, c)
	}
}

func (a *App) detailView(c *ui.Context) {
	t := c.Theme()
	d := a.detail
	if d == nil {
		ui.Column(c).Fill().Center().Padding(24).Children(func() {
			switch {
			case a.detailErr != nil:
				ui.Text(c, a.detailErr.Error()).TextColor(t.Danger).Selectable()
			case a.detailFor == "":
				ui.Text(c, locales.DetailNone()).TextColor(t.TextMuted).TextAlign(ui.Center)
			}
		})
		return
	}
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Padding(12).Gap(6).FillWidth().Children(func() {
			ui.Text(c, d.Subject).FontSize(15).Bold().Selectable()
			if d.Body != "" {
				ui.Text(c, d.Body).Selectable()
			}
			ui.Text(c, d.Author+" <"+d.Email+">").TextColor(t.TextMuted).Selectable()
			ui.Text(c, d.When.Format("2006-01-02 15:04")).TextColor(t.TextMuted)
			ui.Text(c, d.Hash).Font("monospace").FontSize(12).TextColor(t.TextMuted).Selectable()
			if len(d.Parents) > 0 {
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, locales.DetailParents(len(d.Parents))).TextColor(t.TextMuted)
					for _, p := range d.Parents {
						ui.Text(c, p[:7]).Font("monospace").FontSize(12).TextColor(t.TextMuted)
					}
				})
			}
		})
		ui.Divider(c)
		sectionTitle(c, locales.DetailFiles(len(d.Files)))
		a.files.Selected = &a.fileRow
		a.files.Label = func(i int) string { return d.Files[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("files"), &a.files, len(d.Files)).Fill().Label(locales.DetailFilesLabel()).
				Rows(func(row ui.ListRow) {
					fc := d.Files[row.Index]
					if fileRow(row, fc.Status, fc.Path, nil).RowClicked() {
						a.openCommitFile(fc)
					}
				})
		})
	})
}

// fileRow is a row of a list of files: the letter of its status, its
// path, and what more builds after them.
func fileRow(row ui.ListRow, status byte, path string, more func()) ui.Element {
	rc := row.Context
	t := rc.Theme()
	return ui.Row(rc).Padding(3, 12).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		color := statusColor(t, status)
		if row.Selected() {
			color = t.AccentText
		}
		ui.Text(rc, string(status)).Font("monospace").Bold().Width(12).TextColor(color)
		ui.Text(rc, path).MaxLines(1).Grow(1).Shrink(1)
		if more != nil {
			more()
		}
	})
}

func statusColor(t *ui.Theme, status byte) ui.Color {
	switch status {
	case 'A', '?':
		return t.Success
	case 'D', 'U':
		return t.Danger
	case 'R', 'C':
		return t.Accent
	}
	return t.Warning
}

// stagingView is the right panel for the uncommitted changes: what is
// not staged, what is, the message and the button that commits.
func (a *App) stagingView(c *ui.Context) {
	t := c.Theme()
	var unstaged, staged []git.StatusEntry
	for _, e := range a.status {
		if e.Unstaged != 0 {
			unstaged = append(unstaged, e)
		}
		if e.Staged != 0 {
			staged = append(staged, e)
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyEnter) {
		a.commit()
	}
	section := func(title, all string, enabled bool, do func()) {
		ui.Row(c).AlignItems(ui.Center).Padding(6, 8, 6, 12).FillWidth().Children(func() {
			ui.Text(c, title).FontSize(11).Bold().TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, all).Disabled(!enabled || a.busy).Clicked() {
				do()
			}
		})
	}
	ui.Column(c).Fill().Children(func() {
		section(locales.StagingUnstaged(len(unstaged)), locales.StagingStageAll(), len(unstaged) > 0,
			func() { a.change(a.repo.StageAll) })
		a.unstaged.Selected = &a.unstagedRow
		a.unstaged.Key = func(i int) any { return unstaged[i].Path }
		a.unstaged.Label = func(i int) string { return unstaged[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("unstaged"), &a.unstaged, len(unstaged)).Fill().Label(locales.StagingUnstaged(len(unstaged))).
				Rows(func(row ui.ListRow) {
					e := unstaged[row.Index]
					line := fileRow(row, e.Unstaged, e.Path, func() {
						if ui.Button(row.Context, "+").Label(locales.StagingStage(e.Path)).Disabled(a.busy).Clicked() {
							a.change(func() error { return a.repo.Stage(e.Path) })
						}
					})
					if line.RowClicked() {
						a.stagedRow = -1
						a.openChange(e, false)
					}
				})
		})
		ui.Divider(c)
		section(locales.StagingStaged(len(staged)), locales.StagingUnstageAll(), len(staged) > 0,
			func() { a.change(a.repo.UnstageAll) })
		a.staged.Selected = &a.stagedRow
		a.staged.Key = func(i int) any { return staged[i].Path }
		a.staged.Label = func(i int) string { return staged[i].Path }
		a.inList(c).Grow(1).FillWidth().Children(func() {
			ui.List(c.Key("staged"), &a.staged, len(staged)).Fill().Label(locales.StagingStaged(len(staged))).
				Rows(func(row ui.ListRow) {
					e := staged[row.Index]
					line := fileRow(row, e.Staged, e.Path, func() {
						if ui.Button(row.Context, "−").Label(locales.StagingUnstage(e.Path)).Disabled(a.busy).Clicked() {
							a.change(func() error { return a.repo.Unstage(e.Path) })
						}
					})
					if line.RowClicked() {
						a.unstagedRow = -1
						a.openChange(e, true)
					}
				})
		})
		ui.Divider(c)
		ui.Column(c).Padding(10, 12, 12, 12).Gap(8).FillWidth().Children(func() {
			ui.TextArea(c, &a.message).Placeholder(locales.CommitMessage()).Label(locales.CommitMessage()).
				Height(96).FillWidth()
			if a.commitErr != "" {
				ui.Text(c, a.commitErr).FontSize(12).TextColor(t.Danger).Selectable().MaxLines(8)
			}
			if ui.PrimaryButton(c, locales.CommitButton()).Disabled(!a.canCommit()).FillWidth().Clicked() {
				a.commit()
			}
		})
	})
}

func (a *App) diffView(c *ui.Context) {
	t := c.Theme()
	of := a.open
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(6, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
			if ui.Button(c, locales.DiffBack()).Clicked() {
				a.closeDiff()
			}
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, of.path).Bold().MaxLines(1)
				if of.oldPath != "" {
					ui.Text(c, locales.DiffRenamedFrom(of.oldPath)).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
				}
			})
		})
		ui.Divider(c)
		switch {
		case a.open == nil: // closed by the button, in this frame
		case a.diff != nil:
			editor.DiffView(c, a.diff).Grow(1).FillWidth()
		default:
			ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
				switch {
				case a.diffErr != nil:
					ui.Text(c, a.diffErr.Error()).TextColor(t.Danger).Selectable()
				case a.diffBinary:
					ui.Text(c, locales.DiffBinary()).TextColor(t.TextMuted)
				}
			})
		}
	})
}
