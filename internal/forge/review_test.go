package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTheDetailOfARequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Host") + r.URL.EscapedPath() {
		case "api.github.com/repos/ada/engine/pulls/12":
			w.Write([]byte(`{"number": 12, "title": "Parse it all", "body": "Because.", "html_url": "https://github.com/ada/engine/pull/12",
				"state": "open", "mergeable": true, "mergeable_state": "clean", "created_at": "2026-01-02T03:04:05Z",
				"user": {"login": "grace"}, "head": {"ref": "feature", "sha": "abc", "repo": {"full_name": "ada/engine"}}, "base": {"ref": "main"}}`))
		case "api.github.com/repos/ada/engine/pulls/12/reviews":
			w.Write([]byte(`[{"state": "CHANGES_REQUESTED", "user": {"login": "ada"}}, {"state": "COMMENTED", "user": {"login": "eve"}},
				{"state": "APPROVED", "user": {"login": "bob"}}, {"state": "COMMENTED", "user": {"login": "ada"}},
				{"state": "APPROVED", "user": {"login": "ada"}}, {"state": "DISMISSED", "user": {"login": "bob"}}]`))
		case "api.github.com/repos/ada/engine/commits/abc/check-runs":
			w.Write([]byte(`{"check_runs": [{"name": "test", "status": "completed", "conclusion": "success", "html_url": "u1"},
				{"name": "lint", "status": "completed", "conclusion": "failure", "html_url": "u2"},
				{"name": "build", "status": "in_progress", "html_url": "u3"}, {"name": "docs", "status": "completed", "conclusion": "skipped"}]}`))
		case "api.github.com/repos/ada/engine/commits/abc/status":
			w.Write([]byte(`{"statuses": [{"context": "deploy", "state": "pending", "target_url": "u4"}]}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			w.Write([]byte(`{"iid": 7, "title": "Fix it", "description": "Why.", "web_url": "w", "state": "opened", "sha": "def",
				"source_branch": "hotfix", "target_branch": "main", "source_project_id": 3, "target_project_id": 3,
				"detailed_merge_status": "not_approved", "author": {"username": "ada"}, "head_pipeline": {"id": 99}}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/approvals":
			w.Write([]byte(`{"approved_by": [{"user": {"username": "grace"}}]}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/pipelines/99/jobs":
			w.Write([]byte(`[{"name": "rspec", "status": "success", "web_url": "j1"}, {"name": "deploy", "status": "manual", "web_url": "j2"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()

	d, err := Detail(ctx, client, Repo{GitHub, "github.com", "ada", "engine"}, "", 12)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Parse it all" || d.Body != "Because." || d.State != "open" || d.Head != "abc" || d.Merge != MergeReady || d.Fork || d.Created.Year() != 2026 {
		t.Errorf("%+v", d)
	}
	// Each said last: ada approved after asking for changes, and what bob
	// said was dismissed.
	if want := []Review{{"ada", ReviewApproved}}; !reflect.DeepEqual(d.Reviews, want) {
		t.Errorf("reviews %+v", d.Reviews)
	}
	want := []Check{{"test", CheckPassed, "u1"}, {"lint", CheckFailed, "u2"}, {"build", CheckRunning, "u3"}, {"docs", CheckSkipped, ""}, {"deploy", CheckRunning, "u4"}}
	if !reflect.DeepEqual(d.Checks, want) {
		t.Errorf("checks %+v", d.Checks)
	}

	d, err = Detail(ctx, client, Repo{GitLab, "gitlab.com", "group", "engine"}, "", 7)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Fix it" || d.Body != "Why." || d.State != "open" || d.Head != "def" || d.Merge != MergeBlocked || d.Branch != "hotfix" {
		t.Errorf("%+v", d)
	}
	if !reflect.DeepEqual(d.Reviews, []Review{{"grace", ReviewApproved}}) ||
		!reflect.DeepEqual(d.Checks, []Check{{"rspec", CheckPassed, "j1"}, {"deploy", CheckSkipped, "j2"}}) {
		t.Errorf("reviews %+v, checks %+v", d.Reviews, d.Checks)
	}
	if _, err := Detail(ctx, client, Repo{GitHub, "github.com", "ada", "engine"}, "", 404); err == nil {
		t.Error("a request that is not there was read")
	}
}

func TestOpenAndMergeARequest(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var sent map[string]any
		json.Unmarshal(body, &sent)
		got = append(got, fmt.Sprint(r.Method, " ", r.Header.Get("X-Host"), r.URL.EscapedPath(), " ", sent))
		switch r.Method + " " + r.Header.Get("X-Host") + r.URL.EscapedPath() {
		case "POST api.github.com/repos/ada/engine/pulls":
			if sent["head"] == "taken" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				w.Write([]byte(`{"message": "Validation Failed", "errors": [{"message": "A pull request already exists for ada:taken."}]}`))
				return
			}
			w.Write([]byte(`{"number": 13, "html_url": "https://github.com/ada/engine/pull/13", "user": {"login": "ada"}}`))
		case "PUT api.github.com/repos/ada/engine/pulls/13/merge":
			w.Write([]byte(`{"merged": true}`))
		case "PUT api.github.com/repos/ada/engine/pulls/14/merge":
			w.WriteHeader(http.StatusMethodNotAllowed)
			w.Write([]byte(`{"message": "Pull Request is not mergeable"}`))
		case "POST gitlab.com/api/v4/projects/group%2Fengine/merge_requests":
			w.Write([]byte(`{"iid": 8, "web_url": "w8", "author": {"username": "grace"}}`))
		case "PUT gitlab.com/api/v4/projects/group%2Fengine/merge_requests/8/merge":
			w.Write([]byte(`{}`))
		case "PUT gitlab.com/api/v4/projects/group%2Fengine/merge_requests/9/merge":
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message": ["Branch cannot be merged", "Pipeline must succeed"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, lab := Repo{GitHub, "github.com", "ada", "engine"}, Repo{GitLab, "gitlab.com", "group", "engine"}

	p, err := Open(ctx, client, hub, "", NewPull{Title: "Parse", Body: "Why", Branch: "feature", Base: "main", Draft: true})
	if err != nil || p.Number != 13 || p.URL != "https://github.com/ada/engine/pull/13" || p.Author != "ada" || !p.Draft {
		t.Errorf("%+v, %v", p, err)
	}
	if want := "POST api.github.com/repos/ada/engine/pulls map[base:main body:Why draft:true head:feature title:Parse]"; got[0] != want {
		t.Errorf("sent %q", got[0])
	}
	// What the host refuses, it says why, in words to show.
	_, err = Open(ctx, client, hub, "", NewPull{Title: "Again", Branch: "taken", Base: "main"})
	if why, ok := Why(err); !ok || why != "Validation Failed: A pull request already exists for ada:taken." {
		t.Errorf("refused: %v", err)
	}
	if err := Merge(ctx, client, hub, "", 13, BySquash); err != nil {
		t.Error(err)
	}
	if want := "PUT api.github.com/repos/ada/engine/pulls/13/merge map[merge_method:squash]"; got[len(got)-1] != want {
		t.Errorf("sent %q", got[len(got)-1])
	}
	if why, ok := Why(Merge(ctx, client, hub, "", 14, ByMerge)); !ok || why != "Pull Request is not mergeable" {
		t.Errorf("refused: %q", why)
	}

	// GitLab marks a draft by its title.
	p, err = Open(ctx, client, lab, "", NewPull{Title: "Fix", Branch: "hotfix", Base: "main", Draft: true})
	if err != nil || p.Number != 8 || p.Title != "Fix" || p.Author != "grace" {
		t.Errorf("%+v, %v", p, err)
	}
	if want := "POST gitlab.com/api/v4/projects/group%2Fengine/merge_requests map[description: source_branch:hotfix target_branch:main title:Draft: Fix]"; got[len(got)-1] != want {
		t.Errorf("sent %q", got[len(got)-1])
	}
	if err := Merge(ctx, client, lab, "", 8, BySquash); err != nil {
		t.Error(err)
	}
	if why, ok := Why(Merge(ctx, client, lab, "", 9, ByMerge)); !ok || why != "Branch cannot be merged; Pipeline must succeed" {
		t.Errorf("refused: %q", why)
	}
	if hub.PullRef(12) != "refs/pull/12/head" || lab.PullRef(7) != "refs/merge-requests/7/head" {
		t.Error(hub.PullRef(12), lab.PullRef(7))
	}
}

// Where GitLab squashes a request as it is merged, by what the project
// requires or what the request is set to, it is told to: told not to, or
// told nothing, it refuses one of a project that requires it, as "Branch
// cannot be merged" (GitLab 19.6).
func TestMergingWhereGitLabSquashes(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/merge_requests/8"):
			io.WriteString(w, `{"iid": 8, "squash_on_merge": true}`)
		case r.Method == http.MethodGet:
			io.WriteString(w, `{"iid": 9, "squash_on_merge": false}`)
		default:
			sent = append(sent, r.URL.Path[strings.LastIndex(r.URL.Path, "merge_requests"):]+" "+string(body))
			io.WriteString(w, "{}")
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	lab := Repo{GitLab, "gitlab.com", "group", "engine"}
	for _, n := range []int{8, 9} {
		if err := Merge(context.Background(), client, lab, "", n, ByMerge); err != nil {
			t.Error(err)
		}
	}
	want := []string{`merge_requests/8/merge {"squash":true}`, `merge_requests/9/merge {"squash":false}`}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %q", sent)
	}
}

// Why a host refuses, it says in more shapes than one: each is read, to
// the words that tell what was wrong.
func TestWhyAHostRefusedInTheShapesItSays(t *testing.T) {
	answer := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	for said, want := range map[string]string{
		`{"message": "Unprocessable Entity", "errors": ["Line must be part of the diff", "Path is missing"]}`:                  "Unprocessable Entity: Line must be part of the diff: Path is missing",
		`{"message": "Validation Failed", "errors": [{"resource": "PullRequest", "field": "base", "code": "invalid"}]}`:        "Validation Failed: base invalid",
		`{"message": "Validation Failed", "errors": [{"resource": "PullRequest", "code": "custom", "message": "No commits"}]}`: "Validation Failed: No commits",
		`{"message": {"title": ["can't be blank", "is too short"], "base": ["Another open merge request already exists"]}}`:    "base: Another open merge request already exists; title: can't be blank; is too short",
		`{"message": ["Branch cannot be merged", "Pipeline must succeed"]}`:                                                    "Branch cannot be merged; Pipeline must succeed",
		`{"error": "insufficient_scope"}`: "insufficient_scope",
		`<html>`:                          "422 Unprocessable Entity",
	} {
		answer = said
		err := call(context.Background(), client, http.MethodPost, "https://example.org/", "", struct{}{}, nil)
		if why, ok := Why(err); !ok || why != want {
			t.Errorf("%s:\n   %q\nwant %q", said, why, want)
		}
	}
}

// GitLab, just after a push, says for a moment that a request conflicts
// while it also says that it has no conflict and can be merged: it is
// working it out again, and is not believed.
func TestGitLabWorkingOutAgainWhetherItConflicts(t *testing.T) {
	answer := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/merge_requests/7") {
			w.Write([]byte(`{"iid": 7, "state": "opened", "sha": "def", ` + answer + `}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	for _, c := range []struct {
		answer string
		want   string
	}{
		{`"detailed_merge_status": "conflict", "merge_status": "can_be_merged", "has_conflicts": false`, MergeUnknown},
		{`"detailed_merge_status": "conflict", "merge_status": "cannot_be_merged", "has_conflicts": true`, MergeConflict},
		{`"detailed_merge_status": "conflict", "merge_status": "cannot_be_merged", "has_conflicts": false`, MergeConflict},
		{`"detailed_merge_status": "conflict", "has_conflicts": false`, MergeConflict},
		{`"detailed_merge_status": "mergeable", "merge_status": "can_be_merged", "has_conflicts": false`, MergeReady},
	} {
		answer = c.answer
		d, err := Detail(context.Background(), client, Repo{GitLab, "gitlab.com", "group", "engine"}, "", 7)
		if err != nil {
			t.Fatal(err)
		}
		if d.Merge != c.want {
			t.Errorf("%s: %v, want %v", c.answer, d.Merge, c.want)
		}
	}
}
