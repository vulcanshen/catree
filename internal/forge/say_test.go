package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

// GitLab answers an approval given already as it does a token it does
// not take. What was written with it is sent all the same, as it may not
// have been the first time; and a token it does not take is said to be
// that.
func TestApproveOnGitLabWhatIsApprovedAlready(t *testing.T) {
	approved, stale := `[{"user": {"username": "Ada"}}]`, false
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := r.Method + " " + r.Header.Get("X-Host") + r.URL.EscapedPath()
		body, _ := io.ReadAll(r.Body)
		switch {
		case stale, at == "POST gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/approve":
			w.WriteHeader(http.StatusUnauthorized)
		case at == "GET gitlab.com/api/v4/user":
			io.WriteString(w, `{"username": "ada"}`)
		case at == "GET gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/approvals":
			io.WriteString(w, `{"approved_by": `+approved+`}`)
		case at == "POST gitlab.com/api/v4/projects/group%2Fengine/merge_requests/7/notes":
			sent = append(sent, string(body))
			io.WriteString(w, "{}")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	ctx := context.Background()
	lab := Repo{GitLab, "gitlab.com", "group", "engine"}

	if err := Say(ctx, client, lab, "t", 7, SayApprove, "Looks right"); err != nil {
		t.Errorf("approved already, with something written: %v", err)
	}
	if want := []string{`{"body":"Looks right"}`}; !slices.Equal(sent, want) {
		t.Errorf("sent %q", sent)
	}
	if _, refused := Why(Say(ctx, client, lab, "t", 7, SayApprove, "")); !refused {
		t.Error("approved already, with nothing written: not said")
	}
	// Not the account's to give: its own request.
	approved = `[{"user": {"username": "bob"}}]`
	if _, refused := Why(Say(ctx, client, lab, "t", 7, SayApprove, "Mine")); !refused || len(sent) != 1 {
		t.Errorf("not this account's to give: sent %q", sent)
	}
	stale = true
	if err := Say(ctx, client, lab, "t", 7, SayApprove, "Looks right"); !errors.Is(err, ErrRefused) || len(sent) != 1 {
		t.Errorf("a token it does not take: %v, sent %q", err, sent)
	}
}

// A GitLab that fails as it is asked whose an approval is says what
// failed: it is not taken for an approval that is not the account's.
func TestApproveOnGitLabThatFailsToSayWhoApproved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch at := r.Method + " " + r.URL.EscapedPath(); {
		case at == "POST /api/v4/projects/group%2Fengine/merge_requests/7/approve":
			w.WriteHeader(http.StatusUnauthorized)
		case at == "GET /api/v4/user":
			io.WriteString(w, `{"username": "ada"}`)
		default:
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, `{"message": "Bad Gateway"}`)
		}
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: elsewhere{to}}
	lab := Repo{GitLab, "gitlab.com", "group", "engine"}
	err := Say(context.Background(), client, lab, "t", 7, SayApprove, "Looks right")
	if why, _ := Why(err); why != "Bad Gateway" {
		t.Errorf("said %v", err)
	}
}
