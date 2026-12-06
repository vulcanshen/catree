package bundled

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Told where the git that ships is, the git the app runs is that one, and
// it finds its own programs; the environment of the app is as it was, so
// a shell started from it finds the git it would anywhere. Where no one
// says where it is, there is nothing to see.
func TestTheGitThatShipsIsTheOneTheAppRuns(t *testing.T) {
	dir := os.Getenv(Env)
	if dir == "" {
		t.Skip("set " + Env + " to an unpacked dugite-native")
	}
	path, exec0 := os.Getenv("PATH"), os.Getenv("GIT_EXEC_PATH")
	got := Use(dir)
	if got == "" {
		t.Fatalf("no git in %s", dir)
	}
	if rel, err := filepath.Rel(got, Git()); err != nil || strings.HasPrefix(rel, "..") {
		t.Errorf("git is %s, outside %s", Git(), got)
	}
	if os.Getenv("PATH") != path || os.Getenv("GIT_EXEC_PATH") != exec0 {
		t.Error("the environment of the app is changed")
	}
	for _, args := range [][]string{{"--version"}, {"--exec-path"}, {"lfs", "version"}} {
		cmd := exec.Command(Git(), args...)
		cmd.Env = Environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		t.Logf("%s", strings.TrimSpace(string(out)))
	}
}

// A shell the app starts is given the git that ships only where the
// computer has none: after the directories it looks in, with what that
// git needs. Where the computer has one the shell is given nothing, and
// finds that one, as it does anywhere.
func TestAShellIsGivenTheGitThatShipsWhereThereIsNone(t *testing.T) {
	dir := os.Getenv(Env)
	if dir == "" {
		t.Skip("set " + Env + " to an unpacked dugite-native")
	}
	if Use(dir) == "" {
		t.Fatalf("no git in %s", dir)
	}
	// A computer without git: nothing in what it looks in.
	none := t.TempDir()
	t.Setenv("PATH", none)
	env := Shell()
	called := pathName(os.Environ(), runtime.GOOS == "windows")
	want := called + "=" + none + string(os.PathListSeparator) + filepath.Dir(Git())
	if len(env) == 0 || env[0] != want {
		t.Fatalf("without a git, the shell is given %q, not %q first", env, want)
	}
	if len(env) != 1+len(vars) {
		t.Errorf("it is given %q, without what the git needs: %q", env, vars)
	}
	// Found by its name alone there, it runs.
	t.Setenv("PATH", strings.TrimPrefix(env[0], called+"="))
	cmd := exec.Command("git", "--version")
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.HasPrefix(string(out), "git version") {
		t.Errorf("git by its name: %v\n%s", err, out)
	}

	// A computer with one: the shell is given nothing.
	has := t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	if err := os.WriteFile(filepath.Join(has, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", has)
	if env := Shell(); env != nil {
		t.Errorf("with a git of its own, the shell is given %q", env)
	}
}

// On Windows the directories a shell looks in are called Path as often as
// PATH: they are given under the name the environment has, or they would
// be a second the shell does not hear.
func TestThePathIsGivenUnderTheNameItHas(t *testing.T) {
	env := []string{"TEMP=C:\\Temp", "Path=C:\\Windows", "PATHEXT=.EXE"}
	if got := pathName(env, true); got != "Path" {
		t.Errorf("on Windows it is called %q", got)
	}
	if got := pathName([]string{"TEMP=C:\\Temp"}, true); got != "PATH" {
		t.Errorf("with none, it is called %q", got)
	}
	if got := pathName(env, false); got != "PATH" {
		t.Errorf("elsewhere it is called %q", got)
	}
}
