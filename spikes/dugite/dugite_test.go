// Spike 5: checks that an unpacked dugite-native git works on its own, run
// as the app would run it: with nothing of the system's git in its PATH.
//
//	DUGITE_DIR=/path/to/dugite-native go test -v
package dugite

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// bundled returns the bundled git and the environment it runs in.
func bundled(t *testing.T) (git string, env []string) {
	dir := os.Getenv("DUGITE_DIR")
	if dir == "" {
		t.Skip("set DUGITE_DIR to an unpacked dugite-native")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	env = []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
	keep := func(names ...string) {
		for _, n := range names {
			if v, ok := os.LookupEnv(n); ok {
				env = append(env, n+"="+v)
			}
		}
	}
	if runtime.GOOS == "windows" {
		// The x64 build keeps git under ucrt64, the arm64 one under clangarm64.
		root := filepath.Join(dir, "ucrt64")
		if !exists(root) {
			root = filepath.Join(dir, "clangarm64")
		}
		keep("SystemRoot", "SystemDrive", "TEMP", "TMP", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA", "ProgramData")
		env = append(env,
			"GIT_EXEC_PATH="+filepath.Join(root, "libexec", "git-core"),
			"PATH="+strings.Join([]string{
				filepath.Join(root, "bin"), filepath.Join(dir, "usr", "bin"),
				filepath.Join(os.Getenv("SystemRoot"), "System32"),
			}, ";"))
		return filepath.Join(dir, "cmd", "git.exe"), env
	}
	keep("HOME", "TMPDIR")
	env = append(env,
		"GIT_EXEC_PATH="+filepath.Join(dir, "libexec", "git-core"),
		"GIT_TEMPLATE_DIR="+filepath.Join(dir, "share", "git-core", "templates"),
		"PATH="+filepath.Join(dir, "bin")+":/usr/bin:/bin")
	if ca := filepath.Join(dir, "ssl", "cacert.pem"); exists(ca) {
		env = append(env, "GIT_SSL_CAINFO="+ca)
	}
	return filepath.Join(dir, "bin", "git"), env
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// A repo is a new repository the bundled git works in.
type repo struct {
	t   *testing.T
	dir string
	git string
	env []string
}

func newRepo(t *testing.T) *repo {
	git, env := bundled(t)
	r := &repo{t: t, dir: t.TempDir(), git: git, env: env}
	r.must("init", "-q", "-b", "main", ".")
	r.write("f", "base\n")
	r.must("add", "f")
	r.must("commit", "-qm", "base")
	return r
}

func (r *repo) run(args ...string) (string, error) {
	cmd := exec.Command(r.git, args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r *repo) must(args ...string) string {
	r.t.Helper()
	out, err := r.run(args...)
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func (r *repo) write(name, text string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(text), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func TestVersion(t *testing.T) {
	r := newRepo(t)
	t.Log(r.must("--version"))
}

// TestMergeTree needs git 2.38: merge-tree --write-tree exits 1 and names
// the file on a conflict, without touching the work tree.
func TestMergeTree(t *testing.T) {
	r := newRepo(t)
	r.must("checkout", "-qb", "side")
	r.write("f", "side\n")
	r.must("commit", "-qam", "side")
	r.must("checkout", "-q", "main")
	r.write("f", "main\n")
	r.must("commit", "-qam", "main")
	out, err := r.run("merge-tree", "--write-tree", "--name-only", "main", "side")
	exit, _ := err.(*exec.ExitError)
	if exit == nil || exit.ExitCode() != 1 || !strings.Contains(out, "\nf\n") {
		t.Errorf("merge-tree --write-tree: %v\n%s", err, out)
	}
}

// TestShellHook runs a hook written as a shell script, whose output and
// failure come back: on Windows, with the bundled sh.exe alone.
func TestShellHook(t *testing.T) {
	r := newRepo(t)
	r.write(".git/hooks/pre-commit", "#!/bin/sh\necho \"hook says no\"\nexit 1\n")
	r.write("f", "more\n")
	out, err := r.run("commit", "-qam", "hooked")
	if err == nil || !strings.Contains(out, "hook says no") {
		t.Errorf("commit with a failing hook: %v\n%s", err, out)
	}
	// And one that passes, using the tools hooks usually call.
	r.write(".git/hooks/pre-commit", "#!/bin/sh\ngit diff --cached --name-only | grep -q f && echo \"hook saw $(basename \"$PWD\" | wc -c | tr -d ' ') chars\"\n")
	out, err = r.run("commit", "-am", "hooked")
	if err != nil || !strings.Contains(out, "hook saw") {
		t.Errorf("commit with a passing hook: %v\n%s", err, out)
	}
}

func TestLFS(t *testing.T) {
	r := newRepo(t)
	t.Log(r.must("lfs", "version"))
}

func TestCredentialManager(t *testing.T) {
	r := newRepo(t)
	out, err := r.run("credential-manager", "--version")
	if err != nil {
		if strings.Contains(out, "is not a git command") {
			t.Skip("no Credential Manager in this build")
		}
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(out)
}

func TestHTTPS(t *testing.T) {
	r := newRepo(t)
	r.must("ls-remote", "https://github.com/git/git.git", "HEAD")
}
