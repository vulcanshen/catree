package forge

import (
	"bytes"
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
	// Trace, when set, is told each thing asked and what came of it, to
	// find why a picture does not show: never what lets the user in.
	Trace func(format string, args ...any)
}

func (a *Avatars) trace(format string, args ...any) {
	if a.Trace != nil {
		a.Trace(format, args...)
	}
}

const (
	avatarSide = 96      // pixels a side, asked for
	avatarMax  = 1 << 20 // bytes, read at most
	// How long the lack of a picture is believed: it may be set since.
	avatarNone = 7 * 24 * time.Hour
	// How long what a host answered in the place of a picture is: the
	// page where one signs in may be there for a moment alone.
	avatarNoPicture = 24 * time.Hour
)

// ErrNoAvatar: nobody has a picture for the address.
var ErrNoAvatar = errors.New("no picture for this address")

// ErrHidden: the host does not show the repository to who asks.
var ErrHidden = errors.New("the repository is not visible")

// GitHub's addresses that hide a user's own: with the number of the
// account since 2017, the name alone before.
var noreply = regexp.MustCompile(`^(?:(\d+)\+)?([^@]+)@users\.noreply\.github\.com$`)

// errRefused is in what fails when the host would not answer who asked.
var errRefused = errors.New("refused")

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
// of the host that was asked, as another may have one for the same
// address, and another once Gravatar may be asked, which may have one.
func (a *Avatars) none(host string) string {
	sum := sha256.Sum256([]byte(host))
	end := "." + hex.EncodeToString(sum[:4])
	if a.Gravatar {
		return end + ".nowhere"
	}
	return end + ".none"
}

// Lookup returns the picture of an author, an image file as it came: from
// the directory when it was found before, or from the host of the
// repository, then from
// Gravatar if it may be asked. It fails with ErrNoAvatar when none has a
// picture, and otherwise when one could not be asked, which is not kept.
func (a *Avatars) Lookup(ctx context.Context, repo Repo, email, commit string) ([]byte, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	return a.kept(repo.Host, email, func() ([]byte, error) {
		data, err := a.ask(ctx, repo, email, commit)
		a.trace("avatar of %s on %s (%v, commit %.8s): %d bytes, %v", email, repo.Host, repo.Kind, commit, len(data), err)
		return data, err
	})
}

// LookupAt returns the picture of an account of the host, which the host
// said where it has: kept under key, as an author's under their address.
// A picture that is Gravatar's is asked for only if Gravatar may be.
func (a *Avatars) LookupAt(ctx context.Context, repo Repo, key, address string) ([]byte, error) {
	return a.kept(repo.Host, strings.ToLower(key), func() ([]byte, error) {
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
		data, err := a.get(ctx, address, token)
		if errors.Is(err, errRefused) {
			return nil, ErrNoAvatar // kept for its pages alone
		}
		return data, err
	})
}

// pictured reports whether data is a picture, all of it: an image by how
// it begins, and no more than is read of one.
func pictured(data []byte) bool {
	return len(data) <= avatarMax && strings.HasPrefix(http.DetectContentType(data), "image/")
}

// kept returns the picture kept under a name, or asks for it and keeps
// what came: the picture, or that the host has none.
func (a *Avatars) kept(host, email string, ask func() ([]byte, error)) ([]byte, error) {
	if email == "" {
		return nil, ErrNoAvatar
	}
	if a.Dir != "" {
		if data, err := os.ReadFile(a.file(email, ".img")); err == nil && pictured(data) {
			return data, nil
		}
		if info, err := os.Stat(a.file(email, a.none(host))); err == nil && a.now().Sub(info.ModTime()) < avatarNone {
			return nil, ErrNoAvatar
		}
	}
	data, err := ask()
	// The lack of one is believed from now; what was no picture, as if
	// it had been so long that a day of believing it is left.
	since := a.now()
	if err == nil && !pictured(data) {
		// The page where one signs in, or more than is read of a picture:
		// kept, it would be the picture for good. It may be so for a
		// moment alone, and is asked again sooner than the lack of one:
		// not each time the app starts.
		data, err = nil, fmt.Errorf("%w: what the host answered is no picture", ErrNoAvatar)
		since = since.Add(avatarNoPicture - avatarNone)
	}
	if a.Dir != "" && (err == nil || errors.Is(err, ErrNoAvatar)) {
		os.MkdirAll(a.Dir, 0o755)
		if err == nil {
			os.WriteFile(a.file(email, ".img"), data, 0o644)
		} else {
			os.WriteFile(a.file(email, a.none(host)), nil, 0o644)
			os.Chtimes(a.file(email, a.none(host)), since, since)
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
		// The host's own may be for who is signed in alone; another's is
		// not asked with what lets one in there.
		token := ""
		if a.Token != nil && repo.Kind == GitLab && strings.HasPrefix(address, Origin(repo.Host)+"/") {
			token = a.Token(repo.Host)
		}
		data, err := a.get(ctx, address, token)
		// A picture the host keeps for those signed in on its pages, which
		// is not what lets the app in, is none the app can show.
		if err == nil || !errors.Is(err, ErrNoAvatar) && !errors.Is(err, errRefused) {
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
		return a.onGitLab(ctx, repo, email, commit, token)
	}
	return "", ErrNoAvatar
}

// onGitLab returns where GitLab has the picture of an author. Three ways,
// each for those the one before does not find:
//
//   - by the address, which finds an account only by the address it shows
//     to all, that few set;
//   - by the commit, when the host has it: GitLab tells its author by any
//     address the account has confirmed, as its own pages do;
//   - as who is signed in, whose addresses it tells: for one's own commits
//     that are not pushed yet.
//
// A picture GitLab has from Gravatar is none: Gravatar is asked only if it
// may be, and for a picture that is one.
func (a *Avatars) onGitLab(ctx context.Context, repo Repo, email, commit, token string) (string, error) {
	own := func(address string) string {
		switch {
		case address == "" || strings.Contains(address, "gravatar.com"):
			return ""
		case strings.HasPrefix(address, "/"):
			return Origin(repo.Host) + address // as the GraphQL API gives it
		}
		return address
	}
	var found struct {
		AvatarURL string `json:"avatar_url"`
	}
	// One way refused is no reason not to try the next: what lets the
	// user in may not be let do everything. Refused and nothing found, it
	// is not the lack of a picture, and is asked again later.
	var refused error
	body, err := a.get(ctx, fmt.Sprintf("%s/avatar?email=%s&size=%d", repo.api(), url.QueryEscape(email), avatarSide), token)
	if err != nil && !errors.Is(err, ErrNoAvatar) {
		refused = err
	}
	if err == nil && json.Unmarshal(body, &found) == nil {
		if address := own(found.AvatarURL); address != "" {
			return address, nil
		}
	}
	if commit != "" {
		var got struct {
			Data struct {
				Project *struct {
					Repository *struct {
						Commit *struct {
							Author *struct {
								AvatarURL string `json:"avatarUrl"`
							} `json:"author"`
						} `json:"commit"`
					} `json:"repository"`
				} `json:"project"`
			} `json:"data"`
		}
		ask, _ := json.Marshal(map[string]any{
			"query":     `query($path: ID!, $ref: String!) { project(fullPath: $path) { repository { commit(ref: $ref) { author { avatarUrl } } } } }`,
			"variables": map[string]string{"path": repo.Path(), "ref": commit},
		})
		// A host too old for it, or one that does not show the repository,
		// answers otherwise: the next way is tried.
		body, err := a.post(ctx, Origin(repo.Host)+"/api/graphql", token, ask)
		if err != nil && !errors.Is(err, ErrNoAvatar) && refused == nil {
			refused = err
		}
		if err == nil && json.Unmarshal(body, &got) == nil {
			if p := got.Data.Project; p != nil && p.Repository != nil && p.Repository.Commit != nil && p.Repository.Commit.Author != nil {
				if address := own(p.Repository.Commit.Author.AvatarURL); address != "" {
					return address, nil
				}
			}
		}
	}
	if token != "" {
		var me struct {
			Email       string `json:"email"`
			CommitEmail string `json:"commit_email"`
			PublicEmail string `json:"public_email"`
			AvatarURL   string `json:"avatar_url"`
		}
		body, err := a.get(ctx, repo.api()+"/user", token)
		if err != nil && !errors.Is(err, ErrNoAvatar) && refused == nil {
			refused = err
		}
		if err == nil && json.Unmarshal(body, &me) == nil {
			for _, mine := range []string{me.Email, me.CommitEmail, me.PublicEmail} {
				if mine != "" && strings.EqualFold(mine, email) {
					if address := own(me.AvatarURL); address != "" {
						return address, nil
					}
				}
			}
		}
	}
	if refused != nil {
		return "", refused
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
	return a.do(ctx, http.MethodGet, address, token, nil)
}

// post sends a question in JSON to an address and reads the answer.
func (a *Avatars) post(ctx context.Context, address, token string, body []byte) ([]byte, error) {
	return a.do(ctx, http.MethodPost, address, token, body)
}

func (a *Avatars) do(ctx context.Context, method, address, token string, body []byte) ([]byte, error) {
	var sent io.Reader
	if body != nil {
		sent = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "catree")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		a.trace("avatar: %s %s (signed in: %t): %v", method, address, token != "", err)
		return nil, err
	}
	defer res.Body.Close()
	a.trace("avatar: %s %s (signed in: %t): %s, %s", method, address, token != "", res.Status, res.Header.Get("Content-Type"))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusUnprocessableEntity:
		return nil, ErrNoAvatar
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%s: %s: %w", req.URL.Host, res.Status, errRefused)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, avatarMax+1)) // one more tells that there was more
}
