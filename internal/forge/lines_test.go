package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// Several lines of what was, the last of which the request leaves as it
// is, are told to GitHub as lines of what was: the last has a line of
// what the request brings too, and the others were lost for it.
func TestSeveralLinesOfWhatWasThatEndOnOneLeftAsItIs(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, string(body))
		io.WriteString(w, "{}")
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	hub, pull := Repo{GitHub, "github.com", "ada", "engine"}, &PullDetail{Pull: Pull{Number: 12}, Head: "cafe"}
	at := Place{Path: "a.go", OldLine: 20, OldFrom: 15, Line: 22}

	if err := SayOnLine(ctx, client, hub, "", pull, at, "", "Hi"); err != nil {
		t.Error(err)
	}
	// One line of what was that is left as it is goes by the line it is
	// now, as before.
	if err := SendReview(ctx, client, hub, "", pull, []Draft{{At: at, Body: "One"}, {At: Place{Path: "a.go", OldLine: 20, Line: 22}, Body: "Two"}}); err != nil {
		t.Error(err)
	}
	want := []string{
		`{"body":"Hi","commit_id":"cafe","line":20,"path":"a.go","side":"LEFT","start_line":15,"start_side":"LEFT"}`,
		`{"comments":[{"body":"One","line":20,"path":"a.go","side":"LEFT","start_line":15,"start_side":"LEFT"},{"body":"Two","line":22,"path":"a.go","side":"RIGHT"}],"commit_id":"cafe","event":"COMMENT"}`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent:\n%s", strings.Join(sent, "\n"))
	}
}

// GitLab is sent what was kept one after the other: when it refuses one,
// how many it took before is told with why, as they are sent no more.
func TestHowManyGitLabTookBeforeItRefusedOne(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"iid": 7, "diff_refs": {"base_sha": "b", "start_sha": "s", "head_sha": "h"}}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"new_line":99`) {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"message": "400 Bad request - Note line_code can't be blank"}`)
			return
		}
		sent = append(sent, string(body))
		io.WriteString(w, "{}")
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	lab, mr := Repo{GitLab, "gitlab.com", "group", "engine"}, &PullDetail{Pull: Pull{Number: 7}}
	kept := []Draft{{At: Place{Path: "a.go", Line: 3}, Body: "One"}, {At: Place{Path: "a.go", Line: 99}, Body: "Two"}, {At: Place{Path: "a.go", Line: 5}, Body: "Three"}}

	err := SendReview(ctx, client, lab, "", mr, kept)
	var some *ErrSentSome
	if !errors.As(err, &some) || some.Sent != 1 || len(sent) != 1 {
		t.Fatalf("%v, sent %q", err, sent)
	}
	if why, ok := Why(err); !ok || why != "400 Bad request - Note line_code can't be blank" {
		t.Errorf("why: %q, %v", why, err)
	}
	// Refused from the first, none was taken: as any other refusal.
	if err := SendReview(ctx, client, lab, "", mr, kept[1:]); errors.As(err, &some) || err == nil {
		t.Errorf("none taken: %v", err)
	}
}
