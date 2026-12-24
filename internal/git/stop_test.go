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
	if r.StopNetwork() {
		t.Error("stopped, with nothing under way")
	}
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
		if !r.StopNetwork() {
			t.Error("nothing to stop")
		}
		select {
		case err := <-ended:
			if !errors.Is(err, git.ErrStopped) {
				t.Errorf("stopped, it says: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the fetch goes on after it was stopped")
		}
	}
}
