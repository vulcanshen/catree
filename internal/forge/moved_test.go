package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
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
