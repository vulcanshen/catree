package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/vulcanshen/catree/internal/forge"
)

// What the hosts everybody uses know the app by: the IDs of the
// applications registered there for it, which are no secret. While one
// is empty, nobody signs in on its host.
var clientIDs = map[string]string{
	"github.com": "Ov23liMXSZ3KWnCe7rYD",
	"gitlab.com": "",
}

// kept is what the system keeps of a sign-in on a host, with its
// passwords: the token, and what gets another in its place.
type kept struct {
	forge.Token
	Kind   forge.Kind `json:"kind"`
	Client string     `json:"client"`
}

// tokens are those of the hosts, each read from the system once.
var tokens struct {
	sync.Mutex
	of map[string]kept
}

func secret(host string) string { return "token:" + host }

// token returns what a host lets the user in with: that of a sign-in in
// the settings, "" for none. The app reads no other program's. One that
// is about to be refused is replaced first. Without one, requests go
// bare: the hosts answer those less often, and for public repositories
// alone.
func token(host string) string {
	tokens.Lock()
	defer tokens.Unlock()
	k, ok := tokens.of[host]
	if !ok {
		if data, err := mygo.Secrets.Get(secret(host)); err == nil {
			json.Unmarshal(data, &k)
		}
	}
	if k.Refresh != "" && time.Until(k.Expires) < time.Minute {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		fresh, err := forge.Refresh(ctx, nil, k.Kind, host, k.Client, k.Refresh)
		cancel()
		switch {
		case err == nil:
			k.Token = fresh
			store(host, k)
		case errors.Is(err, forge.ErrRefused):
			// No longer taken at all: signed out, until signed in again.
			k = kept{}
			mygo.Secrets.Delete(secret(host))
		}
	}
	if tokens.of == nil {
		tokens.of = map[string]kept{}
	}
	tokens.of[host] = k
	return k.Access
}

// store keeps a sign-in with the system's passwords.
func store(host string, k kept) error {
	data, err := json.Marshal(k)
	if err != nil {
		return err
	}
	return mygo.Secrets.Set(secret(host), data)
}

// signIn signs the user in on a host and keeps the token.
func signIn(ctx context.Context, kind forge.Kind, host, clientID string, show func(code, address string)) error {
	device, err := forge.StartDevice(ctx, nil, kind, host, clientID)
	if err != nil {
		return err
	}
	show(device.UserCode, device.URL)
	// No longer than the host waits.
	if device.Expires > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, device.Expires)
		defer cancel()
	}
	sleep := func(d time.Duration) {
		select {
		case <-time.After(d):
		case <-ctx.Done():
		}
	}
	got, err := forge.AwaitDevice(ctx, nil, kind, host, clientID, device, sleep)
	if errors.Is(err, context.DeadlineExceeded) {
		return forge.ErrExpired
	}
	if err != nil {
		return err
	}
	k := kept{Token: got, Kind: kind, Client: clientID}
	tokens.Lock()
	defer tokens.Unlock()
	if tokens.of == nil {
		tokens.of = map[string]kept{}
	}
	tokens.of[host] = k
	return store(host, k)
}

// saveToken keeps a token the user made on a host, which lasts as long
// as they made it for.
func saveToken(kind forge.Kind, host, token string) error {
	k := kept{Token: forge.Token{Access: token}, Kind: kind}
	tokens.Lock()
	defer tokens.Unlock()
	if tokens.of == nil {
		tokens.of = map[string]kept{}
	}
	tokens.of[host] = k
	return store(host, k)
}

// signOut forgets the token of a host.
func signOut(host string) error {
	tokens.Lock()
	defer tokens.Unlock()
	delete(tokens.of, host)
	return mygo.Secrets.Delete(secret(host))
}
