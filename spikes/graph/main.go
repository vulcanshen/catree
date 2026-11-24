// Spike 1: the commit graph of a large repo in MyGo's native UI.
//
//	go run . /path/to/repo
//
// CATREE_AUTOSCROLL=n scrolls n rows every frame to the end, then prints
// the frame times and exits; CATREE_FROM=row starts measuring at that row
// and CATREE_FRAMES=n stops after n frames. MYGO_FRAME_STATS=all logs
// MyGo's own.
package main

import (
	"fmt"
	"log"
	"math/bits"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	rowH     = 24
	laneW    = 14
	maxLanes = 40 // lanes drawn; wider rows are clipped
)

var palette = []ui.Color{
	ui.Hex("#4c9aff"), ui.Hex("#f5a524"), ui.Hex("#36b37e"), ui.Hex("#e5484d"),
	ui.Hex("#a36bf2"), ui.Hex("#12a5b8"), ui.Hex("#e668a7"), ui.Hex("#8a9a1c"),
}

type app struct {
	commits []commit
	graph   graph
	list    ui.ListState
	status  string

	want       atomic.Int64 // the loader reads on while it has fewer rows
	done       bool
	firstRows  time.Duration
	layoutTime time.Duration
	heap       uint64

	step   int // rows scrolled each frame, 0 for none
	from   int // the row measuring starts at
	limit  int // frames measured, 0 for all to the end
	pos    int
	last   time.Time
	frames []time.Duration
}

func (a *app) view(c *ui.Context) {
	if a.step > 0 {
		a.autoscroll(c)
	}
	if _, last := a.list.Visible(); int64(last+ahead) > a.want.Load() {
		a.want.Store(int64(last + ahead))
	}
	t := c.Theme()
	graphW := float32(min(a.graph.lanes, maxLanes))*laneW + laneW
	ui.Column(c).Fill().Children(func() {
		ui.Text(c, a.status).Padding(6, 12).FontSize(12).TextColor(t.TextMuted)
		ui.List(c, &a.list, len(a.commits), func(i int) {
			cm := &a.commits[i]
			ui.Row(c).Height(rowH).AlignItems(ui.Center).Gap(10).Padding(0, 12, 0, 0).Children(func() {
				ui.Box(c).Size(graphW, rowH).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(r, 0, func() { a.drawRow(p, r, i, t.Background) })
				})
				ui.Text(c, cm.subject).Grow(1).Shrink(1).MaxLines(1)
				ui.Text(c, cm.author).Width(150).MaxLines(1).TextColor(t.TextMuted)
				ui.Text(c, time.Unix(cm.when, 0).Format("2006-01-02")).Width(80).TextColor(t.TextMuted)
				ui.Text(c, cm.hash[:7]).Width(64).TextColor(t.TextMuted)
			})
		}).Grow(1)
	})
}

func (a *app) drawRow(p *ui.Painter, r ui.Rect, i int, bg ui.Color) {
	x := func(lane int32) float32 { return r.X + laneW + float32(lane)*laneW }
	color := func(lane int32) ui.Color { return palette[int(lane)%len(palette)] }
	top, mid, bottom := r.Y, r.Y+r.H/2, r.Y+r.H
	for m := a.graph.through[i] & (1<<maxLanes - 1); m != 0; m &= m - 1 {
		lane := int32(bits.TrailingZeros64(m))
		p.Line(x(lane), top, x(lane), bottom, 2, color(lane))
	}
	for _, e := range a.graph.edges[a.graph.start[i]:a.graph.start[i+1]] {
		if e.from >= maxLanes && e.to >= maxLanes {
			continue
		}
		xf, xt := x(e.from), x(e.to)
		switch {
		case e.part == partTop:
			p.Line(xf, top, xf, mid, 2, color(e.from))
		case e.from == e.to:
			p.Line(xf, mid, xf, bottom, 2, color(e.to))
		default:
			var path ui.Path
			path.MoveTo(xf, mid).QuadTo(xt, mid, xt, bottom)
			p.StrokePath(&path, 2, color(e.to))
		}
	}
	col := a.graph.col[i]
	var dot ui.Path
	p.FillPath(dot.Circle(x(col), mid, 5), bg)
	dot.Reset()
	p.FillPath(dot.Circle(x(col), mid, 3.5), color(col))
}

func (a *app) autoscroll(c *ui.Context) {
	c.Invalidate()
	if a.pos < a.from { // get there first, unmeasured
		a.pos = max(0, min(a.pos+5000, a.from, len(a.commits)-1))
		a.list.ScrollTo(a.pos, ui.Start)
		return
	}
	now := time.Now()
	if !a.last.IsZero() {
		a.frames = append(a.frames, now.Sub(a.last))
	}
	a.last = now
	if a.done && a.pos >= len(a.commits)-1 || a.limit > 0 && len(a.frames) >= a.limit {
		fmt.Printf("rows %d to %d of %d, %d a frame\n", a.from, a.pos, len(a.commits), a.step)
		report(a.frames)
		os.Exit(0)
	}
	a.pos = max(0, min(a.pos+a.step, len(a.commits)-1))
	a.list.ScrollTo(a.pos, ui.Start)
}

func report(frames []time.Duration) {
	if len(frames) == 0 {
		return
	}
	slices.Sort(frames)
	at := func(q float64) time.Duration { return frames[int(float64(len(frames)-1)*q)] }
	over := 0
	for _, d := range frames {
		if d > 17*time.Millisecond {
			over++
		}
	}
	fmt.Printf("%d frames: median %v, p95 %v, p99 %v, max %v, %d over 17 ms\n",
		len(frames), at(0.5), at(0.95), at(0.99), frames[len(frames)-1], over)
}

// ahead is how many rows are loaded beyond the last one in view.
const ahead = 20000

func main() {
	repo := "."
	if len(os.Args) > 1 {
		repo = os.Args[1]
	}
	a := &app{status: "loading…"}
	a.step, _ = strconv.Atoi(os.Getenv("CATREE_AUTOSCROLL"))
	a.from, _ = strconv.Atoi(os.Getenv("CATREE_FROM"))
	a.limit, _ = strconv.Atoi(os.Getenv("CATREE_FRAMES"))
	a.want.Store(ahead)

	mygo.App.WhenReady(func() {
		t0 := time.Now()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:   "Catree spike: graph",
			Width:   1200,
			Height:  800,
			Content: ui.View(a.view),
		})
		go func() {
			var loaded int64
			err := streamCommits(repo, func(cs []commit) {
				for loaded >= a.want.Load() {
					time.Sleep(10 * time.Millisecond)
				}
				loaded += int64(len(cs))
				first := loaded == int64(len(cs))
				win.Update(func() {
					if first {
						a.firstRows = time.Since(t0)
					}
					t := time.Now()
					a.commits = append(a.commits, cs...)
					a.graph.add(cs)
					a.layoutTime += time.Since(t)
					a.setStatus(false)
				})
			})
			if err != nil {
				log.Fatal(err)
			}
			win.Update(func() { a.setStatus(true) })
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) setStatus(done bool) {
	if done || len(a.commits)%50000 == 0 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		a.heap = m.HeapAlloc >> 20
	}
	state := "more as you scroll"
	if done {
		state = "all loaded"
	}
	a.status = fmt.Sprintf("%d commits (%s) · first rows after %v · layout %v in all · %d lanes at the widest · heap %d MB",
		len(a.commits), state, a.firstRows.Round(time.Millisecond), a.layoutTime.Round(time.Millisecond), a.graph.lanes, a.heap)
	if done {
		a.done = true
		fmt.Println(a.status)
	}
}
