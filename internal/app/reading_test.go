package app

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// Of a history, so many commits are read at first, and git is left to
// wait with the rest: more are read as the graph is scrolled near the
// last of them, all of them to go to one not read yet or to search, and
// none once the history is read anew or its tab is closed, when the git
// that waited is ended.
func TestTheCommitsAreReadAsTheyAreWanted(t *testing.T) {
	was := git.Batch
	git.Batch = 10
	defer func() { git.Batch = was }()
	s := gittest.New(t)
	for k := range 65 {
		s.Commit(fmt.Sprintf("Change %02d", k), "notes.txt", fmt.Sprintf("%d\n", k))
	}
	repo, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := New(repo)
	a.AtOnce = 20
	// As a window does it: the work on other goroutines, what they found
	// applied one piece at a time. Those reading commits are counted.
	var (
		mu      sync.Mutex
		queue   []func()
		working atomic.Int32
	)
	a.Go = func(f func()) {
		working.Add(1)
		go func() { defer working.Add(-1); f() }()
	}
	a.Post = func(f func()) {
		mu.Lock()
		queue = append(queue, f)
		mu.Unlock()
	}
	var tt *ui.Tester
	// settle applies what was found until what is waited for is so, when
	// something is, and then until nothing more comes for a while: a
	// computer may be slow to start git, and is not to be hurried.
	settle := func(until func() bool) {
		t.Helper()
		began := time.Now()
		for quiet := 0; quiet < 15; {
			mu.Lock()
			todo := queue
			queue = nil
			mu.Unlock()
			for _, f := range todo {
				f()
			}
			if tt != nil {
				tt.Frame()
			}
			switch {
			case len(todo) > 0:
				quiet = 0
			case until != nil && !until():
				quiet = 0
				if time.Since(began) > time.Minute {
					t.Fatal("what was waited for did not come in a minute")
				}
				time.Sleep(20 * time.Millisecond)
			default:
				quiet++
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	there := func() bool { return a.loaded }
	// atWork waits for as many to be at work as are to be, and tells how
	// many are.
	atWork := func(want int32) int32 {
		for range 500 {
			if working.Load() == want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return working.Load()
	}
	all := func() bool { return a.loaded && !a.more }
	came := false
	a.Load(func() { came = true })
	settle(there)
	// Before anything shows: as many as are read at first, and what
	// waited for the graph is done though more are to come.
	if len(a.commits) != 20 || !a.more || !a.loaded || !came {
		t.Fatalf("at first %d commits were read, more to come %v, the graph there %v, told %v", len(a.commits), a.more, a.loaded, came)
	}
	if n := atWork(1); n != 1 {
		t.Errorf("%d are at work, where one waits with git", n)
	}
	tt = ui.NewTester(a.View, 1400, 860)
	settle(func() bool { return len(a.commits) > 20 })
	// The rows that show are near the last read: more were, and no more
	// than that, the end of those not being near.
	if n := len(a.commits); n <= 20 || n >= 65 || !a.more {
		t.Fatalf("with the graph showing, %d commits are read, more to come %v", n, a.more)
	}
	had := len(a.commits)
	time.Sleep(200 * time.Millisecond)
	settle(nil)
	if len(a.commits) != had {
		t.Errorf("nothing asked for, %d commits became %d", had, len(a.commits))
	}
	// One not read yet gone to: read for, and chosen when it comes.
	oldest := s.Git("rev-list", "--max-parents=0", "HEAD")
	if _, read := a.rowOf[oldest]; read {
		t.Fatal("the oldest commit is read already")
	}
	a.reveal(oldest)
	settle(all)
	if cm := a.commitAt(a.chosen); cm == nil || cm.Hash != oldest || len(a.commits) != 65 || a.more {
		t.Errorf("the oldest gone to: %+v is chosen, of %d commits, more to come %v", cm, len(a.commits), a.more)
	}
	// Read anew, as many as at first again; what is searched for is
	// looked for in all of them.
	a.Load()
	settle(there)
	if len(a.commits) >= 65 || !a.more {
		t.Fatalf("read anew, %d commits, more to come %v", len(a.commits), a.more)
	}
	a.search.query = "Change 03"
	settle(all)
	if hits := a.found(); len(a.commits) != 65 || len(hits) != 1 {
		t.Errorf("searched, %d commits are read and %d found", len(a.commits), len(hits))
	}
	// Read anew and closed with git waiting: it waits no longer.
	a.search.query = ""
	a.Load()
	settle(there)
	if n := atWork(1); !a.more || n != 1 {
		t.Fatalf("read anew, more to come %v, %d at work", a.more, n)
	}
	a.Close()
	if n := atWork(0); n != 0 {
		t.Errorf("closed, %d are at work still", n)
	}
}
