package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

// A host that sends nowhere and does not say there is no such place has
// not said that no version is published: it is told as what it answered.
func TestAnAnswerThatSendsNowhereIsToldAsItIs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/busy/releases/latest":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/down/releases/latest":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.Write([]byte("<html>Sign in to the network</html>"))
		}
	}))
	defer srv.Close()
	for at, want := range map[string]string{"busy": "429", "down": "502", "portal": "200"} {
		_, _, err := Latest(context.Background(), srv.Client(), srv.URL+"/"+at+"/releases")
		if err == nil || err == ErrNone || !strings.Contains(err.Error(), want) {
			t.Errorf("answered %s: %v", want, err)
		}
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
		// From the last beta to the versions after it, which have none.
		{"0.1.0-beta.10", "1.1.0", true},
		{"1.1.0", "1.1.1", true},
		{"1.1.9", "1.1.10", true},
		{"1.1.10", "1.2.0", true},
		{"1.2.0", "1.1.10", false},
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

// Where a tool installed the app, its command brings a newer version:
// told from where the app runs and from what the tool keeps beside it.
func TestTheCommandIsOfTheToolThatInstalledTheApp(t *testing.T) {
	arm, intel := "/opt/homebrew/Caskroom/catree", "/usr/local/Caskroom/catree"
	for _, c := range []struct {
		goos, exe string
		there     string
		want      string
	}{
		{"darwin", "/Applications/Catree.app/Contents/MacOS/Catree", arm, Brew},
		{"darwin", "/Applications/Catree.app/Contents/MacOS/Catree", intel, Brew},
		{"darwin", "/Users/me/Applications/Catree.app/Contents/MacOS/Catree", arm, Brew},
		// From the disk image: Homebrew knows nothing of it.
		{"darwin", "/Applications/Catree.app/Contents/MacOS/Catree", "", ""},
		// A build of the sources, on a computer that has the cask too.
		{"darwin", "/Users/me/catree/build/Catree.app/Contents/MacOS/Catree", arm, ""},
		{"windows", `C:\Users\me\scoop\apps\catree\current\Catree.exe`, "", Scoop},
		{"windows", `C:\Users\me\scoop\apps\catree\0.1.0-beta.6.1\Catree.exe`, "", Scoop},
		{"windows", `C:\ProgramData\Scoop\Apps\Catree\current\Catree.exe`, "", Scoop},
		{"windows", `C:\Users\me\Downloads\Catree\Catree.exe`, "", ""},
		{"windows", `C:\Users\me\scoop\apps\other\current\Catree.exe`, "", ""},
		// The cask is of macOS only.
		{"linux", "/Applications/catree", arm, ""},
	} {
		got := Command(c.goos, c.exe, func(path string) bool { return c.there != "" && path == c.there })
		if got != c.want {
			t.Errorf("on %s at %s with %q: %q, not %q", c.goos, c.exe, c.there, got, c.want)
		}
	}
}
