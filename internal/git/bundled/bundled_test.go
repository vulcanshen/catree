package bundled

import (
	"os"
	"os/exec"
	"path/filepath"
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
