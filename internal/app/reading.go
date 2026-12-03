package app

import (
	"math"
	"sync"
)

// commitsAtOnce is how many commits of a history are read before git is
// left to wait, and how many more each time more are wanted: the graph
// of nearly every repository is read whole at once, as it was, and that
// of one with hundreds of thousands shows at once too, the rest read as
// it is scrolled to, looked for, or gone to.
const commitsAtOnce = 20000

// commitsAhead is how near the last commit read the graph is scrolled
// when more are asked for: before the end shows.
const commitsAhead = 500

// A reading is the commits of a history being read, of which so many are
// wanted for now. What reads them waits, having read as many, until more
// are wanted or the reading is over: git, with nobody taking what it
// says, waits with it, and does no more work.
type reading struct {
	mu   sync.Mutex
	more *sync.Cond
	want int
	over bool
}

func newReading(want int) *reading {
	r := &reading{want: want}
	r.more = sync.NewCond(&r.mu)
	return r
}

// enough reports whether as many as n are all that is wanted for now.
func (r *reading) enough(n int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return n >= r.want && !r.over
}

// wait returns once more than n are wanted, with true, or the reading
// is over, with false.
func (r *reading) wait(n int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for n >= r.want && !r.over {
		r.more.Wait()
	}
	return !r.over
}

// ask wants n in all, where fewer were wanted; all of them for
// math.MaxInt.
func (r *reading) ask(n int) {
	r.mu.Lock()
	if n > r.want {
		r.want = n
		r.more.Broadcast()
	}
	r.mu.Unlock()
}

// limit wants n in all and no more, where all were wanted to find one.
func (r *reading) limit(n int) {
	r.mu.Lock()
	r.want = n
	r.mu.Unlock()
}

// end is the reading over: what waits is let go, and reads no more.
func (r *reading) end() {
	r.mu.Lock()
	r.over = true
	r.more.Broadcast()
	r.mu.Unlock()
}

// firstCommits is how many commits are read before git waits.
func (a *App) firstCommits() int {
	if a.AtOnce > 0 {
		return a.AtOnce
	}
	return commitsAtOnce
}

// commitsNear is how near the last commit read more are asked for: no
// nearer than a quarter of those read at once.
func (a *App) commitsNear() int { return min(commitsAhead, a.firstCommits()/4) }

// wantMore asks for more of the commits not read yet, as the graph is
// scrolled near the last of those that are.
func (a *App) wantMore() {
	if a.more && a.reading != nil {
		a.reading.ask(len(a.commits) + a.firstCommits())
	}
}

// wantAll asks for all the commits not read yet: to search them, or to
// find one of them.
func (a *App) wantAll() {
	if a.more && a.reading != nil {
		a.reading.ask(math.MaxInt)
	}
}

// sought goes to the commit that was to be gone to and was not read
// yet, now that it is, and leaves the rest to be read as it is wanted.
func (a *App) sought() {
	if a.seek == "" {
		return
	}
	if _, ok := a.rowOf[a.seek]; !ok {
		return
	}
	hash := a.seek
	a.seek = ""
	if a.reading != nil && !a.searching() && !a.awaited() {
		a.reading.limit(len(a.commits) + a.firstCommits())
	}
	a.reveal(hash)
}
