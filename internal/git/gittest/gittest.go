// Package gittest makes repositories for tests.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// The tests run the git the app ships when they are told where it is, as
// they are where the app is built to be released.
func init() {
	bundled.Use(os.Getenv(bundled.Env))
	hermetic()
}

// hermetic gives the git of the tests a configuration of their own, with
// someone to commit as: what the app does in a test is then the same on
// every computer, and nothing of the person who runs the tests is read,
// nor written.
func hermetic() {
	if os.Getenv("GIT_CONFIG_GLOBAL") != "" {
		return
	}
	dir, err := os.MkdirTemp("", "catree-test-")
	if err != nil {
		panic(err)
	}
	file := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(file, []byte("[user]\n\tname = Ada\n\temail = ada@example.com\n"), 0o644); err != nil {
		panic(err)
	}
	os.Setenv("GIT_CONFIG_GLOBAL", file)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// A Repo is a repository in a temporary directory.
type Repo struct {
	t   testing.TB
	Dir string
}

// New makes an empty repository on branch main.
func New(t testing.TB) *Repo {
	r := &Repo{t: t, Dir: t.TempDir()}
	r.Git("init", "-q", "-b", "main", ".")
	return r
}

// Git runs git in the repository and returns what it printed.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command(bundled.Git(), args...)
	cmd.Dir = r.Dir
	cmd.Env = append(bundled.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
		"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com",
		"GIT_AUTHOR_DATE=2026-01-02T03:04:05Z", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Write writes a file of the work tree.
func (r *Repo) Write(name, text string) {
	r.t.Helper()
	path := filepath.Join(r.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// Commit writes a file, commits it with the message, and returns the
// commit's hash.
func (r *Repo) Commit(message, name, text string) string {
	r.t.Helper()
	r.Write(name, text)
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", message)
	return r.Git("rev-parse", "HEAD")
}

// WithRemote makes the sample with a remote, origin, in a directory beside
// it: main and feature are pushed, and topic/remote-only is a branch that
// is only on the remote.
func WithRemote(t testing.TB) *Repo {
	r := Sample(t)
	remote := filepath.Join(t.TempDir(), "origin.git")
	r.Git("init", "-q", "--bare", remote)
	r.Git("remote", "add", "origin", remote)
	r.Git("checkout", "-q", "-b", "topic/remote-only", "v1")
	r.Commit("Only on the remote", "remote.txt", "r\n")
	r.Git("push", "-q", "origin", "main", "feature", "topic/remote-only")
	r.Git("checkout", "-q", "main")
	r.Git("branch", "-q", "-D", "topic/remote-only")
	return r
}

// Sample makes a small history with a branch merged, a tag and a rename:
//
//	o   Merge feature         (main)
//	|\
//	| o Add the parser        (feature)
//	o | Rename the notes
//	|/
//	o   Describe the project  (tag v1)
//	o   Start
func Sample(t testing.TB) *Repo {
	r := New(t)
	r.Commit("Start", "README.md", "# Sample\n")
	r.Commit("Describe the project\n\nA longer explanation,\nover two lines.", "notes.txt", "one\ntwo\nthree\n")
	r.Git("tag", "v1")
	r.Git("checkout", "-q", "-b", "feature")
	r.Commit("Add the parser", "parser.go", "package parser\n\nfunc Parse() {}\n")
	r.Git("checkout", "-q", "main")
	r.Git("mv", "notes.txt", "NOTES.txt")
	r.Git("commit", "-q", "-m", "Rename the notes")
	r.Git("merge", "-q", "--no-ff", "-m", "Merge feature", "feature")
	return r
}
