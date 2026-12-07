package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrRefused: the host does not take the token.
var ErrRefused = errors.New("the host refused the token")

// api is where a host of a kind answers programs.
func api(kind Kind, host string) string {
	switch {
	case kind == GitLab:
		return Origin(host) + "/api/v4"
	case host == "github.com":
		return "https://api.github.com"
	}
	return Origin(host) + "/api/v3" // GitHub Enterprise
}

// request asks a host with a token, and reads its answer into v.
func request(ctx context.Context, client *http.Client, address, token string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "catree")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answered(ctx, res)
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrRefused
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// The key under which a request keeps where the headers of its answer
// are put, for whoever reads a list a page at a time.
type headsKey struct{}

// heads returns a context whose requests put the headers of the answer
// in h.
func heads(ctx context.Context, h *http.Header) context.Context {
	return context.WithValue(ctx, headsKey{}, h)
}

func answered(ctx context.Context, res *http.Response) {
	if h, ok := ctx.Value(headsKey{}).(*http.Header); ok {
		*h = res.Header
	}
}

// follows tells whether a list has a page after the one that was
// answered with these headers and held n: as the host says, GitLab in
// X-Next-Page and GitHub in Link, for a host may give fewer at a time
// than the hundred it was asked for. One that says neither has more when
// it gave all that was asked for.
func follows(h http.Header, n int) bool {
	if next, said := h["X-Next-Page"]; said {
		return len(next) > 0 && next[0] != ""
	}
	if link := h.Get("Link"); link != "" {
		return strings.Contains(link, `rel="next"`)
	}
	return n >= 100
}

// Login returns the name of the account a token is of, on a host of a
// kind: ErrRefused when the host does not take it.
func Login(ctx context.Context, client *http.Client, kind Kind, host, token string) (string, error) {
	var user struct {
		Login    string `json:"login"`    // GitHub's
		Username string `json:"username"` // GitLab's
	}
	if err := request(ctx, client, api(kind, host)+"/user", token, &user); err != nil {
		return "", err
	}
	if user.Login != "" {
		return user.Login, nil
	}
	return user.Username, nil
}
