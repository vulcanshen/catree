package forge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
