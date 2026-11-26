package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrRefused: the host does not take the token.
var ErrRefused = errors.New("the host refused the token")

// api is where a host of a kind answers programs.
func api(kind Kind, host string) string {
	switch {
	case kind == GitLab:
		return "https://" + host + "/api/v4"
	case host == "github.com":
		return "https://api.github.com"
	}
	return "https://" + host + "/api/v3" // GitHub Enterprise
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
