package app

import (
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
	ui.List(c.Key("sidebar"), &a.sideUI, len(a.side)).Fill().Label(locales.SidebarLabel()).
		Rows(func(row ui.ListRow) {
			rc, r := row.Context, a.side[row.Index]
			if r.ref == nil {
				ui.Text(rc, r.title).FontSize(11).Bold().TextColor(t.TextMuted).
					Padding(10, 12, 4, 12).FillWidth().Background(t.Background)
				return
			}
			line := ui.Row(rc).Padding(4, 12, 4, 20).Gap(6).FillWidth().Children(func() {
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
		})
}

const (
	rowH     = 26
	laneW    = 14
	maxLanes = 30 // lanes drawn; wider rows are clipped
)

var palette = []ui.Color{
	ui.Hex("#4c9aff"), ui.Hex("#f5a524"), ui.Hex("#36b37e"), ui.Hex("#e5484d"),
	ui.Hex("#a36bf2"), ui.Hex("#12a5b8"), ui.Hex("#e668a7"), ui.Hex("#8a9a1c"),
}

func laneColor(lane int32) ui.Color { return palette[int(lane)%len(palette)] }

func (a *App) graphView(c *ui.Context) {
	t := c.Theme()
	if len(a.commits) == 0 {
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
	a.list.Key = func(i int) any { return a.commits[i].Hash }
	a.list.Label = func(i int) string { return a.commits[i].Subject }
	a.list.Selected = &a.chosen
	list := ui.List(c.Key("graph"), &a.list, len(a.commits)).Fill().Label(locales.GraphLabel())
	list.Rows(func(row ui.ListRow) {
		rc, i := row.Context, row.Index
		cm := &a.commits[i]
		muted := t.TextMuted
		if row.Selected() {
			muted = t.AccentText // on the selection's color
		}
		ui.Row(rc).Height(rowH).AlignItems(ui.Center).Gap(8).Padding(0, 12, 0, 0).Children(func() {
			ui.Box(rc).Size(graphW, rowH).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Clip(r, 0, func() { drawRow(p, r, &a.graph, i, t.Background) })
			})
			for _, ref := range a.refsAt[cm.Hash] {
				refBadge(rc, ref, row.Selected())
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

// refBadge shows a ref beside its commit; selected says the row has the
// selection's color behind it.
func refBadge(c *ui.Context, ref git.Ref, selected bool) {
	t := c.Theme()
	b := ui.Text(c, ref.Name).FontSize(11).MaxLines(1).Padding(1, 6).Radius(4)
	switch {
	case selected:
		b.Border(1, t.AccentText).TextColor(t.AccentText)
		if ref.Head {
			b.Bold()
		}
	case ref.Head:
		b.Background(t.Accent).TextColor(t.AccentText).Bold()
	case ref.Kind == git.Tag:
		b.Border(1, t.Warning).TextColor(t.Text)
	case ref.Kind == git.Remote:
		b.Border(1, t.Border).TextColor(t.TextMuted)
	default:
		b.Border(1, t.Accent).TextColor(t.Text)
	}
}

func drawRow(p *ui.Painter, r ui.Rect, g *graph.Graph, i int, bg ui.Color) {
	x := func(lane int32) float32 { return r.X + laneW + float32(lane)*laneW }
	top, mid, bottom := r.Y, r.Y+r.H/2, r.Y+r.H
	for m := g.Through(i) & (1<<maxLanes - 1); m != 0; m &= m - 1 {
		lane := int32(bits.TrailingZeros64(m))
		p.Line(x(lane), top, x(lane), bottom, 2, laneColor(lane))
	}
	for _, e := range g.Edges(i) {
		if e.From >= maxLanes && e.To >= maxLanes {
			continue
		}
		xf, xt := x(e.From), x(e.To)
		switch {
		case e.Part == graph.Top:
			p.Line(xf, top, xf, mid, 2, laneColor(e.From))
		case e.From == e.To:
			p.Line(xf, mid, xf, bottom, 2, laneColor(e.To))
		default:
			var path ui.Path
			path.MoveTo(xf, mid).QuadTo(xt, mid, xt, bottom)
			p.StrokePath(&path, 2, laneColor(e.To))
		}
	}
	lane := g.Lane(i)
	var dot ui.Path
	p.FillPath(dot.Circle(x(lane), mid, 5.5), bg)
	dot.Reset()
	p.FillPath(dot.Circle(x(lane), mid, 4), laneColor(lane))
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
		ui.Text(c, locales.DetailFiles(len(d.Files))).FontSize(11).Bold().TextColor(t.TextMuted).Padding(10, 12, 4, 12)
		a.files.Selected = &a.fileRow
		a.files.Label = func(i int) string { return d.Files[i].Path }
		ui.List(c.Key("files"), &a.files, len(d.Files)).Grow(1).FillWidth().Label(locales.DetailFilesLabel()).
			Rows(func(row ui.ListRow) {
				rc, fc := row.Context, d.Files[row.Index]
				line := ui.Row(rc).Padding(4, 12).Gap(8).FillWidth().Children(func() {
					status := statusColor(t, fc.Status)
					if row.Selected() {
						status = t.AccentText
					}
					ui.Text(rc, string(fc.Status)).Font("monospace").Bold().Width(12).TextColor(status)
					ui.Text(rc, fc.Path).MaxLines(1).Grow(1).Shrink(1)
				})
				if line.RowClicked() {
					a.openDiff(fc)
				}
			})
	})
}

func statusColor(t *ui.Theme, status byte) ui.Color {
	switch status {
	case 'A':
		return t.Success
	case 'D':
		return t.Danger
	case 'R', 'C':
		return t.Accent
	}
	return t.Warning
}

func (a *App) diffView(c *ui.Context) {
	t := c.Theme()
	fc := a.open
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Padding(6, 12).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
			if ui.Button(c, locales.DiffBack()).Clicked() {
				a.closeDiff()
			}
			ui.Column(c).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, fc.Path).Bold().MaxLines(1)
				if fc.OldPath != "" {
					ui.Text(c, locales.DiffRenamedFrom(fc.OldPath)).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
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
