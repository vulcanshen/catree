package git_test

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// A fetch in the background is given up when a remote takes the
// connection and then says nothing: it would be waited for for good, the
// git that runs it with it. One that answers is left to end by itself.
func TestAFetchIsGivenUpWhenARemoteGoesSilent(t *testing.T) {
	// A host on this computer that takes whoever comes and never answers.
	host, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	var taken []net.Conn
	defer func() {
		for _, c := range taken {
			c.Close()
		}
	}()
	came := make(chan struct{}, 8)
	go func() {
		for {
			c, err := host.Accept()
			if err != nil {
				return
			}
			taken = append(taken, c)
			came <- struct{}{}
		}
	}()
	s := gittest.New(t)
	s.Commit("Start", "notes.txt", "one\n")
	s.Git("remote", "add", "origin", "http://"+host.Addr().String()+"/engine.git")
	r, err := git.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	err = r.FetchUnlessSilent(2 * time.Second)
	if !errors.Is(err, git.ErrSilent) {
		t.Errorf("of a remote that never answers: %v", err)
	}
	if took := time.Since(began); took > 20*time.Second {
		t.Errorf("it was waited for %v", took)
	}
	select {
	case <-came:
	default:
		t.Error("the remote was never asked")
	}

	// One that says at once it is not there fails as a fetch does.
	s.Git("remote", "set-url", "origin", s.Dir+"-nowhere")
	if err := r.FetchUnlessSilent(time.Minute); err == nil || errors.Is(err, git.ErrSilent) {
		t.Errorf("of a remote that is not there: %v", err)
	}
}
