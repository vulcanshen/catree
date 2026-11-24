package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// lineH is the height of a line of the editors, in DIPs: the default font
// of 13 at the default line height of 1.5, which the editor rounds to
// whole DIPs.
const lineH = 20

// A region is a run of lines that differs between the panes: lines
// [m0,m1) of the middle against [o0,o1) of ours and [t0,t1) of theirs.
type region struct {
	m0, m1, o0, o1, t0, t1 int
	ours, theirs           bool // which side differs from the middle
}

// regions groups the changes of ours and of theirs against the middle,
// those that touch or overlap in the middle making one region.
func regions(ours, theirs []editor.DiffHunk) []region {
	var out []region
	i, j := 0, 0
	do, dt := 0, 0 // how far the sides' lines are below the middle's
	for i < len(ours) || j < len(theirs) {
		start := 1 << 62
		if i < len(ours) {
			start = ours[i].OldStart
		}
		if j < len(theirs) {
			start = min(start, theirs[j].OldStart)
		}
		r := region{m0: start, m1: start, o0: start + do, t0: start + dt}
		for {
			switch {
			case i < len(ours) && ours[i].OldStart <= r.m1:
				h := ours[i]
				r.m1, r.ours = max(r.m1, h.OldEnd), true
				do = h.NewEnd - h.OldEnd
				i++
				continue
			case j < len(theirs) && theirs[j].OldStart <= r.m1:
				h := theirs[j]
				r.m1, r.theirs = max(r.m1, h.OldEnd), true
				dt = h.NewEnd - h.OldEnd
				j++
				continue
			}
			break
		}
		r.o1, r.t1 = r.m1+do, r.m1+dt
		out = append(out, r)
	}
	return out
}

// A merge is three editors side by side, their lines aligned and
// scrolling together: ours and theirs to read, the middle to edit.
type merge struct {
	ours, mid, theirs *editor.State
	toOurs, toTheirs  *editor.DiffState // the middle against each side
	regions           []region
	version           uint64 // of the middle, as last aligned
	aligned           bool
	scroll            float64
	message           string // a commit message, to try input methods in a plain text area
}

func newMerge(ours, base, theirs, file string) *merge {
	lang := editor.LanguageFor(file)
	state := func(text string, readOnly bool) *editor.State {
		b := editor.NewBuffer(text)
		b.SetLanguage(lang)
		return &editor.State{Buffer: b, ReadOnly: readOnly, NoScrollPastEnd: true}
	}
	m := &merge{ours: state(ours, true), mid: state(base, false), theirs: state(theirs, true)}
	m.toOurs = &editor.DiffState{Old: m.mid.Buffer, New: m.ours.Buffer}
	m.toTheirs = &editor.DiffState{Old: m.mid.Buffer, New: m.theirs.Buffer}
	return m
}

var (
	conflictTint = ui.RGBA(229, 72, 77, 0.18)
	oursTint     = ui.RGBA(76, 154, 255, 0.18)
	theirsTint   = ui.RGBA(54, 179, 126, 0.18)
	fillerTint   = ui.RGBA(128, 128, 128, 0.10)
)

// align finds the regions again and gives each pane the room the tallest
// of the three takes, after an edit of the middle.
func (m *merge) align() {
	if v := m.mid.Buffer.Version(); m.aligned && v == m.version {
		return
	} else {
		m.version, m.aligned = v, true
	}
	m.regions = regions(m.toOurs.Hunks(), m.toTheirs.Hunks())
	var bo, bm, bt []editor.Block
	var lo, lm, lt []editor.LineBackground
	pane := func(blocks *[]editor.Block, tints *[]editor.LineBackground, from, to, rows int, tint ui.Color) {
		if to > from {
			*tints = append(*tints, editor.LineBackground{First: from, Last: to - 1, Color: tint})
		}
		if n := rows - (to - from); n > 0 {
			b := editor.Block{Line: to - 1, Height: float32(n) * lineH, Content: filler(n)}
			if to == 0 {
				b.Line, b.Above = 0, true
			}
			*blocks = append(*blocks, b)
		}
	}
	for _, r := range m.regions {
		tint := conflictTint
		switch {
		case !r.theirs:
			tint = oursTint
		case !r.ours:
			tint = theirsTint
		}
		rows := max(r.m1-r.m0, r.o1-r.o0, r.t1-r.t0)
		pane(&bo, &lo, r.o0, r.o1, rows, tint)
		pane(&bm, &lm, r.m0, r.m1, rows, tint)
		pane(&bt, &lt, r.t0, r.t1, rows, tint)
	}
	m.ours.LineBackgrounds, m.mid.LineBackgrounds, m.theirs.LineBackgrounds = lo, lm, lt
	m.ours.SetBlocks(bo)
	m.mid.SetBlocks(bm)
	m.theirs.SetBlocks(bt)
}

func filler(rows int) func(c *ui.Context, e ui.Element, b editor.Block) {
	return func(c *ui.Context, e ui.Element, b editor.Block) {
		e.Height(float32(rows) * lineH).Background(fillerTint)
	}
}

// follow scrolls the panes to the one the user scrolled.
func (m *merge) follow() {
	panes := []*editor.State{m.ours, m.mid, m.theirs}
	for _, p := range panes {
		if y := p.ScrollY(); y != m.scroll {
			m.scroll = y
			break
		}
	}
	for _, p := range panes {
		if p.ScrollY() != m.scroll {
			p.SetScrollY(m.scroll)
		}
	}
}

func (m *merge) conflicts() (n int) {
	for _, r := range m.regions {
		if r.ours && r.theirs {
			n++
		}
	}
	return n
}

func (m *merge) view(c *ui.Context) {
	m.align()
	m.follow()
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Textf(c, "%d regions, %d of them conflicts", len(m.regions), m.conflicts()).
			Padding(6, 12).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			for i, p := range []struct {
				title string
				st    *editor.State
			}{{"Current branch", m.ours}, {"Base → result", m.mid}, {"Incoming branch", m.theirs}} {
				ui.Column(c.Key(i)).Grow(1).Width(0).FillHeight().Children(func() {
					ui.Text(c, p.title).Padding(4, 12).FontSize(12).Bold()
					editor.View(c, p.st).Grow(1).FillWidth()
				})
			}
		})
		ui.Box(c).FillWidth().Padding(8, 12).Children(func() {
			ui.TextArea(c, &m.message).Placeholder("Commit message").Label("Commit message").
				Height(80).FillWidth()
		})
	})
}
