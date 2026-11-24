package main

import (
	"bufio"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

type commit struct {
	hash    string
	parents []string
	author  string
	when    int64
	subject string
}

// streamCommits reads every commit reachable from any ref, newest first,
// and passes them to emit in batches as git prints them. Emit may block to
// hold git back.
func streamCommits(repo string, emit func([]commit)) error {
	cmd := exec.Command("git", "-C", repo, "log", "--all", "--topo-order",
		"--format=%H%x09%P%x09%an%x09%at%x09%s")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	const batch = 2000
	cs := make([]commit, 0, batch)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		f := strings.SplitN(sc.Text(), "\t", 5)
		if len(f) < 5 {
			continue
		}
		when, _ := strconv.ParseInt(f[3], 10, 64)
		cs = append(cs, commit{hash: f[0], parents: strings.Fields(f[1]), author: f[2], when: when, subject: f[4]})
		if len(cs) == batch {
			emit(cs)
			cs = make([]commit, 0, batch)
		}
	}
	if len(cs) > 0 {
		emit(cs)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return cmd.Wait()
}

// loadCommits reads them all at once.
func loadCommits(repo string) ([]commit, error) {
	var all []commit
	err := streamCommits(repo, func(cs []commit) { all = append(all, cs...) })
	return all, err
}

// An edge is one line segment of the graph inside a row, between lanes.
type edge struct {
	from, to int32
	part     uint8
}

const (
	partTop    = iota // top of the row in lane from, to the commit's dot in lane to
	partBottom        // the commit's dot in lane from, to the bottom of the row in lane to
)

// graph is the lane layout of a list of commits: row i has its dot in lane
// col[i], draws edges[start[i]:start[i+1]], and through[i] has a bit for
// each of the first 64 lanes that passes by, top to bottom. Add lays out
// more commits below those it has.
type graph struct {
	col     []int32
	through []uint64
	start   []int32 // one more than col: the end of the last row
	edges   []edge
	lanes   int // the widest row

	waiting map[string]int32 // the lane waiting for each commit
	free    []int32          // lanes no longer used, lowest last
	occ     uint64           // the first 64 lanes in use
}

func bit(lane int32) uint64 {
	if lane >= 64 {
		return 0
	}
	return 1 << lane
}

func (g *graph) alloc() int32 {
	var lane int32
	if n := len(g.free); n > 0 {
		lane, g.free = g.free[n-1], g.free[:n-1]
	} else {
		lane = int32(g.lanes)
		g.lanes++
	}
	g.occ |= bit(lane)
	return lane
}

func (g *graph) release(lane int32) {
	g.occ &^= bit(lane)
	i, _ := slices.BinarySearchFunc(g.free, lane, func(a, b int32) int { return int(b - a) })
	g.free = slices.Insert(g.free, i, lane)
}

func (g *graph) add(cs []commit) {
	if g.waiting == nil {
		g.waiting = map[string]int32{}
		g.start = append(g.start, 0)
	}
	for _, c := range cs {
		col, had := g.waiting[c.hash]
		if had {
			delete(g.waiting, c.hash)
			g.through = append(g.through, g.occ&^bit(col))
			g.edges = append(g.edges, edge{col, col, partTop})
		} else {
			g.through = append(g.through, g.occ)
			col = g.alloc()
		}
		kept := false // the commit's lane goes on to a parent
		for _, p := range c.parents {
			t, ok := g.waiting[p]
			if !ok {
				if !kept {
					t, kept = col, true
				} else {
					t = g.alloc()
				}
				g.waiting[p] = t
			}
			g.edges = append(g.edges, edge{col, t, partBottom})
		}
		if !kept {
			g.release(col)
		}
		g.col = append(g.col, col)
		g.start = append(g.start, int32(len(g.edges)))
	}
}
