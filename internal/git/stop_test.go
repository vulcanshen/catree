package git_test

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// What git does with a remote is given up when the user says so: a
// remote that takes the connection and never answers would hold the
// app for as long as it ran.
func TestWhatIsDoneWithARemoteIsStopped(t *testing.T) {
	listen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer listen.Close()
	taken := make(chan net.Conn, 4)
	go func() {
		for {
			conn, err := listen.Accept()
			if err != nil {
				return
			}
			taken <- conn // and never answered
		}
	}()
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "git://"+listen.Addr().String()+"/engine.git")
	r := open(t, s.Dir)
	for _, told := range []func(string){nil, func(string) {}} {
		r.Told = told
		ended := make(chan error, 1)
		go func() { ended <- r.Fetch() }()
		select {
		case conn := <-taken:
			defer conn.Close()
		case err := <-ended:
			t.Fatalf("the fetch ended by itself: %v", err)
		case <-time.After(20 * time.Second):
			t.Fatal("git did not reach the remote")
		}
		r.StopNetwork()
		select {
		case err := <-ended:
			if !errors.Is(err, git.ErrStopped) {
				t.Errorf("stopped, it says: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the fetch goes on after it was stopped")
		}
		// Asked to stop, what comes next of the same is not begun.
		if err := r.Pull(); !errors.Is(err, git.ErrStopped) && !errors.Is(err, git.ErrNoUpstream) {
			t.Errorf("begun after it was stopped: %v", err)
		}
		if err := r.Fetch(); !errors.Is(err, git.ErrStopped) {
			t.Errorf("a fetch begun after it was stopped: %v", err)
		}
		r.LetNetwork()
	}
	// What is done aside, as the files of a request read, is not what
	// the user gave up: it goes on.
	aside := r.Aside()
	went := make(chan error, 1)
	go func() { went <- aside.Fetch() }()
	select {
	case conn := <-taken:
		defer conn.Close()
	case <-time.After(20 * time.Second):
		t.Fatal("git did not reach the remote")
	}
	r.StopNetwork()
	select {
	case err := <-went:
		t.Fatalf("what was done aside ended with the rest: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	aside.StopNetwork()
	if err := <-went; !errors.Is(err, git.ErrStopped) {
		t.Errorf("stopped, it says: %v", err)
	}
	r.LetNetwork()
	// Two at once, as the files of a request read while a push is under
	// way, are both given up.
	ended := make(chan error, 2)
	go func() { ended <- r.Fetch() }()
	go func() { ended <- r.Fetch() }()
	for range 2 {
		select {
		case conn := <-taken:
			defer conn.Close()
		case <-time.After(20 * time.Second):
			t.Fatal("git did not reach the remote")
		}
	}
	r.StopNetwork()
	for range 2 {
		select {
		case err := <-ended:
			if !errors.Is(err, git.ErrStopped) {
				t.Errorf("stopped, one says: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("one goes on after both were stopped")
		}
	}
}
