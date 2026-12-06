package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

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
	kept := []Draft{{Place{Path: "a.go", Line: 3}, "One"}, {Place{Path: "a.go", Line: 99}, "Two"}, {Place{Path: "a.go", Line: 5}, "Three"}}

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
