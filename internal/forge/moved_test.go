package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// What is sent to a host that answers "elsewhere" is not sent: asked
// for there in its place, the answer said it was.
func TestWhatIsSentToAHostThatMovedIsNotSaidSent(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	err := call(context.Background(), srv.Client(), http.MethodPost, srv.URL+"/old", "", map[string]string{"body": "said"}, nil)
	if err == nil {
		t.Errorf("sent, it says, and the host was asked %q", got)
	}
	// What is only read is read where it went.
	if err := call(context.Background(), srv.Client(), http.MethodGet, srv.URL+"/old", "", nil, nil); err != nil {
		t.Errorf("read: %v", err)
	}
}

// What is suggested of lines that begin in the file as it was and end in
// the file as it is cannot be made: the first is a line of another file.
func TestNothingIsMadeOfLinesOfBothSides(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pulls/12/comments") {
			w.Write([]byte(`[{"id": 5, "path": "a.go", "line": 9, "start_line": 2, "side": "RIGHT", "start_side": "LEFT", "body": "` + "```suggestion\\nx\\n```" + `", "user": {"login": "bob"}},
				{"id": 6, "path": "a.go", "line": 9, "start_line": 8, "side": "RIGHT", "start_side": "RIGHT", "body": "` + "```suggestion\\nx\\n```" + `", "user": {"login": "bob"}}]`))
			return
		}
		w.Write([]byte(`{"data": {}}`))
	}))
	defer srv.Close()
	to, _ := url.Parse(srv.URL)
	got, err := LineComments(context.Background(), &http.Client{Transport: elsewhere{to}}, Repo{GitHub, "github.com", "ada", "engine"}, "", 12)
	if err != nil || len(got) != 2 || len(got[0].Suggestions) != 1 || len(got[1].Suggestions) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got[0].Suggestions[0].Able || got[0].From != 0 {
		t.Errorf("of both sides: %+v", got[0])
	}
	if s := got[1].Suggestions[0]; !s.Able || s.From != 8 || s.To != 9 {
		t.Errorf("of one side: %+v", s)
	}
}
