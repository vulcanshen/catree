package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/gittest"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// Git, asked for a name and a password at an origin it has some for,
// gives those and no other's; elsewhere it has none to give.
func TestCredsAreGivenToGit(t *testing.T) {
	creds := []Cred{
		{Origin: "https://github.com", User: "x-access-token", Password: "hub secret"},
		{Origin: "http://10.0.0.5:8080", User: "oauth2", Password: "lab's \"secret\""},
		{Origin: "https://none.example.org"},
	}
	fill := func(protocol, host string) string {
		cmd := exec.Command(bundled.Git(), "-c", "credential.helper=!echo username=other; echo password=other", "credential", "fill")
		cmd.Dir = t.TempDir()
		cmd.Env = withCreds(bundled.Environ(), creds)
		cmd.Stdin = strings.NewReader("protocol=" + protocol + "\nhost=" + host + "\n\n")
		out, _ := cmd.Output()
		return string(out)
	}
	if got := fill("https", "github.com"); !strings.Contains(got, "username=x-access-token\n") || !strings.Contains(got, "password=hub secret\n") {
		t.Errorf("github.com: %q", got)
	}
	if got := fill("http", "10.0.0.5:8080"); !strings.Contains(got, "username=oauth2\n") || !strings.Contains(got, "password=lab's \"secret\"\n") {
		t.Errorf("10.0.0.5:8080: %q", got)
	}
	// Another host goes by what the user configured.
	if got := fill("https", "example.org"); !strings.Contains(got, "password=other") {
		t.Errorf("example.org: %q", got)
	}
}

func TestClone(t *testing.T) {
	s := gittest.WithRemote(t)
	remote := strings.TrimSpace(s.Git("remote", "get-url", "origin"))
	dir := filepath.Join(t.TempDir(), "copy")
	var told []string
	if err := Clone(context.Background(), remote, dir, nil, func(line string) { told = append(told, line) }); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Git("rev-parse", "origin/main"); got != s.Git("rev-parse", "main") {
		t.Fatalf("the clone has main at %s", got)
	}
	if len(told) == 0 {
		t.Error("nothing was told of the progress")
	}
	// Not over what is there, nor from where nothing is.
	if err := Clone(context.Background(), remote, dir, nil, nil); !errors.Is(err, ErrExists) {
		t.Errorf("into a directory that is not empty: %v", err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	if err := Clone(context.Background(), filepath.Join(t.TempDir(), "nothing.git"), gone, nil, nil); !errors.Is(err, ErrNoRepo) {
		t.Errorf("from nothing: %v", err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("a clone that failed left its directory")
	}
	// Given up before it began, it says so.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Clone(ctx, remote, filepath.Join(t.TempDir(), "never"), nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("given up: %v", err)
	}
}

// What git complains of is not taken for how far it is because of a
// percent sign in it, as an address has for a space.
func TestAComplaintWithAPercentSignIsHeard(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "copy")
	err := Clone(context.Background(), filepath.Join(t.TempDir(), "My%20Project", "nothing.git"), gone, nil, nil)
	if !errors.Is(err, ErrNoRepo) {
		t.Errorf("from nothing: %v", err)
	}
	for line, want := range map[string]bool{
		"Receiving objects:  45% (9/20)":                                       true,
		"remote: Counting objects: 100% (5/5), done.":                          true,
		"Receiving objects: 100% (20/20), 1.21 MiB | 2.40 MiB/s, done.":        true,
		"Cloning into 'copy'...":                                               true,
		"fatal: Authentication failed for 'https://example.com/My%20Project/'": false,
		"remote: Enumerating objects: 20, done.":                               false,
	} {
		if got := howFar(line); got != want {
			t.Errorf("%q is taken for how far it is: %v", line, got)
		}
	}
}
