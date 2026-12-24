package main

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/locales"
)

// What the hosts everybody uses know the app by: the IDs of the
// applications registered there for it, which are no secret. While one
// is empty, nobody signs in on its host.
var clientIDs = map[string]string{
	"github.com": "Ov23liMXSZ3KWnCe7rYD",
	"gitlab.com": "517f1cd2c46c76fd425d10be184f6e37641334a4e93a630bd0491ac018dc6a3f",
}

// kept is what the system keeps of a sign-in on a host, with its
// passwords: the token, and what gets another in its place.
type kept struct {
	forge.Token
	Kind   forge.Kind `json:"kind"`
	Client string     `json:"client"`
}

// secrets is where the sign-ins and the keys are kept: with the system's
// passwords. A build made for tests keeps them in a directory of its own
// instead, see e2e.go: it never reads the user's.
var secrets store = func() store {
	// Only the app installed looks where it kept them before: one run
	// from the sources would take those of the app installed for its own.
	if mygo.IsDev() {
		return mygo.Secrets
	}
	return moved{now: mygo.Secrets, old: mygo.Secrets.Service(before), leave: runtime.GOOS == "darwin"}
}()

// store keeps secrets by their names.
type store interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

// before is the identifier the app had through 1.1.1, which is what the
// system keeps its secrets under. It is app.vulcanshen.catree since, as
// the other apps of its author are named.
const before = "io.github.vulcanshen.catree"

// moved keeps secrets where the app keeps them now, and looks for one it
// does not have where the app kept them before: found there, it is
// brought over, so that nobody signs in again for the app's change of
// name. Where the user does not let the app read the old place, it is as
// if nothing were there.
//
// The old place is asked for a secret once and no more, which is noted
// beside the secrets (asked): macOS asks the user before it lets the app
// read what it kept under its old name, and would ask at every start of
// one who said no; and a sign-in brought over and then signed out of
// would come back from there.
type moved struct {
	now, old store
	// leave is for where the system asks the user again before the app
	// may remove what it kept under its old name (macOS): there it stays,
	// since the app would wait on a second question for nothing the user
	// gains by it.
	leave bool
}

// asked is the name of the secret that notes which secrets the old place
// was asked for.
const asked = "moved"

// moving is held while the old place is asked for a secret.
var moving sync.Mutex

func (m moved) Get(name string) ([]byte, error) {
	data, err := m.now.Get(name)
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return data, err
	}
	// One at a time: the note is read, added to and written whole, and
	// that of one asked for meanwhile would be lost.
	moving.Lock()
	defer moving.Unlock()
	done := m.done()
	if done[name] {
		return nil, err
	}
	was, failed := m.old.Get(name)
	if errors.Is(failed, mygo.ErrSecretNotFound) {
		return nil, err
	}
	if failed == nil {
		// Taken from where it was only once it is kept here: else it
		// would be kept nowhere, and it is tried again the next time.
		if m.now.Set(name, was) != nil {
			return was, nil
		}
		if !m.leave {
			m.old.Delete(name)
		}
	}
	done[name] = true
	if note, err := json.Marshal(done); err == nil {
		m.now.Set(asked, note)
	}
	if failed != nil {
		return nil, err
	}
	return was, nil
}

// done returns the secrets the old place was asked for already.
func (m moved) done() map[string]bool {
	done := map[string]bool{}
	if note, err := m.now.Get(asked); err == nil {
		json.Unmarshal(note, &done)
	}
	return done
}

func (m moved) Set(name string, value []byte) error { return m.now.Set(name, value) }
func (m moved) Delete(name string) error            { return m.now.Delete(name) }

// The sign-ins are one secret of the system, all the hosts in it: the
// system asks the user whether the app may read each secret, so one is
// one question at most. They are read the first time one is wanted.
const secretName = "sign-ins"

var tokens struct {
	sync.Mutex
	read bool
	of   map[string]kept
	// Hosts whose own secret, as the app kept them before, was looked for.
	old map[string]bool
	// Why they could not be read, nil when they were: nothing is written
	// over what was not read.
	unread error
	// none is that the system said nothing was kept: it says so too of
	// what the user did not let it open (the passwords of Linux, their
	// question sent away), so it is read again before anything is
	// written. gone are the hosts signed out of since, not to come back.
	none bool
	gone map[string]bool
	// unkept is that what replaced a sign-in could not be kept, and
	// tried when each host was last asked for one without answering.
	unkept   bool
	unkeptAt time.Time
	tried    map[string]time.Time
}

// load reads the sign-ins from the system, once. The caller holds the lock.
func load() {
	if tokens.read {
		return
	}
	tokens.read, tokens.of, tokens.old, tokens.gone = true, map[string]kept{}, map[string]bool{}, map[string]bool{}
	tokens.unread = readSecret(secretName, &tokens.of)
	tokens.none = len(tokens.of) == 0
}

// openCheck is the name of a secret kept for a moment to tell whether
// the system's passwords are open.
const openCheck = "open"

// readSecret reads a secret into what it is kept as: one that is not
// there is read, as nothing, and one that cannot be read is not.
func readSecret(name string, into any) error {
	data, err := secrets.Get(name)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	json.Unmarshal(data, into)
	return nil
}

// readToWrite reads a secret as readSecret does, before it is written
// over. None kept is not believed as it is said: the passwords of Linux
// say so of what they have locked, once the user sends their question
// away (tried on Ubuntu 24.04, 2026-12-24), and no system is trusted not
// to. A secret is kept for a moment first, which a system refuses while
// locked, and the one asked for is read again once that is let in, the
// passwords being open then.
func readToWrite(name string, into any) error {
	if _, err := secrets.Get(name); errors.Is(err, mygo.ErrSecretNotFound) {
		if err := secrets.Set(openCheck, []byte{1}); errors.Is(err, errors.ErrUnsupported) {
			return err
		} else if err != nil {
			return errors.New(locales.SecretsLocked())
		}
		secrets.Delete(openCheck)
	}
	return readSecret(name, into)
}

// reload reads the sign-ins again before one is changed, when they
// could not be read: the passwords of the system may be open since. The
// caller holds the lock.
func reload() {
	load()
	// Whatever was read before: what the system keeps that is not known
	// here, as when it said none was kept, joins what was kept since, but
	// for the ones signed out of.
	var there map[string]kept
	if tokens.unread = readToWrite(secretName, &there); tokens.unread != nil {
		return
	}
	for host, k := range there {
		if _, known := tokens.of[host]; !known && !tokens.gone[host] {
			tokens.of[host] = k
		}
	}
	if len(there) > 0 {
		tokens.none = false // seen once, it is taken away as its last one goes
	}
}

// save keeps the sign-ins with the system's passwords. The caller holds
// the lock.
func save() error {
	reload()
	if tokens.unread != nil {
		return tokens.unread
	}
	if len(tokens.of) == 0 {
		if tokens.none {
			return nil // none is said to be kept: there is none to take away
		}
		return secrets.Delete(secretName)
	}
	data, err := json.Marshal(tokens.of)
	if err != nil {
		return err
	}
	if err := secrets.Set(secretName, data); err != nil {
		return err
	}
	tokens.none = false
	return nil
}

// refresh asks a host for what replaces a sign-in about to be refused.
var refresh = func(k kept, host string) (forge.Token, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return forge.Refresh(ctx, nil, k.Kind, host, k.Client, k.Refresh)
}

// token returns what a host lets the user in with: that of a sign-in in
// the settings, "" for none. The app reads no other program's. One that
// is about to be refused is replaced first. Without one, requests go
// bare: the hosts answer those less often, and for public repositories
// alone.
func token(host string) string {
	tokens.Lock()
	defer tokens.Unlock()
	load()
	k, ok := tokens.of[host]
	if !ok && !tokens.old[host] {
		// A secret of its own, as each host had: it joins the others.
		tokens.old[host] = true
		if data, err := secrets.Get("token:" + host); err == nil && json.Unmarshal(data, &k) == nil && k.Access != "" {
			tokens.of[host] = k
			if save() == nil {
				secrets.Delete("token:" + host)
			}
		}
	}
	// What replaced one and could not be kept then: lost, the one kept
	// is refused once the app is opened again.
	// A while apart: what keeps them may ask the user each time.
	if tokens.unkept && time.Since(tokens.unkeptAt) > retryRefresh {
		tokens.unkept, tokens.unkeptAt = save() != nil, time.Now()
	}
	stale := func(k kept) bool {
		return k.Refresh != "" && time.Until(k.Expires) < time.Minute && time.Since(tokens.tried[host]) > retryRefresh
	}
	if !stale(k) {
		return k.Access
	}
	// The host is asked without the sign-ins held: it may take long, and
	// the log, written from the UI thread, asks for them at every line.
	// One at a time: what replaces a sign-in is taken once, and a second
	// asking with the same one would be refused, and sign the user out.
	tokens.Unlock()
	refreshing.Lock()
	tokens.Lock()
	defer refreshing.Unlock()
	if k = tokens.of[host]; !stale(k) {
		return k.Access // replaced meanwhile, by another that asked
	}
	tokens.Unlock()
	fresh, err := refresh(k, host)
	tokens.Lock()
	// Signed out of meanwhile, or signed in on anew: what comes back is
	// of a sign-in that is no more, and the host is left as it is now.
	if now, ok := tokens.of[host]; !ok || now.Refresh != k.Refresh || tokens.gone[host] {
		return now.Access
	}
	switch {
	case err == nil:
		k.Token = fresh
		tokens.of[host] = k
		tokens.unkept, tokens.unkeptAt = save() != nil, time.Now()
	case errors.Is(err, forge.ErrRefused):
		// No longer taken at all: signed out, until signed in again.
		k = kept{}
		delete(tokens.of, host)
		tokens.gone[host] = true
		save()
	default:
		// Not answered: not asked again at once, for each that needs it
		// to wait as long.
		if tokens.tried == nil {
			tokens.tried = map[string]time.Time{}
		}
		tokens.tried[host] = time.Now()
	}
	return k.Access
}

// retryRefresh is how long a host that did not answer is left alone.
const retryRefresh = 30 * time.Second

// refreshing is held while a host is asked for what replaces a sign-in.
var refreshing sync.Mutex

// keep keeps a sign-in on a host.
func keep(host string, k kept) error {
	tokens.Lock()
	defer tokens.Unlock()
	reload()
	was, had := tokens.of[host]
	tokens.of[host] = k
	delete(tokens.gone, host)
	err := save()
	if err != nil {
		// Not kept: not used either, as though it were.
		if delete(tokens.of, host); had {
			tokens.of[host] = was
		}
	}
	return err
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
	return keep(host, kept{Token: got, Kind: kind, Client: clientID})
}

// saveToken keeps a token the user made on a host, which lasts as long
// as they made it for.
func saveToken(kind forge.Kind, host, token string) error {
	return keep(host, kept{Token: forge.Token{Access: token}, Kind: kind})
}

// signOut forgets the token of a host.
func signOut(host string) error {
	tokens.Lock()
	defer tokens.Unlock()
	reload()
	delete(tokens.of, host)
	tokens.old[host], tokens.gone[host] = true, true
	secrets.Delete("token:" + host)
	return save()
}
