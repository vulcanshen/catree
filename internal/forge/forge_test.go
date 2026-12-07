package forge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// png is what a picture begins with for the tests: by it a PNG is known.
const png = "\x89PNG\r\n\x1a\n"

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
	// Hosts with a port, without https, or with a number for a name are
	// known by where the user said their pages are; ssh, which has a port
	// of its own, goes by the name alone.
	own := map[string]Kind{"http://10.0.0.5:8080": GitLab, "git.example.org:8443": GitHub}
	for remote, want := range map[string]Repo{
		"http://10.0.0.5:8080/team/engine.git":      {GitLab, "http://10.0.0.5:8080", "team", "engine"},
		"ssh://git@10.0.0.5:2222/team/engine.git":   {GitLab, "http://10.0.0.5:8080", "team", "engine"},
		"git@10.0.0.5:team/engine.git":              {GitLab, "http://10.0.0.5:8080", "team", "engine"},
		"https://git.example.org:8443/ada/engine":   {GitHub, "git.example.org:8443", "ada", "engine"},
		"git@git.example.org:ada/engine.git":        {GitHub, "git.example.org:8443", "ada", "engine"},
		"http://gitlab.example.org/team/engine.git": {GitLab, "http://gitlab.example.org", "team", "engine"},
	} {
		got, ok := Parse(remote, own)
		if !ok || got != want {
			t.Errorf("%s: %+v, %v; want %+v", remote, got, ok, want)
		}
	}
	if got := (Repo{GitLab, "http://10.0.0.5:8080", "team", "engine"}); got.Web() != "http://10.0.0.5:8080/team/engine" || got.api() != "http://10.0.0.5:8080/api/v4" || !Plain(got.Host) {
		t.Errorf("web %s, api %s", got.Web(), got.api())
	}
	if _, ok := Parse("http://10.0.0.9:8080/team/engine.git", own); ok {
		t.Error("a host nobody said the kind of is known")
	}
	// Two hosts with the same number and other ports: ssh, which tells
	// neither, is of the same one every time.
	two := map[string]Kind{"http://192.168.1.5:8080": GitLab, "192.168.1.5:3000": GitHub}
	for range 50 {
		if got, _ := Parse("git@192.168.1.5:team/app.git", two); got.Host != "192.168.1.5:3000" {
			t.Fatalf("of two with the same number: %+v", got)
		}
	}
	// A number of the longer kind has colons that begin no port.
	six := map[string]Kind{"http://[::1]:8080": GitLab}
	if got, ok := Parse("ssh://git@[::1]:2222/team/app.git", six); !ok || got != (Repo{GitLab, "http://[::1]:8080", "team", "app"}) {
		t.Errorf("a number with colons: %+v, %v", got, ok)
	}
	// In the short form of ssh too, where it is between brackets.
	if got, ok := Parse("git@[::1]:team/app.git", six); !ok || got != (Repo{GitLab, "http://[::1]:8080", "team", "app"}) {
		t.Errorf("a number with colons, the short form: %+v, %v", got, ok)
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
			w.Write([]byte(png + "picture of 42"))
		case at == "github.com/old.png?size=96":
			w.Write([]byte(png + "picture of old"))
		case at == "api.github.com/repos/ada/engine/commits?author=ada%40example.com&per_page=1",
			at == "api.github.com/repos/ada/engine/commits?author=later%40example.com&per_page=1":
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Errorf("asked with %q", r.Header.Get("Authorization"))
			}
			w.Write([]byte(`[{"author": {"avatar_url": "https://avatars.githubusercontent.com/u/7?v=4"}}]`))
		case at == "avatars.githubusercontent.com/u/7?s=96&v=4":
			if r.Header.Get("Authorization") != "" {
				t.Error("the token went with the request for the picture")
			}
			w.Write([]byte(png + "picture of 7"))
		case at == "api.github.com/repos/ada/engine/commits?author=ghost%40example.com&per_page=1":
			w.Write([]byte(`[]`))
		case at == "gitlab.com/api/v4/avatar?email=grace%40example.com&size=96":
			w.Write([]byte(`{"avatar_url": "https://gitlab.com/uploads/grace.png"}`))
		case at == "gitlab.com/uploads/grace.png":
			w.Write([]byte(png + "picture of grace"))
		case strings.HasPrefix(at, "git.example.com/api/v4/avatar?email=locked"):
			w.Write([]byte(`{"avatar_url": "https://git.example.com/uploads/locked.png"}`))
		case at == "git.example.com/uploads/locked.png":
			w.WriteHeader(http.StatusUnauthorized) // for those signed in on its pages alone
		case strings.HasPrefix(at, "git.example.com/api/v4/avatar?email=refused"):
			w.WriteHeader(http.StatusForbidden) // what lets the user in may not ask this
		case strings.HasPrefix(at, "git.example.com/api/v4/avatar?email="):
			// The host of one's own knows nobody by an address shown to all.
			w.Write([]byte(`{"avatar_url": null}`))
		case at == "git.example.com/api/graphql":
			body, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer inside" || !strings.Contains(string(body), `"path":"group/engine"`) {
				t.Errorf("asked the graph %s as %q: %s", r.Method, r.Header.Get("Authorization"), body)
			}
			switch {
			case strings.Contains(string(body), `"ref":"c0ffee"`):
				w.Write([]byte(`{"data": {"project": {"repository": {"commit": {"author": {"avatarUrl": "/uploads/-/system/user/avatar/7/hopper.png"}}}}}}`))
			case strings.Contains(string(body), `"ref":"fresh"`):
				w.Write([]byte(`{"data": {"project": {"repository": {"commit": null}}}}`)) // not pushed
			default:
				w.Write([]byte(`{"data": {"project": {"repository": {"commit": {"author": null}}}}}`))
			}
		case at == "git.example.com/uploads/-/system/user/avatar/7/hopper.png", at == "git.example.com/uploads/me.png":
			if r.Header.Get("Authorization") != "Bearer inside" {
				t.Errorf("the host's own picture asked as %q", r.Header.Get("Authorization"))
			}
			w.Write([]byte(png + "picture at " + r.URL.Path))
		case at == "git.example.com/api/v4/user":
			w.Write([]byte(`{"email": "me@example.com", "commit_email": "Me@Work.example.com", "avatar_url": "https://git.example.com/uploads/me.png"}`))
		case strings.HasPrefix(at, "gitlab.com/api/v4/avatar?email=nobody"):
			w.Write([]byte(`{"avatar_url": "https://secure.gravatar.com/avatar/abc?s=96&d=identicon"}`))
		case strings.HasPrefix(at, "www.gravatar.com/avatar/") && strings.HasSuffix(at, "?d=404&s=96"):
			if strings.Contains(at, "example") {
				t.Errorf("the address went to Gravatar: %s", at)
			}
			w.Write([]byte(png + "picture of Gravatar"))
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
		Token: func(host string) string {
			return map[string]string{"github.com": "secret", "git.example.com": "inside"}[host]
		},
		Now: func() time.Time { return now },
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
	want(hub, "42+ada@users.noreply.github.com", "", png+"picture of 42")
	want(hub, "Old@users.noreply.github.com", "", png+"picture of old")
	// Another is the author of a commit, which GitHub knows the account of.
	want(hub, "ada@example.com", "c0ffee", png+"picture of 7")
	// Asked once: the next time it comes from the directory.
	n := len(asked)
	want(hub, " Ada@Example.com ", "c0ffee", png+"picture of 7")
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
	want(lab, "grace@example.com", "", png+"picture of grace")
	want(lab, "nobody@example.com", "", "")

	// A host of one's own knows few by their address: it tells the author
	// of a commit it has, and who is signed in by their own addresses, for
	// the commits not pushed yet. Others it does not know have none.
	own := Repo{GitLab, "git.example.com", "group", "engine"}
	want(own, "hopper@example.com", "c0ffee", png+"picture at /uploads/-/system/user/avatar/7/hopper.png")
	want(own, "me@work.example.com", "fresh", png+"picture at /uploads/me.png")
	want(own, "stranger@example.com", "beef", "")
	// One way refused, the next is tried; refused and nothing found is
	// not the lack of a picture.
	want(own, "refused@example.com", "c0ffee", png+"picture at /uploads/-/system/user/avatar/7/hopper.png")
	if _, err := a.Lookup(ctx, own, "refused-too@example.com", "beef"); err == nil || errors.Is(err, ErrNoAvatar) {
		t.Errorf("refused, and nothing found: %v", err)
	}
	// A picture the host keeps for its pages alone is none, and is not
	// asked for again.
	want(own, "locked@example.com", "", "")
	n = len(asked)
	want(own, "locked@example.com", "", "")
	if len(asked) != n {
		t.Error("a picture refused was asked for again")
	}
	// The lack of a picture is of the host asked: another may have one.
	want(lab, "nobody@example.com", "", "")
	want(hub, "ghost@example.com", "beef", "")
	n = len(asked)
	want(own, "ghost@example.com", "c0ffee", png+"picture at /uploads/-/system/user/avatar/7/hopper.png")
	if len(asked) == n {
		t.Error("none on one host was believed of another")
	}

	// Gravatar is asked last, when it may be, and gets a hash.
	a.Gravatar, a.Dir = true, t.TempDir()
	want(lab, "nobody@example.com", "", png+"picture of Gravatar")
	want(Repo{}, "nobody@example.com", "", png+"picture of Gravatar")

	// A repository the host does not show is not the lack of a picture
	// either: signed in, it may be there.
	if _, err := a.Lookup(ctx, Repo{GitHub, "github.com", "ada", "private"}, "ada@example.org", ""); !errors.Is(err, ErrHidden) {
		t.Errorf("hidden: %v", err)
	}

	// Refused for now is not the lack of a picture: asked again later.
	limited = true
	if _, err := a.Lookup(ctx, hub, "later@example.com", "c0ffee"); err == nil || errors.Is(err, ErrNoAvatar) {
		t.Errorf("refused: %v", err)
	}
	limited = false
	want(hub, "later@example.com", "c0ffee", png+"picture of 7")
}

// What a host answers in the place of a picture, the page where one signs
// in or more than is read of one, is not kept as the picture, and so is
// one that was kept so before. It is not asked for again at once either,
// each time the app starts: a day later, for it may be so for a moment
// alone.
func TestWhatIsNoPictureIsNotKept(t *testing.T) {
	answer, asked := "<!DOCTYPE html><html><body>Sign in</body></html>", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	a := &Avatars{Dir: t.TempDir(), Client: &http.Client{Transport: elsewhere{to}}, Now: func() time.Time { return now }}
	hub := Repo{GitHub, "github.com", "ada", "engine"}
	ctx := context.Background()
	const email = "42+ada@users.noreply.github.com"

	if got, err := a.Lookup(ctx, hub, email, ""); err == nil {
		t.Errorf("a page: %q, %v", got, err)
	}
	if kept, _ := filepath.Glob(filepath.Join(a.Dir, "*.img")); len(kept) != 0 {
		t.Errorf("kept %q", kept)
	}
	// Not asked again the same day, by another that starts with the same
	// directory.
	was := asked
	again := &Avatars{Dir: a.Dir, Client: a.Client, Now: a.Now}
	if _, err := again.Lookup(ctx, hub, email, ""); !errors.Is(err, ErrNoAvatar) || asked != was {
		t.Errorf("the same day: %v, asked %d times more", err, asked-was)
	}
	// A day later it is, though the lack of one is believed for longer.
	now = now.Add(25 * time.Hour)
	answer = png + strings.Repeat("x", avatarMax)
	if got, err := a.Lookup(ctx, hub, email, ""); err == nil || asked == was {
		t.Errorf("too much of one: %d bytes, %v, asked %d times more", len(got), err, asked-was)
	}
	if kept, _ := filepath.Glob(filepath.Join(a.Dir, "*.img")); len(kept) != 0 {
		t.Errorf("kept %q", kept)
	}
	now = now.Add(25 * time.Hour)
	// What an earlier version kept is not believed.
	os.WriteFile(a.file(email, ".img"), []byte("<html>"), 0o644)
	answer = png + "picture of 42"
	for range 2 {
		if got, err := a.Lookup(ctx, hub, email, ""); err != nil || string(got) != answer {
			t.Errorf("a picture: %q, %v", got, err)
		}
	}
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
		case "api.github.com/repos/ada/engine/pulls?state=open&per_page=100&page=1":
			w.Write([]byte(`[{"number": 12, "title": "Add the parser", "html_url": "https://github.com/ada/engine/pull/12", "draft": true,
				"user": {"login": "grace", "avatar_url": "https://avatars.githubusercontent.com/u/7?v=4"}, "head": {"ref": "feature", "repo": {"full_name": "Ada/Engine"}}, "base": {"ref": "main"}},
				{"number": 13, "title": "From a fork", "html_url": "u", "user": {"login": "eve"}, "head": {"ref": "main", "repo": {"full_name": "eve/engine"}}, "base": {"ref": "main"}}]`))
		case "gitlab.com/api/v4/projects/group%2Fsub%2Fengine/merge_requests?state=opened&per_page=100&page=1":
			w.Write([]byte(`[{"iid": 7, "title": "Fix it", "web_url": "https://gitlab.com/group/sub/engine/-/merge_requests/7",
				"author": {"username": "ada"}, "source_branch": "hotfix", "target_branch": "main", "source_project_id": 3, "target_project_id": 3},
				{"iid": 8, "title": "From a fork", "web_url": "u", "author": {"username": "eve"}, "source_branch": "main", "target_branch": "main", "source_project_id": 9, "target_project_id": 3}]`))
		case "api.github.com/repos/ada/engine/pulls?state=closed&sort=updated&direction=desc&per_page=100&page=1":
			// Merged or not, GitHub has them closed: told apart once read.
			w.Write([]byte(`[{"number": 9, "title": "Was merged", "html_url": "u9", "merged_at": "2026-01-02T03:04:05Z", "user": {"login": "grace"}, "head": {"ref": "done", "repo": {"full_name": "ada/engine"}}, "base": {"ref": "main"}},
				{"number": 8, "title": "Was dropped", "html_url": "u8", "merged_at": null, "user": {"login": "eve"}, "head": {"ref": "dropped", "repo": {"full_name": "ada/engine"}}, "base": {"ref": "main"}}]`))
		case "gitlab.com/api/v4/projects/group%2Fsub%2Fengine/merge_requests?state=merged&order_by=updated_at&sort=desc&per_page=100&page=1":
			w.Write([]byte(`[{"iid": 5, "title": "Was merged", "web_url": "u5", "author": {"username": "ada"}, "source_branch": "done", "target_branch": "main", "source_project_id": 3, "target_project_id": 3}]`))
		case "gitlab.com/api/v4/projects/group%2Fsub%2Fengine/merge_requests?state=closed&order_by=updated_at&sort=desc&per_page=100&page=1":
			w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	hub := Repo{GitHub, "github.com", "ada", "engine"}
	lab := Repo{GitLab, "gitlab.com", "group/sub", "engine"}
	got, err := Pulls(context.Background(), client, hub, "", nil)
	if want := (Pull{12, "Add the parser", "grace", "feature", "main", "https://github.com/ada/engine/pull/12", true, false, "https://avatars.githubusercontent.com/u/7?v=4", ""}); err != nil || len(got) != 2 || got[0] != want || !got[1].Fork {
		t.Errorf("GitHub: %+v, %v", got, err)
	}
	got, err = Pulls(context.Background(), client, lab, "", nil)
	if want := (Pull{7, "Fix it", "ada", "hotfix", "main", "https://gitlab.com/group/sub/engine/-/merge_requests/7", false, false, "", ""}); err != nil || len(got) != 2 || got[0] != want || !got[1].Fork {
		t.Errorf("GitLab: %+v, %v", got, err)
	}
	// Those open no longer: merged, or closed without it.
	for _, c := range []struct {
		repo   Repo
		state  string
		titles string
	}{{hub, Merged, "Was merged"}, {hub, Closed, "Was dropped"}, {lab, Merged, "Was merged"}, {lab, Closed, ""}} {
		got, more, err := Past(context.Background(), client, c.repo, "", c.state, 1)
		var titles []string
		for _, p := range got {
			titles = append(titles, p.Title)
			if p.State != c.state {
				t.Errorf("%s, %s: %q is %q", c.repo.Host, c.state, p.Title, p.State)
			}
		}
		if err != nil || more || strings.Join(titles, ",") != c.titles {
			t.Errorf("%s, %s: %q, more %v, %v", c.repo.Host, c.state, titles, more, err)
		}
	}
	if got := hub.NewPull("fix/a b"); got != "https://github.com/ada/engine/compare/fix%2Fa%20b?expand=1" {
		t.Error(got)
	}
	if got := lab.NewPull("fix/a"); got != "https://gitlab.com/group/sub/engine/-/merge_requests/new?merge_request%5Bsource_branch%5D=fix%2Fa" {
		t.Error(got)
	}
}

func TestSignInByDevice(t *testing.T) {
	asked := 0
	said := "authorization_pending"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		at := r.Header.Get("X-Host") + r.URL.Path
		if r.Form.Get("client_id") != "app" {
			w.Write([]byte(`{"error": "invalid_client"}`))
			return
		}
		switch at {
		case "github.com/login/device/code":
			if r.Form.Get("scope") != "repo read:user" {
				t.Errorf("scope %q", r.Form.Get("scope"))
			}
			w.Write([]byte(`{"device_code": "dev", "user_code": "WDJB-MJHT", "verification_uri": "https://github.com/login/device", "interval": 5, "expires_in": 900}`))
		case "gitlab.example.org/oauth/authorize_device":
			w.Write([]byte(`{"device_code": "dev", "user_code": "ABCD1234", "verification_uri": "https://gitlab.example.org/oauth/device",
				"verification_uri_complete": "https://gitlab.example.org/oauth/device?user_code=ABCD1234", "interval": 5, "expires_in": 300}`))
		case "github.com/login/oauth/access_token", "gitlab.example.org/oauth/token":
			if r.Form.Get("grant_type") == "refresh_token" {
				if r.Form.Get("refresh_token") != "again" {
					w.Write([]byte(`{"error": "invalid_grant"}`))
					return
				}
				w.Write([]byte(`{"access_token": "second", "refresh_token": "again2", "expires_in": 7200}`))
				return
			}
			asked++
			switch {
			case r.Form.Get("device_code") != "dev":
				w.Write([]byte(`{"error": "bad_verification_code"}`))
			case asked < 3:
				w.Write([]byte(`{"error": "` + said + `"}`))
			case strings.HasPrefix(at, "gitlab"):
				w.Write([]byte(`{"access_token": "first", "refresh_token": "again", "expires_in": 7200}`))
			default:
				w.Write([]byte(`{"access_token": "lasting", "token_type": "bearer"}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	var slept []time.Duration
	sleep := func(d time.Duration) { slept = append(slept, d) }

	// GitHub: the code goes in the address of the page; the token lasts.
	d, err := StartDevice(ctx, client, GitHub, "github.com", "app")
	if err != nil || d.UserCode != "WDJB-MJHT" || d.URL != "https://github.com/login/device?user_code=WDJB-MJHT" {
		t.Fatalf("%+v, %v", d, err)
	}
	said = "slow_down"
	tok, err := AwaitDevice(ctx, client, GitHub, "github.com", "app", d, sleep)
	if err != nil || tok.Access != "lasting" || tok.Refresh != "" || !tok.Expires.IsZero() {
		t.Errorf("%+v, %v", tok, err)
	}
	// Told to slow down twice, it waits longer each time.
	if want := []time.Duration{5 * time.Second, 10 * time.Second, 15 * time.Second}; fmt.Sprint(slept) != fmt.Sprint(want) {
		t.Errorf("slept %v", slept)
	}

	// GitLab gives the page with the code, and a token to get another with.
	asked, said = 0, "authorization_pending"
	d, err = StartDevice(ctx, client, GitLab, "gitlab.example.org", "app")
	if err != nil || d.URL != "https://gitlab.example.org/oauth/device?user_code=ABCD1234" {
		t.Fatalf("%+v, %v", d, err)
	}
	tok, err = AwaitDevice(ctx, client, GitLab, "gitlab.example.org", "app", d, sleep)
	if err != nil || tok.Access != "first" || tok.Refresh != "again" || time.Until(tok.Expires) < time.Hour {
		t.Errorf("%+v, %v", tok, err)
	}
	tok, err = Refresh(ctx, client, GitLab, "gitlab.example.org", "app", tok.Refresh)
	if err != nil || tok.Access != "second" || tok.Refresh != "again2" {
		t.Errorf("refreshed: %+v, %v", tok, err)
	}
	if _, err := Refresh(ctx, client, GitLab, "gitlab.example.org", "app", "stale"); !errors.Is(err, ErrRefused) {
		t.Errorf("a stale one: %v", err)
	}

	// A host that does not know the application says so.
	if _, err := StartDevice(ctx, client, GitHub, "github.com", "other"); !errors.Is(err, ErrNoDevice) {
		t.Errorf("unknown: %v", err)
	}
	// Given up, the wait ends.
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AwaitDevice(gone, client, GitHub, "github.com", "app", d, sleep); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}
