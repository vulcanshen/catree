package forge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for remote, want := range map[string]Repo{
		"https://github.com/ada/engine.git":             {GitHub, "github.com", "ada", "engine"},
		"git@github.com:ada/engine.git":                 {GitHub, "github.com", "ada", "engine"},
		"ssh://git@github.com/ada/engine":               {GitHub, "github.com", "ada", "engine"},
		"https://gitlab.com/group/sub/engine.git":       {GitLab, "gitlab.com", "group/sub", "engine"},
		"git@gitlab.example.org:group/engine.git":       {GitLab, "gitlab.example.org", "group", "engine"},
		"https://user:secret@GitHub.com/ada/engine.git": {GitHub, "github.com", "ada", "engine"},
		"https://code.example.org/team/engine.git":      {GitLab, "code.example.org", "team", "engine"},
	} {
		got, ok := Parse(remote, map[string]Kind{"code.example.org": GitLab})
		if !ok || got != want {
			t.Errorf("%s: %+v, %v; want %+v", remote, got, ok, want)
		}
	}
	for _, remote := range []string{"", "/home/ada/engine.git", "file:///home/ada/engine.git", "https://example.org/ada/engine.git",
		"https://github.com/engine", "../engine"} {
		if got, ok := Parse(remote, nil); ok {
			t.Errorf("%q is %+v", remote, got)
		}
	}
}

// elsewhere sends every request to a server of the test, which sees the
// host it was for.
type elsewhere struct{ to *url.URL }

func (e elsewhere) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Host", req.URL.Host)
	req.URL.Scheme, req.URL.Host = e.to.Scheme, e.to.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestAvatars(t *testing.T) {
	var asked []string
	limited := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.RequestURI()
		asked = append(asked, at)
		switch {
		case limited:
			w.WriteHeader(http.StatusForbidden)
		case at == "avatars.githubusercontent.com/u/42?s=96":
			w.Write([]byte("picture of 42"))
		case at == "github.com/old.png?size=96":
			w.Write([]byte("picture of old"))
		case at == "api.github.com/repos/ada/engine/commits/c0ffee":
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Errorf("asked with %q", r.Header.Get("Authorization"))
			}
			w.Write([]byte(`{"author": {"avatar_url": "https://avatars.githubusercontent.com/u/7?v=4"}}`))
		case at == "avatars.githubusercontent.com/u/7?s=96&v=4":
			if r.Header.Get("Authorization") != "" {
				t.Error("the token went with the request for the picture")
			}
			w.Write([]byte("picture of 7"))
		case at == "api.github.com/repos/ada/engine/commits/beef":
			w.Write([]byte(`{"author": null}`))
		case at == "gitlab.com/api/v4/avatar?email=grace%40example.com&size=96":
			w.Write([]byte(`{"avatar_url": "https://gitlab.com/uploads/grace.png"}`))
		case at == "gitlab.com/uploads/grace.png":
			w.Write([]byte("picture of grace"))
		case strings.HasPrefix(at, "gitlab.com/api/v4/avatar?email=nobody"):
			w.Write([]byte(`{"avatar_url": "https://secure.gravatar.com/avatar/abc?s=96&d=identicon"}`))
		case strings.HasPrefix(at, "www.gravatar.com/avatar/") && strings.HasSuffix(at, "?d=404&s=96"):
			if strings.Contains(at, "example") {
				t.Errorf("the address went to Gravatar: %s", at)
			}
			w.Write([]byte("picture of Gravatar"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	a := &Avatars{
		Dir:    t.TempDir(),
		Client: &http.Client{Transport: elsewhere{to}},
		Token:  func(host string) string { return map[string]string{"github.com": "secret"}[host] },
		Now:    func() time.Time { return now },
	}
	hub := Repo{GitHub, "github.com", "ada", "engine"}
	lab := Repo{GitLab, "gitlab.com", "group", "engine"}
	ctx := context.Background()
	want := func(repo Repo, email, commit, picture string) {
		t.Helper()
		got, err := a.Lookup(ctx, repo, email, commit)
		if picture == "" {
			if !errors.Is(err, ErrNoAvatar) {
				t.Errorf("%s: %q, %v; want none", email, got, err)
			}
		} else if err != nil || string(got) != picture {
			t.Errorf("%s: %q, %v; want %q", email, got, err, picture)
		}
	}

	// The addresses GitHub gives tell whose they are.
	want(hub, "42+ada@users.noreply.github.com", "", "picture of 42")
	want(hub, "Old@users.noreply.github.com", "", "picture of old")
	// Another is the author of a commit, which GitHub knows the account of.
	want(hub, "ada@example.com", "c0ffee", "picture of 7")
	// Asked once: the next time it comes from the directory.
	n := len(asked)
	want(hub, " Ada@Example.com ", "c0ffee", "picture of 7")
	if len(asked) != n {
		t.Errorf("asked again: %q", asked[n:])
	}
	// No account, no picture: and that is kept too, for a while.
	want(hub, "ghost@example.com", "beef", "")
	n = len(asked)
	want(hub, "ghost@example.com", "beef", "")
	if len(asked) != n {
		t.Errorf("asked again for none: %q", asked[n:])
	}
	now = now.Add(8 * 24 * time.Hour)
	want(hub, "ghost@example.com", "beef", "")
	if len(asked) == n {
		t.Error("not asked again after a week")
	}

	// GitLab is asked by the address; what it has from Gravatar is none.
	want(lab, "grace@example.com", "", "picture of grace")
	want(lab, "nobody@example.com", "", "")

	// Gravatar is asked last, when it may be, and gets a hash.
	a.Gravatar, a.Dir = true, t.TempDir()
	want(lab, "nobody@example.com", "", "picture of Gravatar")
	want(Repo{}, "nobody@example.com", "", "picture of Gravatar")

	// Refused for now is not the lack of a picture: asked again later.
	limited = true
	if _, err := a.Lookup(ctx, hub, "later@example.com", "c0ffee"); err == nil || errors.Is(err, ErrNoAvatar) {
		t.Errorf("refused: %v", err)
	}
	limited = false
	want(hub, "later@example.com", "c0ffee", "picture of 7")
}

func TestLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.RequestURI()
		switch {
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		case at == "api.github.com/user" || at == "github.example.org/api/v3/user":
			w.Write([]byte(`{"login": "ada"}`))
		case at == "gitlab.example.org/api/v4/user":
			w.Write([]byte(`{"username": "grace"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	for _, c := range []struct {
		kind       Kind
		host, want string
	}{{GitHub, "github.com", "ada"}, {GitHub, "github.example.org", "ada"}, {GitLab, "gitlab.example.org", "grace"}} {
		if got, err := Login(ctx, client, c.kind, c.host, "good"); err != nil || got != c.want {
			t.Errorf("%s: %q, %v", c.host, got, err)
		}
	}
	if _, err := Login(ctx, client, GitHub, "github.com", "bad"); !errors.Is(err, ErrRefused) {
		t.Errorf("a bad token: %v", err)
	}
}

func TestPulls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Host") + r.URL.EscapedPath() + "?" + r.URL.RawQuery {
		case "api.github.com/repos/ada/engine/pulls?state=open&per_page=100":
			w.Write([]byte(`[{"number": 12, "title": "Add the parser", "html_url": "https://github.com/ada/engine/pull/12", "draft": true,
				"user": {"login": "grace"}, "head": {"ref": "feature"}, "base": {"ref": "main"}}]`))
		case "gitlab.com/api/v4/projects/group%2Fsub%2Fengine/merge_requests?state=opened&per_page=100":
			w.Write([]byte(`[{"iid": 7, "title": "Fix it", "web_url": "https://gitlab.com/group/sub/engine/-/merge_requests/7",
				"author": {"username": "ada"}, "source_branch": "hotfix", "target_branch": "main"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	hub := Repo{GitHub, "github.com", "ada", "engine"}
	lab := Repo{GitLab, "gitlab.com", "group/sub", "engine"}
	got, err := Pulls(context.Background(), client, hub, "")
	if want := (Pull{12, "Add the parser", "grace", "feature", "main", "https://github.com/ada/engine/pull/12", true}); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("GitHub: %+v, %v", got, err)
	}
	got, err = Pulls(context.Background(), client, lab, "")
	if want := (Pull{7, "Fix it", "ada", "hotfix", "main", "https://gitlab.com/group/sub/engine/-/merge_requests/7", false}); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("GitLab: %+v, %v", got, err)
	}
	if got := hub.NewPull("fix/a b"); got != "https://github.com/ada/engine/compare/fix%2Fa%20b?expand=1" {
		t.Error(got)
	}
	if got := lab.NewPull("fix/a"); got != "https://gitlab.com/group/sub/engine/-/merge_requests/new?merge_request%5Bsource_branch%5D=fix%2Fa" {
		t.Error(got)
	}
}
