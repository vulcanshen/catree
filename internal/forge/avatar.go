package forge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Avatars finds the pictures of the authors of commits, by their
// addresses, and keeps them in a directory: a picture is asked for once,
// and so is the lack of one, for a while.
type Avatars struct {
	// Dir is where the pictures are kept, "" to keep none.
	Dir string
	// Client makes the requests: http.DefaultClient when nil.
	Client *http.Client
	// Gravatar is asked, after the host of the repository, when set. It
	// is somebody else than the host, who learns a hash of the address.
	Gravatar bool
	// Token returns what the host lets the user in with, "" for none.
	Token func(host string) string
	// Now is the time, time.Now when nil.
	Now func() time.Time
}

const (
	avatarSide = 96      // pixels a side, asked for
	avatarMax  = 1 << 20 // bytes, read at most
	// How long the lack of a picture is believed: it may be set since.
	avatarNone = 7 * 24 * time.Hour
)

// ErrNoAvatar: nobody has a picture for the address.
var ErrNoAvatar = errors.New("no picture for this address")

// ErrHidden: the host does not show the repository to who asks.
var ErrHidden = errors.New("the repository is not visible")

// GitHub's addresses that hide a user's own: with the number of the
// account since 2017, the name alone before.
var noreply = regexp.MustCompile(`^(?:(\d+)\+)?([^@]+)@users\.noreply\.github\.com$`)

func (a *Avatars) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Avatars) file(email, ext string) string {
	sum := sha256.Sum256([]byte(email))
	return filepath.Join(a.Dir, hex.EncodeToString(sum[:16])+ext)
}

// none is the end of the name of the file that says nobody had a picture:
// another once Gravatar may be asked, which may have one.
func (a *Avatars) none() string {
	if a.Gravatar {
		return ".nowhere"
	}
	return ".nohost"
}

// Lookup returns the picture of an author, an image file as it came: from
// the directory when it was found before, or from the host of the
// repository, then from
// Gravatar if it may be asked. It fails with ErrNoAvatar when none has a
// picture, and otherwise when one could not be asked, which is not kept.
func (a *Avatars) Lookup(ctx context.Context, repo Repo, email, commit string) ([]byte, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	return a.kept(email, func() ([]byte, error) { return a.ask(ctx, repo, email, commit) })
}

// LookupAt returns the picture of an account of the host, which the host
// said where it has: kept under key, as an author's under their address.
// A picture that is Gravatar's is asked for only if Gravatar may be.
func (a *Avatars) LookupAt(ctx context.Context, repo Repo, key, address string) ([]byte, error) {
	return a.kept(strings.ToLower(key), func() ([]byte, error) {
		if address == "" || strings.Contains(address, "gravatar.com") && !a.Gravatar {
			return nil, ErrNoAvatar
		}
		// The host's own may be for who is signed in alone.
		token := ""
		if a.Token != nil && strings.HasPrefix(address, Origin(repo.Host)+"/") {
			token = a.Token(repo.Host)
		}
		if repo.Kind == GitHub {
			address = sized(address, "s")
		}
		return a.get(ctx, address, token)
	})
}

// kept returns the picture kept under a name, or asks for it and keeps
// what came: the picture, or that there is none.
func (a *Avatars) kept(email string, ask func() ([]byte, error)) ([]byte, error) {
	if email == "" {
		return nil, ErrNoAvatar
	}
	if a.Dir != "" {
		if data, err := os.ReadFile(a.file(email, ".img")); err == nil {
			return data, nil
		}
		if info, err := os.Stat(a.file(email, a.none())); err == nil && a.now().Sub(info.ModTime()) < avatarNone {
			return nil, ErrNoAvatar
		}
	}
	data, err := ask()
	if a.Dir != "" && (err == nil || errors.Is(err, ErrNoAvatar)) {
		os.MkdirAll(a.Dir, 0o755)
		if err == nil {
			os.WriteFile(a.file(email, ".img"), data, 0o644)
		} else {
			os.WriteFile(a.file(email, a.none()), nil, 0o644)
			os.Chtimes(a.file(email, a.none()), a.now(), a.now())
		}
	}
	return data, err
}

// ask asks the host, then Gravatar.
func (a *Avatars) ask(ctx context.Context, repo Repo, email, commit string) ([]byte, error) {
	address, err := a.onHost(ctx, repo, email, commit)
	if err != nil && !errors.Is(err, ErrNoAvatar) {
		return nil, err
	}
	if address != "" {
		data, err := a.get(ctx, address, "")
		if err == nil || !errors.Is(err, ErrNoAvatar) {
			return data, err
		}
	}
	if !a.Gravatar {
		return nil, ErrNoAvatar
	}
	sum := sha256.Sum256([]byte(email))
	return a.get(ctx, fmt.Sprintf("https://www.gravatar.com/avatar/%s?d=404&s=%d", hex.EncodeToString(sum[:]), avatarSide), "")
}

// onHost returns where the host of the repository has the picture.
func (a *Avatars) onHost(ctx context.Context, repo Repo, email, commit string) (string, error) {
	token := ""
	if a.Token != nil {
		token = a.Token(repo.Host)
	}
	switch repo.Kind {
	case GitHub:
		if m := noreply.FindStringSubmatch(email); m != nil && repo.Host == "github.com" {
			// The address itself tells whose it is: nothing to ask.
			if m[1] != "" {
				return fmt.Sprintf("https://avatars.githubusercontent.com/u/%s?s=%d", m[1], avatarSide), nil
			}
			return fmt.Sprintf("https://github.com/%s.png?size=%d", url.PathEscape(m[2]), avatarSide), nil
		}
		// A commit of theirs that the repository has on GitHub tells their
		// account: any, as the one shown may not be pushed yet.
		var found []struct {
			Author *struct {
				AvatarURL string `json:"avatar_url"`
			} `json:"author"`
		}
		body, err := a.get(ctx, repo.api()+"/repos/"+repo.Path()+"/commits?author="+url.QueryEscape(email)+"&per_page=1", token)
		if errors.Is(err, ErrNoAvatar) {
			// The repository itself is not there for who asks: signed in,
			// it may be, so this is not the lack of a picture.
			return "", ErrHidden
		}
		if err != nil {
			return "", err
		}
		if json.Unmarshal(body, &found) != nil || len(found) == 0 || found[0].Author == nil || found[0].Author.AvatarURL == "" {
			return "", ErrNoAvatar
		}
		return sized(found[0].Author.AvatarURL, "s"), nil
	case GitLab:
		var found struct {
			AvatarURL string `json:"avatar_url"`
		}
		body, err := a.get(ctx, fmt.Sprintf("%s/avatar?email=%s&size=%d", repo.api(), url.QueryEscape(email), avatarSide), token)
		if err != nil {
			return "", err
		}
		// For an address it does not know, GitLab answers with Gravatar's,
		// which is asked only if it may be, and for a picture that is one.
		if json.Unmarshal(body, &found) != nil || found.AvatarURL == "" || strings.Contains(found.AvatarURL, "gravatar.com") {
			return "", ErrNoAvatar
		}
		return found.AvatarURL, nil
	}
	return "", ErrNoAvatar
}

// sized asks for the picture at an address in the size wanted.
func sized(address, param string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	q := u.Query()
	q.Set(param, fmt.Sprint(avatarSide))
	u.RawQuery = q.Encode()
	return u.String()
}

// get reads what is at an address: ErrNoAvatar when nothing is.
func (a *Avatars) get(ctx context.Context, address, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "catree")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusUnprocessableEntity:
		return nil, ErrNoAvatar
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, avatarMax))
}
