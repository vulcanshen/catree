package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What the app asks a host to let it do for the user: read and write
// their repositories, by git too, and the requests to merge, and tell
// who they are.
func scope(kind Kind) string {
	if kind == GitLab {
		return "api read_repository write_repository"
	}
	return "repo read:user"
}

// A Device is a sign-in under way, in which the user tells the host in
// their browser that the app may act for them: by a code the host gave
// the app, on a page of the host.
type Device struct {
	device   string        // what the app asks for the token with
	UserCode string        // what the user gives the host
	URL      string        // the page where they give it, with the code in it when the host takes it so
	Interval time.Duration // between two questions to the host
	Expires  time.Duration // how long the user has
}

// A Token is what a host lets the app in with, for the user.
type Token struct {
	Access string `json:"access"`
	// Refresh gets another once Access is no longer taken, at Expires:
	// "" and zero for a token that lasts.
	Refresh string    `json:"refresh,omitempty"`
	Expires time.Time `json:"expires,omitzero"`
}

// Why a sign-in did not end with a token.
var (
	// ErrDenied: the user said no on the page of the host.
	ErrDenied = errors.New("the sign-in was refused")
	// ErrExpired: the user took longer than the host waits.
	ErrExpired = errors.New("the sign-in took too long")
	// ErrNoDevice: the host does not sign in this way, or does not know
	// the app by the ID it gave.
	ErrNoDevice = errors.New("the host does not know this application")
)

// oauth is where a host of a kind signs in, and the names of its pages.
func oauth(kind Kind, host string) (start, token string) {
	if kind == GitLab {
		return Origin(host) + "/oauth/authorize_device", Origin(host) + "/oauth/token"
	}
	return Origin(host) + "/login/device/code", Origin(host) + "/login/oauth/access_token"
}

// form posts a form to a host and reads its answer, whatever its status:
// the hosts say what is wrong in the answer.
func form(ctx context.Context, client *http.Client, address string, values url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "catree")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if json.Unmarshal(body, v) != nil {
		if res.StatusCode == http.StatusNotFound {
			return ErrNoDevice
		}
		return fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return nil
}

// answer is what the hosts answer a sign-in with: a token, or why not.
type answer struct {
	Access      string `json:"access_token"`
	Refresh     string `json:"refresh_token"`
	ExpiresIn   int    `json:"expires_in"`
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func (a answer) token(now time.Time) Token {
	t := Token{Access: a.Access, Refresh: a.Refresh}
	if a.Refresh != "" && a.ExpiresIn > 0 {
		t.Expires = now.Add(time.Duration(a.ExpiresIn) * time.Second)
	}
	return t
}

func (a answer) problem() error {
	switch a.Error {
	case "access_denied":
		return ErrDenied
	case "expired_token":
		return ErrExpired
	case "invalid_client", "unauthorized_client", "incorrect_client_credentials", "device_flow_disabled":
		return ErrNoDevice
	case "invalid_grant":
		return ErrRefused
	}
	if a.Description != "" {
		return errors.New(a.Description)
	}
	return errors.New(a.Error)
}

// StartDevice begins a sign-in on a host, as the application the host
// knows by clientID.
func StartDevice(ctx context.Context, client *http.Client, kind Kind, host, clientID string) (Device, error) {
	start, _ := oauth(kind, host)
	var found struct {
		Device   string `json:"device_code"`
		UserCode string `json:"user_code"`
		URL      string `json:"verification_uri"`
		Complete string `json:"verification_uri_complete"`
		Interval int    `json:"interval"`
		Expires  int    `json:"expires_in"`
		answer
	}
	if err := form(ctx, client, start, url.Values{"client_id": {clientID}, "scope": {scope(kind)}}, &found); err != nil {
		return Device{}, err
	}
	if found.Device == "" || found.UserCode == "" {
		// Denied before the user was asked anything: it is the application
		// the host will not have sign in this way, as GitLab says of one
		// that is not let.
		if found.Error == "" || found.Error == "access_denied" {
			return Device{}, ErrNoDevice
		}
		return Device{}, found.problem()
	}
	d := Device{device: found.Device, UserCode: found.UserCode, URL: found.Complete,
		Interval: time.Duration(max(found.Interval, 1)) * time.Second, Expires: time.Duration(found.Expires) * time.Second}
	if d.URL == "" {
		// The page takes the code in its address, to spare the typing of it.
		d.URL = found.URL
		if u, err := url.Parse(found.URL); err == nil {
			q := u.Query()
			q.Set("user_code", found.UserCode)
			u.RawQuery = q.Encode()
			d.URL = u.String()
		}
	}
	return d, nil
}

// AwaitDevice asks the host, now and then, whether the user said yes,
// until they did, said no, or took too long; or ctx is done. Sleep waits
// between two questions: time.Sleep, which tests replace.
func AwaitDevice(ctx context.Context, client *http.Client, kind Kind, host, clientID string, d Device, sleep func(time.Duration)) (Token, error) {
	_, token := oauth(kind, host)
	every := d.Interval
	for {
		sleep(every)
		if err := ctx.Err(); err != nil {
			return Token{}, err
		}
		var found answer
		err := form(ctx, client, token, url.Values{
			"client_id":   {clientID},
			"device_code": {d.device},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &found)
		switch {
		case err != nil:
			return Token{}, err
		case found.Access != "":
			return found.token(time.Now()), nil
		case found.Error == "authorization_pending":
		case found.Error == "slow_down":
			every += 5 * time.Second
		default:
			return Token{}, found.problem()
		}
	}
}

// Refresh gets a token in the place of one that is no longer taken:
// ErrRefused when the host will not, and the user has to sign in again.
func Refresh(ctx context.Context, client *http.Client, kind Kind, host, clientID, refresh string) (Token, error) {
	_, token := oauth(kind, host)
	var found answer
	err := form(ctx, client, token, url.Values{"client_id": {clientID}, "refresh_token": {refresh}, "grant_type": {"refresh_token"}}, &found)
	switch {
	case err != nil:
		return Token{}, err
	case found.Access == "":
		return Token{}, found.problem()
	}
	return found.token(time.Now()), nil
}
