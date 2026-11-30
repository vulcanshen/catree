package forge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// What somebody suggests of the lines of a request is read with what
// they wrote, and made so: by GitLab when asked, and on GitHub by giving
// it the file with the lines changed.
func TestWhatIsSuggested(t *testing.T) {
	var sent []string
	movedEvery = time.Millisecond
	asked := 0 // of the request of GitLab, whether it has the commit yet
	file := "one\r\ntwo\r\nthree\r\nfour\r\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Header.Get("X-Host") + r.URL.EscapedPath()
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			var put struct{ Content, Message, SHA, Branch string }
			if json.Unmarshal(body, &put) == nil && put.Content != "" {
				text, _ := base64.StdEncoding.DecodeString(put.Content)
				body = []byte(put.Message + "|" + put.SHA + "|" + put.Branch + "|" + string(text))
			}
			sent = append(sent, at+" "+string(body))
			w.Write([]byte("{}"))
			return
		}
		switch at {
		case "api.github.com/graphql":
			w.Write([]byte(`{"data": {}}`))
		case "api.github.com/repos/ada/engine/pulls/12/comments":
			w.Write([]byte("[" +
				`{"id": 5, "path": "a b/c.go", "line": 3, "start_line": 2, "side": "RIGHT", "body": "Rather:\r\n` + "```suggestion\\r\\n2\\r\\n  3\\r\\n```\\r\\nor\\r\\n````suggestion\\r\\n```\\r\\n````" + `", "user": {"login": "bob"}},` +
				`{"id": 6, "path": "a b/c.go", "line": 4, "side": "RIGHT", "body": "` + "```suggestion\\n```" + `", "user": {"login": "bob"}},` +
				`{"id": 7, "path": "a b/c.go", "line": null, "original_line": 1, "side": "RIGHT", "body": "` + "```suggestion\\nx\\n```" + `", "user": {"login": "bob"}},` +
				`{"id": 8, "path": "a b/c.go", "line": 1, "side": "RIGHT", "body": "` + "```go\\nx\\n```" + `", "user": {"login": "bob"}}]`))
		case "api.github.com/repos/grace/engine/contents/a%20b/c.go":
			if r.URL.Query().Get("ref") != "cafe" {
				http.NotFound(w, r)
				return
			}
			// As GitHub sends it: in lines of its own.
			in := base64.StdEncoding.EncodeToString([]byte(file))
			json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "sha": "blob", "content": in[:8] + "\n" + in[8:] + "\n"})
		case "api.github.com/users/bob":
			w.Write([]byte(`{"id": 42, "login": "Bob"}`))
		case "api.github.com/repos/grace/engine/contents/big.bin":
			w.Write([]byte(`{"encoding": "none", "content": "", "sha": "big"}`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/discussions":
			w.Write([]byte(`[{"id": "abc", "notes": [{"body": "Rather", "author": {"username": "bob"}, "position": {"new_path": "a.go", "old_path": "a.go", "new_line": 3},
				"suggestions": [{"id": 41, "from_line": 2, "to_line": 3, "appliable": true, "applied": false, "from_content": "x\n", "to_content": "2\n  3\n"},
					{"id": 42, "from_line": 3, "to_line": 3, "appliable": false, "applied": true, "to_content": ""}]}]}]`))
		case "gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7":
			// It has the commit made the third time it is asked.
			if asked++; asked < 4 {
				w.Write([]byte(`{"iid": 7, "sha": "was"}`))
			} else {
				w.Write([]byte(`{"iid": 7, "sha": "now"}`))
			}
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
	if err != nil || len(got) != 4 {
		t.Fatalf("GitHub: %+v, %v", got, err)
	}
	// Two in what one wrote, the second between longer fences; one that
	// takes its line away; one on a line that has changed; and code that
	// suggests nothing.
	want := [][]Suggestion{
		{{From: 2, To: 3, Lines: []string{"2", "  3"}, Able: true}, {From: 2, To: 3, Lines: []string{"```"}, Able: true}},
		{{From: 4, To: 4, Able: true}},
		{{From: 1, To: 1, Lines: []string{"x"}}},
		nil,
	}
	for i, c := range got {
		if !slices.EqualFunc(c.Suggestions, want[i], func(a, b Suggestion) bool {
			return a.ID == b.ID && a.From == b.From && a.To == b.To && a.Able == b.Able && a.Applied == b.Applied && slices.Equal(a.Lines, b.Lines)
		}) {
			t.Errorf("GitHub, of %q: %+v", c.Body, c.Suggestions)
		}
	}
	// The branch is of a fork: the file is changed there, its lines ended
	// as they were.
	pull := &PullDetail{Pull: Pull{Number: 12, Branch: "feature"}, Head: "cafe", Source: "grace/engine"}
	if err := Apply(ctx, client, hub, "", pull, "a b/c.go", got[0].Suggestions[0], "bob"); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, client, hub, "", pull, "a b/c.go", got[1].Suggestions[0], "nobody"); err != nil {
		t.Fatal(err)
	}
	for _, no := range []struct {
		d    *PullDetail
		path string
		s    Suggestion
	}{{pull, "a b/c.go", Suggestion{From: 5, To: 9}}, {pull, "big.bin", Suggestion{From: 1, To: 1}}, {pull, "gone.go", Suggestion{From: 1, To: 1}},
		{&PullDetail{Head: "cafe"}, "a b/c.go", Suggestion{From: 1, To: 1}}} {
		if err := Apply(ctx, client, hub, "", no.d, no.path, no.s, ""); err == nil {
			t.Errorf("applied %+v to %s of %+v", no.s, no.path, no.d)
		}
	}

	got, err = LineComments(ctx, client, lab, "", 7)
	if err != nil || len(got) != 1 || len(got[0].Suggestions) != 2 {
		t.Fatalf("GitLab: %+v, %v", got, err)
	}
	one, two := got[0].Suggestions[0], got[0].Suggestions[1]
	if one.ID != "41" || one.From != 2 || one.To != 3 || !one.Able || one.Applied || !slices.Equal(one.Lines, []string{"2", "  3"}) {
		t.Errorf("GitLab: %+v", one)
	}
	if two.ID != "42" || two.Able || !two.Applied || two.Lines != nil {
		t.Errorf("GitLab, applied: %+v", two)
	}
	asked = 0
	if err := Apply(ctx, client, lab, "", &PullDetail{Pull: Pull{Number: 7}, Head: "was"}, "a.go", one, "bob"); err != nil {
		t.Fatal(err)
	}
	if asked != 4 {
		t.Errorf("GitLab was asked %d times whether the request has the commit", asked)
	}
	sends := []string{
		"api.github.com/repos/grace/engine/contents/a%20b/c.go Apply suggestion from code review\n\nCo-authored-by: Bob <42+Bob@users.noreply.github.com>|blob|feature|one\r\n2\r\n  3\r\nfour\r\n",
		"api.github.com/repos/grace/engine/contents/a%20b/c.go Apply suggestion from code review|blob|feature|one\r\ntwo\r\nthree\r\n",
		"gitlab.com/api/v4/suggestions/41/apply {}",
	}
	if !slices.Equal(sent, sends) {
		t.Errorf("sent:\n%s", strings.Join(sent, "\n---\n"))
	}
}
