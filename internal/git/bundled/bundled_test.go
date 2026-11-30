package bundled

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Told where the git that ships is, the git that runs is that one, and
// it finds its own programs. Where no one says, there is nothing to see.
func TestTheGitThatShipsIsTheOneThatRuns(t *testing.T) {
	dir := os.Getenv(Env)
	if dir == "" {
		t.Skip("set " + Env + " to an unpacked dugite-native")
	}
	got := Use(dir)
	if got == "" {
		t.Fatalf("no git in %s", dir)
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(got, path); err != nil || strings.HasPrefix(rel, "..") {
		t.Errorf("git is %s, outside %s", path, got)
	}
	for _, args := range [][]string{{"--version"}, {"lfs", "version"}} {
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		t.Logf("%s", strings.TrimSpace(string(out)))
	}
}
