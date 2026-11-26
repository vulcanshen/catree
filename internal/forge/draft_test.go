package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// A draft is made ready, and back: by GitHub's other door, where it says
// what went wrong inside an answer that went well, and by its title on
// GitLab.
func TestSetDraft(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var sent map[string]any
		json.Unmarshal(data, &sent)
		at := r.Method + " " + r.Header.Get("X-Host") + r.URL.EscapedPath()
		got = append(got, fmt.Sprint(at, " ", sent))
		switch {
		case at == "POST api.github.com/graphql" && strings.Contains(fmt.Sprint(sent["variables"]), "REFUSED"):
			w.Write([]byte(`{"data": null, "errors": [{"message": "Must have write access"}]}`))
		case at == "POST api.github.com/graphql", at == "POST hub.example.com/api/graphql":
			w.Write([]byte(`{"data": {}}`))
		case at == "PUT gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}
	last := func() string { return got[len(got)-1] }

	if err := SetDraft(ctx, client, hub, "", &PullDetail{ID: "PR_1"}, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(last(), "markPullRequestReadyForReview(input: {pullRequestId: $id})") || !strings.Contains(last(), "map[id:PR_1]") {
		t.Errorf("sent %q", last())
	}
	if err := SetDraft(ctx, client, hub, "", &PullDetail{ID: "PR_1"}, true); err != nil || !strings.Contains(last(), "convertPullRequestToDraft") {
		t.Errorf("sent %q, %v", last(), err)
	}
	if why, ok := Why(SetDraft(ctx, client, hub, "", &PullDetail{ID: "REFUSED"}, true)); !ok || why != "Must have write access" {
		t.Errorf("refused: %q", why)
	}
	// A GitHub of one's own has the door elsewhere.
	if err := SetDraft(ctx, client, Repo{GitHub, "hub.example.com", "ada", "engine"}, "", &PullDetail{ID: "PR_2"}, true); err != nil {
		t.Error(err)
	}

	d := &PullDetail{Pull: Pull{Number: 7, Title: "Draft: [WIP] Fix it"}}
	if err := SetDraft(ctx, client, lab, "", d, false); err != nil || !strings.HasSuffix(last(), "map[title:Fix it]") {
		t.Errorf("sent %q, %v", last(), err)
	}
	if err := SetDraft(ctx, client, lab, "", d, true); err != nil || !strings.HasSuffix(last(), "map[title:Draft: Fix it]") {
		t.Errorf("sent %q, %v", last(), err)
	}
}

// All the requests are read, a page after another; and the host tells
// whether who asks may merge.
func TestAllThePullsAndWhoMayMerge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Host") + r.URL.EscapedPath() {
		case "api.github.com/repos/ada/many/pulls":
			n := map[string]int{"1": 100, "2": 100, "3": 30}[r.URL.Query().Get("page")]
			var pulls []string
			for i := 0; i < n; i++ {
				pulls = append(pulls, `{"number": 1, "user": {}, "head": {}, "base": {}}`)
			}
			w.Write([]byte("[" + strings.Join(pulls, ",") + "]"))
		case "api.github.com/repos/ada/engine/pulls/12":
			w.Write([]byte(`{"number": 12, "node_id": "PR_12", "state": "open", "user": {"login": "grace", "avatar_url": "https://a/1"}, "head": {}, "base": {}}`))
		case "api.github.com/repos/ada/engine":
			w.Write([]byte(`{"permissions": {"pull": true, "push": false}}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			w.Write([]byte(`{"iid": 7, "state": "opened", "author": {"username": "ada", "avatar_url": "https://gitlab.com/a.png"}, "user": {"can_merge": false}}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/8":
			w.Write([]byte(`{"iid": 8, "state": "opened", "author": {"username": "ada"}, "user": {"can_merge": true}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}

	var parts []int // how many were there each time a further page was asked for
	sofar := func(pulls []Pull) { parts = append(parts, len(pulls)) }
	if got, err := Pulls(ctx, client, Repo{GitHub, "github.com", "ada", "many"}, "", sofar); err != nil || len(got) != 230 || !slices.Equal(parts, []int{100, 200}) {
		t.Log(parts)
		t.Errorf("%d requests, %v", len(got), err)
	}
	d, err := Detail(ctx, client, hub, "", 12)
	if err != nil || !d.Denied || d.ID != "PR_12" || d.Avatar != "https://a/1" {
		t.Errorf("%+v, %v", d, err)
	}
	d, err = Detail(ctx, client, lab, "", 7)
	if err != nil || !d.Denied || d.Avatar != "https://gitlab.com/a.png" {
		t.Errorf("%+v, %v", d, err)
	}
	if d, err = Detail(ctx, client, lab, "", 8); err != nil || d.Denied {
		t.Errorf("%+v, %v", d, err)
	}
}

// The picture of an account is asked where the host said it is, once.
func TestThePictureOfAnAccount(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("X-Host")+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		w.Write([]byte("picture"))
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	a := &Avatars{Dir: t.TempDir(), Client: &http.Client{Transport: elsewhere{to}}, Token: func(string) string { return "secret" }}
	ctx := context.Background()
	lab := Repo{GitLab, "git.example.com", "group", "engine"}
	for range 2 {
		if got, err := a.LookupAt(ctx, lab, "@Ada@git.example.com", "https://git.example.com/uploads/ada.png"); err != nil || string(got) != "picture" {
			t.Fatalf("%q, %v", got, err)
		}
	}
	// The host's own is asked as who is signed in; another's is not.
	if len(asked) != 1 || asked[0] != "git.example.com/uploads/ada.png Bearer secret" {
		t.Errorf("asked %q", asked)
	}
	a.LookupAt(ctx, Repo{GitHub, "github.com", "ada", "engine"}, "@grace@github.com", "https://avatars.githubusercontent.com/u/7?v=4")
	if want := "avatars.githubusercontent.com/u/7?s=96&v=4 "; asked[len(asked)-1] != want {
		t.Errorf("asked %q", asked[len(asked)-1])
	}
	// Gravatar's is another's than the host: not asked unless it may be.
	if _, err := a.LookupAt(ctx, lab, "@eve@git.example.com", "https://secure.gravatar.com/avatar/abc"); err != ErrNoAvatar || len(asked) != 2 {
		t.Errorf("%v, asked %q", err, asked)
	}
}

// The repositories of an account are read a page after another, on
// either kind of host, with the address git clones each from.
func TestTheRepositoriesOfAnAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Header.Get("X-Host") + r.URL.EscapedPath() + "?" + r.URL.RawQuery {
		case "api.github.com/user/repos?sort=pushed&per_page=100&page=1":
			var repos []string
			for range 100 {
				repos = append(repos, `{"full_name": "ada/engine", "clone_url": "https://github.com/ada/engine.git", "private": true, "description": "An engine"}`)
			}
			w.Write([]byte("[" + strings.Join(repos, ",") + "]"))
		case "api.github.com/user/repos?sort=pushed&per_page=100&page=2":
			w.Write([]byte(`[{"full_name": "ada/notes", "clone_url": "https://github.com/ada/notes.git"}]`))
		case "gitlab.example/api/v4/projects?membership=true&order_by=last_activity_at&per_page=100&page=1":
			w.Write([]byte(`[{"path_with_namespace": "group/sub/engine", "http_url_to_repo": "https://gitlab.example/group/sub/engine.git", "visibility": "internal"},
				{"path_with_namespace": "group/open", "http_url_to_repo": "u", "visibility": "public"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	var parts []int
	got, err := Repos(ctx, client, GitHub, "github.com", "secret", func(repos []Listed) { parts = append(parts, len(repos)) })
	if want := (Listed{"ada/engine", "https://github.com/ada/engine.git", "An engine", true}); err != nil || len(got) != 101 || got[0] != want || got[100].Private || !slices.Equal(parts, []int{100}) {
		t.Errorf("GitHub: %d, %+v, %v, %v", len(got), got[:min(1, len(got))], parts, err)
	}
	got, err = Repos(ctx, client, GitLab, "gitlab.example", "secret", nil)
	if want := (Listed{"group/sub/engine", "https://gitlab.example/group/sub/engine.git", "", true}); err != nil || len(got) != 2 || got[0] != want || got[1].Private {
		t.Errorf("GitLab: %+v, %v", got, err)
	}
	if _, err := Repos(ctx, client, GitHub, "github.com", "wrong", nil); !errors.Is(err, ErrRefused) {
		t.Errorf("a token refused: %v", err)
	}
}

// What was written on a request is read from the talk under it and from
// its reviews, the oldest first; and written, as a comment or a review.
func TestWhatIsWrittenOnARequest(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.EscapedPath()
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			sent = append(sent, at+" "+string(body))
			w.Write([]byte("{}"))
			return
		}
		switch at {
		case "api.github.com/user":
			w.Write([]byte(`{"login": "Ada"}`))
		case "api.github.com/repos/ada/engine/issues/12/comments":
			w.Write([]byte(`[{"body": "Second", "created_at": "2026-01-03T10:00:00Z", "user": {"login": "bob", "avatar_url": "https://a/2"}}]`))
		case "api.github.com/repos/ada/engine/pulls/12/reviews":
			w.Write([]byte(`[{"body": "First", "state": "CHANGES_REQUESTED", "submitted_at": "2026-01-02T10:00:00Z", "user": {"login": "ada"}},
				{"body": "", "state": "COMMENTED", "submitted_at": "2026-01-02T11:00:00Z", "user": {"login": "eve"}},
				{"id": 33, "body": "", "state": "APPROVED", "submitted_at": "2026-01-04T10:00:00Z", "user": {"login": "ada"}}]`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/notes":
			w.Write([]byte(`[{"body": "added 1 commit", "system": true, "author": {"username": "ada"}},
				{"body": "On a line", "type": "DiffNote", "author": {"username": "ada"}},
				{"body": "Looks right", "created_at": "2026-01-02T10:00:00Z", "author": {"username": "bob", "avatar_url": "https://gitlab.com/b.png"}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}

	got, err := Comments(ctx, client, hub, "", 12)
	if err != nil || len(got) != 3 || got[0].Body != "First" || got[0].State != ReviewChanges || got[1].Author != "bob" || got[1].Avatar != "https://a/2" || got[2].State != ReviewApproved {
		t.Errorf("GitHub: %+v, %v", got, err)
	}
	got, err = Comments(ctx, client, lab, "", 7)
	if err != nil || len(got) != 1 || got[0].Body != "Looks right" || got[0].Author != "bob" || got[0].When.IsZero() {
		t.Errorf("GitLab: %+v, %v", got, err)
	}

	for _, say := range []struct {
		repo       Repo
		what, body string
	}{{hub, SayComment, "Hi"}, {hub, SayApprove, ""}, {hub, SayChanges, "No"}, {lab, SayComment, "Hi"}, {lab, SayApprove, "Yes"}} {
		number := 12
		if say.repo.Kind == GitLab {
			number = 7
		}
		if err := Say(ctx, client, say.repo, "", number, say.what, say.body); err != nil {
			t.Error(say, err)
		}
	}
	if err := Say(ctx, client, lab, "", 7, SayChanges, "No"); err == nil {
		t.Error("GitLab was asked for changes")
	}
	// An approval is taken back: GitLab's by itself, GitHub's by the
	// number of the account's review that gave it.
	if err := Say(ctx, client, lab, "", 7, SayWithdraw, ""); err != nil {
		t.Error(err)
	}
	if err := Say(ctx, client, hub, "", 12, SayWithdraw, ""); err != nil {
		t.Error(err)
	}
	want := []string{
		`api.github.com/repos/ada/engine/issues/12/comments {"body":"Hi"}`,
		`api.github.com/repos/ada/engine/pulls/12/reviews {"body":"","event":"APPROVE"}`,
		`api.github.com/repos/ada/engine/pulls/12/reviews {"body":"No","event":"REQUEST_CHANGES"}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/notes {"body":"Hi"}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/approve {}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/notes {"body":"Yes"}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/unapprove {}`,
		`api.github.com/repos/ada/engine/pulls/12/reviews/33/dismissals {"event":"DISMISS","message":"Approval withdrawn."}`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent:\n%s", strings.Join(sent, "\n"))
	}
}

// What was written on the lines of a request is read with the line each
// is on, and written: at a place, or in answer.
func TestWhatIsWrittenOnTheLines(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.EscapedPath()
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			sent = append(sent, at+" "+string(body))
			w.Write([]byte("{}"))
			return
		}
		switch at {
		case "api.github.com/repos/ada/engine/pulls/12/comments":
			w.Write([]byte(`[{"id": 5, "path": "a.go", "line": 3, "side": "RIGHT", "body": "Why?", "created_at": "2026-01-02T10:00:00Z", "user": {"login": "bob"}},
				{"id": 6, "in_reply_to_id": 5, "path": "a.go", "line": 3, "side": "RIGHT", "body": "Because.", "created_at": "2026-01-02T11:00:00Z", "user": {"login": "ada"}},
				{"id": 7, "path": "b.go", "line": 9, "side": "LEFT", "body": "Gone?", "created_at": "2026-01-02T09:00:00Z", "user": {"login": "eve"}}]`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions":
			w.Write([]byte(`[{"id": "abc", "notes": [{"body": "Why?", "author": {"username": "bob"}, "position": {"new_path": "a.go", "old_path": "a.go", "new_line": 3}},
					{"body": "Because.", "author": {"username": "ada"}}]},
				{"id": "def", "notes": [{"body": "Under the request", "author": {"username": "bob"}}]},
				{"id": "ghi", "notes": [{"body": "Gone?", "author": {"username": "eve"}, "position": {"new_path": "b.go", "old_path": "was.go", "old_line": 9}}]}]`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			w.Write([]byte(`{"iid": 7, "diff_refs": {"base_sha": "b", "start_sha": "s", "head_sha": "h"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}

	got, err := LineComments(ctx, client, hub, "", 12)
	if err != nil || len(got) != 3 || got[0].Path != "b.go" || !got[0].Old || got[0].Line != 9 || got[1].Thread != "5" || got[2].Thread != "5" || got[2].Author != "ada" {
		t.Errorf("GitHub: %+v, %v", got, err)
	}
	got, err = LineComments(ctx, client, lab, "", 7)
	if err != nil || len(got) != 3 || got[0].Thread != "abc" || got[1].Line != 3 || got[1].Body != "Because." || got[2].Path != "was.go" || !got[2].Old || got[2].Line != 9 {
		t.Errorf("GitLab: %+v, %v", got, err)
	}

	pull, mr := &PullDetail{Pull: Pull{Number: 12}, Head: "cafe"}, &PullDetail{Pull: Pull{Number: 7}}
	for _, say := range []struct {
		repo   Repo
		d      *PullDetail
		at     Place
		thread string
	}{{hub, pull, Place{Path: "a.go", Line: 3, OldLine: 2}, ""}, {hub, pull, Place{Path: "a.go", OldLine: 9}, ""}, {hub, pull, Place{}, "5"},
		{lab, mr, Place{Path: "a.go", Line: 3, OldLine: 2}, ""}, {lab, mr, Place{Path: "b.go", OldPath: "was.go", Line: 4}, ""}, {lab, mr, Place{}, "abc"}} {
		if err := SayOnLine(ctx, client, say.repo, "", say.d, say.at, say.thread, "Hi"); err != nil {
			t.Error(say, err)
		}
	}
	want := []string{
		`api.github.com/repos/ada/engine/pulls/12/comments {"body":"Hi","commit_id":"cafe","line":3,"path":"a.go","side":"RIGHT"}`,
		`api.github.com/repos/ada/engine/pulls/12/comments {"body":"Hi","commit_id":"cafe","line":9,"path":"a.go","side":"LEFT"}`,
		`api.github.com/repos/ada/engine/pulls/12/comments/5/replies {"body":"Hi"}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions {"body":"Hi","position":{"base_sha":"b","head_sha":"h","new_line":3,"new_path":"a.go","old_line":2,"old_path":"a.go","position_type":"text","start_sha":"s"}}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions {"body":"Hi","position":{"base_sha":"b","head_sha":"h","new_line":4,"new_path":"b.go","old_path":"was.go","position_type":"text","start_sha":"s"}}`,
		`gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions/abc/notes {"body":"Hi"}`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent:\n%s", strings.Join(sent, "\n"))
	}
}
