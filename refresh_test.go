package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/vulcanshen/catree/internal/forge"
)

// While a sign-in about to be refused is replaced, which waits on its
// host, what else needs the sign-ins is not kept waiting: the log, which
// is written from the UI thread, asks for them at every line.
func TestTheSignInsAreNotHeldWhileOneIsReplaced(t *testing.T) {
	old, oldRefresh := secrets, refresh
	m := &memory{of: map[string]string{}}
	secrets = m
	reset()
	defer func() { secrets, refresh = old, oldRefresh; reset() }()
	data, _ := json.Marshal(map[string]kept{"lab.example": {Token: forge.Token{Access: "old", Refresh: "r1", Expires: time.Now().Add(-time.Hour)}}})
	m.of[secretName] = string(data)

	asked, let := make(chan bool, 4), make(chan bool)
	refresh = func(k kept, host string) (forge.Token, error) {
		asked <- true
		<-let
		return forge.Token{Access: "new", Refresh: "r2", Expires: time.Now().Add(time.Hour)}, nil
	}
	got := make(chan string, 2)
	go func() { got <- token("lab.example") }()
	<-asked
	known := make(chan bool)
	go func() { knownSecrets(); known <- true }()
	select {
	case <-known:
	case <-time.After(2 * time.Second):
		t.Error("what the log asks for waits on the host")
	}
	// Another asking for the same one waits for it, and asks the host no
	// second time: what replaces a sign-in is taken once.
	go func() { got <- token("lab.example") }()
	select {
	case <-asked:
		t.Error("the host is asked twice")
	case <-time.After(200 * time.Millisecond):
	}
	close(let)
	if a, b := <-got, <-got; a != "new" || b != "new" {
		t.Errorf("the tokens are %q and %q", a, b)
	}
}

// One the host did not answer for is not asked again at once, for each
// that needs it to wait as long: a while later.
func TestAHostThatDidNotAnswerIsNotAskedAtOnceAgain(t *testing.T) {
	old, oldRefresh := secrets, refresh
	m := &memory{of: map[string]string{}}
	secrets = m
	reset()
	defer func() { secrets, refresh = old, oldRefresh; reset() }()
	data, _ := json.Marshal(map[string]kept{"lab.example": {Token: forge.Token{Access: "old", Refresh: "r1", Expires: time.Now().Add(-time.Hour)}}})
	m.of[secretName] = string(data)
	n := 0
	refresh = func(k kept, host string) (forge.Token, error) {
		n++
		return forge.Token{}, errors.New("no answer")
	}
	token("lab.example")
	token("lab.example")
	if n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// What replaced a sign-in and could not be kept is kept the next time
// one is asked for: lost, the one kept is refused once the app is opened
// again, and the user is signed out.
func TestWhatReplacedASignInIsKeptLater(t *testing.T) {
	old, oldRefresh := secrets, refresh
	m := &memory{of: map[string]string{}}
	secrets = m
	reset()
	defer func() { secrets, refresh = old, oldRefresh; reset() }()
	data, _ := json.Marshal(map[string]kept{"lab.example": {Token: forge.Token{Access: "old", Refresh: "r1", Expires: time.Now().Add(-time.Hour)}}})
	m.of[secretName] = string(data)
	refresh = func(k kept, host string) (forge.Token, error) {
		m.refused = errors.New("locked") // as it comes back, nothing can be kept
		return forge.Token{Access: "new", Refresh: "r2", Expires: time.Now().Add(time.Hour)}, nil
	}
	if got := token("lab.example"); got != "new" {
		t.Fatalf("the token is %q", got)
	}
	m.refused = nil
	tokens.unkeptAt = time.Time{} // a while later
	token("lab.example")
	var there map[string]kept
	json.Unmarshal([]byte(m.of[secretName]), &there)
	if there["lab.example"].Refresh != "r2" {
		t.Errorf("kept: %+v", there["lab.example"].Token.Refresh)
	}
}

// reset forgets what was read of the sign-ins.
func reset() {
	tokens.read, tokens.of, tokens.old, tokens.unread, tokens.none, tokens.gone = false, nil, nil, nil, false, nil
	tokens.unkept, tokens.unkeptAt, tokens.tried = false, time.Time{}, nil
}

// Signed out of, or signed in on anew, while a host is asked for what
// replaces the sign-in there was, a host is left as the user has it now:
// what comes back is of a sign-in that is no more.
func TestWhatReplacesASignInThatIsNoMoreIsLeft(t *testing.T) {
	for name, then := range map[string]func(){
		"signed out": func() { signOut("lab.example") },
		"signed in anew": func() {
			keep("lab.example", kept{Token: forge.Token{Access: "mine now", Refresh: "r9", Expires: time.Now().Add(time.Hour)}})
		},
		"anew, it refused": func() {
			keep("lab.example", kept{Token: forge.Token{Access: "mine now", Refresh: "r9", Expires: time.Now().Add(time.Hour)}})
		},
	} {
		old, oldRefresh := secrets, refresh
		m := &memory{of: map[string]string{}}
		secrets = m
		reset()
		data, _ := json.Marshal(map[string]kept{"lab.example": {Token: forge.Token{Access: "old", Refresh: "r1", Expires: time.Now().Add(-time.Hour)}}})
		m.of[secretName] = string(data)
		asked, let := make(chan bool, 1), make(chan bool)
		refresh = func(k kept, host string) (forge.Token, error) {
			asked <- true
			<-let
			if name == "anew, it refused" {
				return forge.Token{}, forge.ErrRefused
			}
			return forge.Token{Access: "of the old one", Refresh: "r2", Expires: time.Now().Add(time.Hour)}, nil
		}
		got := make(chan string, 1)
		go func() { got <- token("lab.example") }()
		<-asked
		then()
		close(let)
		<-got
		var there map[string]kept
		json.Unmarshal([]byte(m.of[secretName]), &there)
		want := "mine now"
		if name == "signed out" {
			want = ""
		}
		if have := there["lab.example"].Access; have != want {
			t.Errorf("%s: kept %q, want %q", name, have, want)
		}
		if have := token("lab.example"); have != want {
			t.Errorf("%s: the token is %q, want %q", name, have, want)
		}
		secrets, refresh = old, oldRefresh
		reset()
	}
}
