package main

import (
	"os/exec"
	"strings"
	"sync"
)

// tokens are what the hosts let the user in with, each asked for once.
var tokens struct {
	sync.Mutex
	of map[string]string
}

// token returns what a host lets the user in with: that of GitHub's or
// GitLab's own command line program, when the user is logged in there,
// "" otherwise. Requests then go without one, which the hosts answer
// less often, and for public repositories alone.
func token(host string) string {
	tokens.Lock()
	defer tokens.Unlock()
	if t, ok := tokens.of[host]; ok {
		return t
	}
	t := ""
	if out, err := exec.Command("gh", "auth", "token", "--hostname", host).Output(); err == nil {
		t = strings.TrimSpace(string(out))
	} else if out, err := exec.Command("glab", "config", "get", "token", "--host", host).Output(); err == nil {
		t = strings.TrimSpace(string(out))
	}
	if tokens.of == nil {
		tokens.of = map[string]string{}
	}
	tokens.of[host] = t
	return t
}
