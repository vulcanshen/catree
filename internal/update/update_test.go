package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The latest version is read from where the host sends the one who asks
// for it, and nothing of that page is fetched; a host with no latest
// version says so.
func TestTheLatestVersionIsWhereTheHostSendsOn(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch r.URL.Path {
		case "/app/releases/latest":
			http.Redirect(w, r, "/app/releases/tag/v0.1.0-beta.5", http.StatusFound)
		case "/none/releases/latest":
			http.Redirect(w, r, "/none/releases", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	version, page, err := Latest(context.Background(), srv.Client(), srv.URL+"/app/releases")
	if err != nil || version != "0.1.0-beta.5" || page != srv.URL+"/app/releases/tag/v0.1.0-beta.5" {
		t.Fatalf("latest is %q at %q: %v", version, page, err)
	}
	if len(asked) != 1 {
		t.Errorf("asked for %q", asked)
	}
	if _, _, err := Latest(context.Background(), srv.Client(), srv.URL+"/none/releases"); err != ErrNone {
		t.Errorf("with no latest version: %v", err)
	}
	if _, _, err := Latest(context.Background(), srv.Client(), srv.URL+"/gone/releases"); err != ErrNone {
		t.Errorf("with no such place: %v", err)
	}
}

func TestVersionsAreOrderedAsSemanticVersioningHasThem(t *testing.T) {
	for _, c := range []struct {
		have, latest string
		newer        bool
	}{
		{"0.1.0-beta.4", "0.1.0-beta.5", true},
		{"0.1.0-beta.4", "0.1.0-beta.10", true},
		{"0.1.0-beta.10", "0.1.0-beta.4", false},
		{"0.1.0-beta.4", "0.1.0-beta.4", false},
		{"0.1.0-beta.4", "0.1.0", true},
		{"0.1.0", "0.1.0-beta.9", false},
		{"0.1.0", "0.1.1", true},
		{"0.9.0", "0.10.0", true},
		{"1.0.0", "0.99.99", false},
		{"0.1.0-alpha.1", "0.1.0-beta.1", true},
		{"0.1.0-beta", "0.1.0-beta.1", true},
		{"0.1.0-beta.1", "0.1.0-rc.1", true},
		{"v0.1.0", "v0.2.0", true},
		{"", "0.2.0", false},
		{"0.1.0", "what", false},
	} {
		if got := Newer(c.have, c.latest); got != c.newer {
			t.Errorf("Newer(%q, %q) is %v", c.have, c.latest, got)
		}
	}
}
