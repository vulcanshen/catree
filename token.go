package main

import (
	"os/exec"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"github.com/vulcanshen/catree/internal/app"
)

// tokens are what the hosts let the user in with, each asked for once.
var tokens struct {
	sync.Mutex
	of map[string][2]string // the token and where it comes from
}

// token returns what a host lets the user in with, and where it comes
// from: the one typed in the settings, which the system keeps with its
// passwords, or else that of GitHub's or GitLab's own command line
// program, when the user is logged in there. Without one, requests go
// bare: the hosts answer those less often, and for public repositories
// alone.
func token(host string) (string, string) {
	tokens.Lock()
	defer tokens.Unlock()
	if t, ok := tokens.of[host]; ok {
		return t[0], t[1]
	}
	var t [2]string
	if kept, err := mygo.Secrets.Get("token:" + host); err == nil && len(kept) > 0 {
		t = [2]string{string(kept), app.TokenSaved}
	} else if out, err := exec.Command("gh", "auth", "token", "--hostname", host).Output(); err == nil && len(out) > 1 {
		t = [2]string{strings.TrimSpace(string(out)), app.TokenGH}
	} else if out, err := exec.Command("glab", "config", "get", "token", "--host", host).Output(); err == nil && len(out) > 1 {
		t = [2]string{strings.TrimSpace(string(out)), app.TokenGLab}
	}
	if tokens.of == nil {
		tokens.of = map[string][2]string{}
	}
	tokens.of[host] = t
	return t[0], t[1]
}

// saveToken keeps a token for a host with the system's passwords, or
// forgets the one kept when it is "".
func saveToken(host, token string) error {
	var err error
	if token == "" {
		err = mygo.Secrets.Delete("token:" + host)
	} else {
		err = mygo.Secrets.Set("token:"+host, []byte(token))
	}
	tokens.Lock()
	delete(tokens.of, host)
	tokens.Unlock()
	return err
}
