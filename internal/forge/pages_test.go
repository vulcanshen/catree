package forge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// What is written on a request is read to the last of it, a page of a
// hundred after another: what GitLab notes by itself fills the first
// before what anybody wrote.
func TestWhatIsWrittenPastTheFirstPage(t *testing.T) {
	// A hundred of one, then one of another on the page after.
	paged := func(r *http.Request, first, last string) string {
		if r.URL.Query().Get("page") == "2" {
			return "[" + last + "]"
		}
		return "[" + strings.TrimSuffix(strings.Repeat(first+",", 100), ",") + "]"
	}
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.EscapedPath()
		body, _ := io.ReadAll(r.Body)
		if r.Method == http.MethodPut {
			sent = append(sent, at)
		}
		switch at {
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/notes":
			io.WriteString(w, paged(r, `{"body": "added 1 commit", "system": true}`, `{"body": "The last word", "author": {"username": "bob"}}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions":
			io.WriteString(w, paged(r, `{"id": "s", "notes": [{"body": "added 1 commit", "system": true}]}`,
				`{"id": "abc", "notes": [{"body": "Why?", "author": {"username": "bob"}, "position": {"new_path": "a.go", "new_line": 3}}]}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			io.WriteString(w, `{"iid": 7}`)
		case "api.github.com/user":
			io.WriteString(w, `{"login": "ada"}`)
		case "api.github.com/repos/ada/engine/pulls/12":
			io.WriteString(w, `{"number": 12}`)
		case "api.github.com/repos/ada/engine/issues/12/comments":
			io.WriteString(w, paged(r, `{"body": "Again", "user": {"login": "bob"}}`, `{"body": "The last word", "created_at": "2026-01-03T10:00:00Z", "user": {"login": "bob"}}`))
		case "api.github.com/repos/ada/engine/pulls/12/reviews":
			io.WriteString(w, paged(r, `{"id": 1, "body": "", "state": "COMMENTED", "user": {"login": "eve"}}`,
				`{"id": 33, "body": "", "state": "APPROVED", "submitted_at": "2026-01-04T10:00:00Z", "user": {"login": "ada"}}`))
		case "api.github.com/repos/ada/engine/pulls/12/comments":
			io.WriteString(w, paged(r, `{"id": 5, "path": "a.go", "line": 3, "body": "Why?", "user": {"login": "bob"}}`,
				`{"id": 101, "path": "b.go", "line": 9, "body": "And here?", "created_at": "2026-01-03T10:00:00Z", "user": {"login": "eve"}}`))
		case "api.github.com/graphql":
			switch {
			case strings.Contains(string(body), "mutation"):
				sent = append(sent, at+" "+string(body))
				io.WriteString(w, `{"data": {}}`)
			case strings.Contains(string(body), `"after":"c1"`):
				io.WriteString(w, `{"data": {"repository": {"pullRequest": {"reviewThreads": {"pageInfo": {"hasNextPage": false, "endCursor": "c2"}, "nodes": [
					{"id": "T101", "isResolved": true, "comments": {"nodes": [{"databaseId": 101}]}}]}}}}}`)
			default:
				io.WriteString(w, `{"data": {"repository": {"pullRequest": {"reviewThreads": {"pageInfo": {"hasNextPage": true, "endCursor": "c1"}, "nodes": [
					{"id": "T5", "isResolved": false, "comments": {"nodes": [{"databaseId": 5}]}}]}}}}}`)
			}
		case "api.github.com/repos/ada/engine/pulls/12/reviews/33/dismissals":
			io.WriteString(w, "{}")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}

	if got, err := Comments(ctx, client, lab, "", 7); err != nil || len(got) != 1 || got[0].Body != "The last word" {
		t.Errorf("GitLab, under the request: %+v, %v", got, err)
	}
	if got, err := LineComments(ctx, client, lab, "", 7); err != nil || len(got) != 1 || got[0].Thread != "abc" {
		t.Errorf("GitLab, on the lines: %+v, %v", got, err)
	}
	got, err := Comments(ctx, client, hub, "", 12)
	if err != nil || len(got) != 102 || got[100].Body != "The last word" || got[101].State != ReviewApproved {
		t.Errorf("GitHub, under the request: %d, %v", len(got), err)
	}
	lines, err := LineComments(ctx, client, hub, "", 12)
	if err != nil || len(lines) != 101 || lines[100].Thread != "101" || !lines[100].Resolved || lines[0].Resolved {
		t.Errorf("GitHub, on the lines: %d, %v", len(lines), err)
	}
	d, err := Detail(ctx, client, hub, "", 12)
	if err != nil || fmt.Sprint(d.Reviews) != "[{ada approved}]" {
		t.Errorf("GitHub, who approved: %+v, %v", d, err)
	}
	if err := Say(ctx, client, hub, "", 12, SayWithdraw, ""); err != nil {
		t.Error(err)
	}
	if err := Resolve(ctx, client, hub, "", 12, "101", true); err != nil {
		t.Error(err)
	}
	if len(sent) != 2 || sent[0] != "api.github.com/repos/ada/engine/pulls/12/reviews/33/dismissals" || !strings.Contains(sent[1], `"thread":"T101"`) {
		t.Errorf("sent %q", sent)
	}
}

// A host that gives fewer at a time than it was asked for says whether
// more follow: it is believed, not the number it gave. GitLab says it in
// X-Next-Page, GitHub in Link.
func TestAHostThatGivesFewerAtATimeIsReadToItsEnd(t *testing.T) {
	const each, all = 2, 5
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		from, to := (page-1)*each, min(page*each, all)
		lab := strings.Contains(r.URL.Path, "/api/v4/")
		switch {
		case lab && to < all:
			w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
		case lab:
			w.Header().Set("X-Next-Page", "")
		case to < all:
			w.Header().Set("Link", fmt.Sprintf(`<https://api.github.com/x?page=%d>; rel="next", <https://api.github.com/x?page=3>; rel="last"`, page+1))
		case page > 1:
			w.Header().Set("Link", `<https://api.github.com/x?page=1>; rel="first"`)
		}
		var out []string
		for i := from; i < to; i++ {
			switch {
			case strings.HasSuffix(r.URL.Path, "/merge_requests"):
				out = append(out, fmt.Sprintf(`{"iid": %d, "title": "t"}`, i+1))
			case strings.HasSuffix(r.URL.Path, "/pulls"):
				out = append(out, fmt.Sprintf(`{"number": %d, "title": "t"}`, i+1))
			case strings.HasSuffix(r.URL.Path, "/projects"):
				out = append(out, fmt.Sprintf(`{"path_with_namespace": "g/p%d"}`, i))
			default:
				out = append(out, fmt.Sprintf(`{"id": %d, "body": "b", "user": {"login": "ada"}}`, i+1))
			}
		}
		w.Write([]byte("[" + strings.Join(out, ",") + "]"))
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	for _, repo := range []Repo{{GitLab, "gitlab.example", "group", "engine"}, {GitHub, "github.com", "ada", "engine"}} {
		pulls, err := Pulls(ctx, client, repo, "", nil)
		if err != nil || len(pulls) != all {
			t.Errorf("%s: %d requests, %v", repo.Kind, len(pulls), err)
		}
		if _, more, err := Past(ctx, client, repo, "", Merged, 1); err != nil || !more {
			t.Errorf("%s: after the first page of those merged, more is %v, %v", repo.Kind, more, err)
		}
		if _, more, err := Past(ctx, client, repo, "", Merged, 3); err != nil || more {
			t.Errorf("%s: after the last page of those merged, more is %v, %v", repo.Kind, more, err)
		}
	}
	repos, err := Repos(ctx, client, GitLab, "gitlab.example", "k", nil)
	if err != nil || len(repos) != all {
		t.Errorf("%d repositories, %v", len(repos), err)
	}
	var talk []struct{ ID int }
	if err := every(ctx, client, "https://api.github.com/repos/ada/engine/issues/1/comments?per_page=100", "", &talk); err != nil || len(talk) != all {
		t.Errorf("%d comments, %v", len(talk), err)
	}
}
