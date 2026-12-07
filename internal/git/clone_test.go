package git

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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

// A clone given up halfway leaves nothing of what it copied: git, ended
// at once, removes none of it, and the next clone to the same place
// would find a directory that is not empty.
func TestACloneGivenUpLeavesNothing(t *testing.T) {
	// A host on this computer that takes whoever comes and never answers.
	host, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	came := make(chan net.Conn, 8)
	go func() {
		for {
			c, err := host.Accept()
			if err != nil {
				return
			}
			came <- c
		}
	}()
	address := "http://" + host.Addr().String() + "/engine.git"
	giveUp := func(dir string, during func()) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			select {
			case c := <-came:
				defer c.Close()
				// By now git has made what it clones into.
				if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
					t.Errorf("nothing was made before the host was asked: %v", err)
				}
				if during != nil {
					during()
				}
				cancel()
			case <-ctx.Done():
			}
		}()
		if err := Clone(ctx, address, dir, nil, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("given up: %v", err)
		}
	}
	dir := filepath.Join(t.TempDir(), "copy")
	giveUp(dir, nil)
	if _, err := os.Stat(dir); err == nil {
		t.Error("a clone given up left its directory")
	}
	// A directory that was there, empty, is still there, and empty.
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	giveUp(dir, nil)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("in a directory that was there, a clone given up left %d, %v", len(entries), err)
	}
	// What was put in it meanwhile is not git's, and is left.
	mine := filepath.Join(dir, "mine.txt")
	giveUp(dir, func() { os.WriteFile(mine, []byte("mine"), 0o644) })
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "mine.txt" {
		t.Errorf("of a directory that was there, a clone given up left %v, %v", entries, err)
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

// Of a directory that was there before a clone into it was given up,
// what git checked out goes with what it keeps of the repository: left,
// the next clone into it is refused. What else is in it stays.
func TestWhatACloneCheckedOutIsRemovedWithIt(t *testing.T) {
	remote := gittest.Sample(t).Dir
	dir := filepath.Join(t.TempDir(), "copy")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Clone(context.Background(), remote, dir, nil, nil); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) < 2 {
		t.Fatalf("nothing checked out: %v", entries)
	}
	os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("mine"), 0o644)
	uncloned(dir)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "mine.txt" {
		t.Errorf("left %v, %v", entries, err)
	}
}

// What a clone given up checked out is removed in its directory alone:
// not through a link put in it to elsewhere, and not what a repository
// the directory is in keeps, when none was made in it.
func TestWhatACloneCheckedOutIsRemovedInItsDirectoryAlone(t *testing.T) {
	s := gittest.Sample(t)
	s.Commit("Deeper", "deep/er/file.txt", "tracked\n")
	dir := filepath.Join(t.TempDir(), "copy")
	os.Mkdir(dir, 0o755)
	if err := Clone(context.Background(), s.Dir, dir, nil, nil); err != nil {
		t.Fatal(err)
	}
	// The user's, elsewhere, under the same names.
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(outside, "er"), 0o755)
	precious := filepath.Join(outside, "er", "file.txt")
	os.WriteFile(precious, []byte("precious"), 0o644)
	os.RemoveAll(filepath.Join(dir, "deep"))
	if err := os.Symlink(outside, filepath.Join(dir, "deep")); err != nil {
		t.Skip("no links here: ", err)
	}
	uncloned(dir)
	if _, err := os.Stat(precious); err != nil {
		t.Error("a file outside the directory was removed through a link")
	}

	// A directory in a repository, with none of its own.
	in := filepath.Join(s.Dir, "deep")
	uncloned(in)
	if _, err := os.Stat(filepath.Join(in, "er", "file.txt")); err != nil {
		t.Error("a file of the repository the directory is in was removed")
	}
}

// A removal that fails, as of what a program just ended had open on
// Windows, is tried again until it is done.
func TestARemovalThatFailsIsTriedAgain(t *testing.T) {
	removeAgain = time.Millisecond
	t.Cleanup(func() { removeAgain = 200 * time.Millisecond })
	tries := 0
	err := removed(func() error {
		if tries++; tries < 3 {
			return errors.New("the file is open in another program")
		}
		return nil
	})
	if err != nil || tries != 3 {
		t.Errorf("%d tries, %v", tries, err)
	}
	tries = 0
	began := time.Now()
	removeAgain = 50 * time.Millisecond
	if err := removed(func() error { tries++; return errors.New("never") }); err == nil || tries != 10 {
		t.Errorf("%d tries, %v", tries, err)
	}
	// Nothing is waited for after the last.
	if took := time.Since(began); took >= 500*time.Millisecond {
		t.Errorf("took %v", took)
	}
}

// What a clone given up made and could not be removed is told: the
// directory is not empty, and the next clone into it would be refused
// with nothing saying why.
func TestWhatACloneGivenUpLeftIsTold(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a directory that cannot be written to is made with its mode")
	}
	removeAgain = time.Millisecond
	t.Cleanup(func() { removeAgain = 200 * time.Millisecond })
	s := gittest.Sample(t)
	dir := filepath.Join(t.TempDir(), "into")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Clone(context.Background(), s.Dir, dir, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := uncloned(dir); err == nil {
		t.Error("nothing could be removed, and nothing is said")
	}
	// What git keeps of the repository is tried all the same, with the
	// files that could not be removed: what is in it can be.
	if _, err := os.Stat(filepath.Join(dir, ".git", "HEAD")); err == nil {
		t.Error("what git keeps was not tried")
	}
}
