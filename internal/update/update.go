// Package update tells whether a newer version of the app is published.
// It asks, and no more: the user fetches and installs a version themselves.
package update

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Releases is where the versions of the app are published.
const Releases = "https://github.com/vulcanshen/catree/releases"

// ErrNone is what Latest fails with where no version is published as the
// latest one.
var ErrNone = errors.New("no version is published")

// Latest asks which version is the latest published at releases, and
// returns it with the address of its page. The host answers the address
// of the latest by sending on to the page of its tag, as
// ".../releases/tag/v1.2.0": the version is read from there, and nothing
// of that page is fetched.
func Latest(ctx context.Context, client *http.Client, releases string) (version, page string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(releases, "/")+"/latest", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "catree")
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if client != nil {
		c.Transport, c.Timeout = client.Transport, client.Timeout
	}
	res, err := c.Do(req)
	if err != nil {
		return "", "", err
	}
	res.Body.Close()
	to, err := res.Location()
	if err != nil {
		// Sent nowhere, and not for there being no such place: the host
		// is busy or down, or something between answered in its stead.
		if res.StatusCode != http.StatusNotFound {
			return "", "", errors.New("update: the host answered " + res.Status)
		}
		return "", "", ErrNone
	}
	_, tag, found := strings.Cut(to.Path, "/releases/tag/")
	if !found || tag == "" {
		return "", "", ErrNone
	}
	return strings.TrimPrefix(tag, "v"), to.String(), nil
}

// Newer tells whether latest is a version after have, as semantic
// versioning orders them: 0.1.0-beta.4 before 0.1.0-beta.10, and that
// before 0.1.0. A version that cannot be read is not newer than any.
func Newer(have, latest string) bool {
	h, okH := parse(have)
	l, okL := parse(latest)
	if !okH || !okL {
		return false
	}
	for i := range 3 {
		if h.core[i] != l.core[i] {
			return l.core[i] > h.core[i]
		}
	}
	// With the same numbers, a version being tried comes before the one
	// that is not, and two being tried are told by their names in turn.
	switch {
	case len(h.pre) == 0 || len(l.pre) == 0:
		return len(h.pre) > 0 && len(l.pre) == 0
	}
	for i := 0; i < len(h.pre) && i < len(l.pre); i++ {
		a, b := h.pre[i], l.pre[i]
		if a == b {
			continue
		}
		na, errA := strconv.Atoi(a)
		nb, errB := strconv.Atoi(b)
		switch {
		case errA == nil && errB == nil:
			return nb > na
		case errA == nil:
			return true // a number comes before a word
		case errB == nil:
			return false
		}
		return b > a
	}
	return len(l.pre) > len(h.pre)
}

type version struct {
	core [3]int
	pre  []string
}

func parse(s string) (version, bool) {
	var v version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "+")
	core, pre, has := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	if has {
		if pre == "" {
			return v, false
		}
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}
