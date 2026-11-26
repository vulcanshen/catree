package main

import (
	"sync"

	"github.com/egoist/mygo"
)

// tokens are what the hosts let the user in with, each read once.
var tokens struct {
	sync.Mutex
	of map[string]string
}

// token returns what a host lets the user in with: the one given in the
// settings, which the system keeps with its passwords, "" for none. The
// app reads no other program's. Without one, requests go bare: the hosts
// answer those less often, and for public repositories alone.
func token(host string) string {
	tokens.Lock()
	defer tokens.Unlock()
	if t, ok := tokens.of[host]; ok {
		return t
	}
	t := ""
	if kept, err := mygo.Secrets.Get("token:" + host); err == nil {
		t = string(kept)
	}
	if tokens.of == nil {
		tokens.of = map[string]string{}
	}
	tokens.of[host] = t
	return t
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
