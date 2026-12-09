package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git/bundled"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// A file whose path is longer than the 260 letters Windows took of old
// is staged: the git that ships is told to take such paths, in its own
// configuration, as the one a user installs is by its installer.
// Without it, staging everything failed with "Filename too long" in a
// repository that the user's own git worked in.
func TestAFileWithAPathLongerThanWindowsTookIsStaged(t *testing.T) {
	if os.Getenv(bundled.Env) == "" {
		t.Skip("it is the git that ships that is told so, in the configuration it brings")
	}
	// The configuration the git that ships brings is what is tried: the
	// other tests leave it out.
	t.Setenv("GIT_CONFIG_NOSYSTEM", "0")
	s := gittest.New(t)
	// Longer from the repository itself, which is where git tells its
	// paths from: not only with what leads to the repository.
	dir := s.Dir
	for len(dir)-len(s.Dir) < 300 {
		dir = filepath.Join(dir, strings.Repeat("d", 40))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("far down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := open(t, s.Dir)
	if err := r.StageAll(); err != nil {
		t.Fatalf("staging a path of %d letters: %v", len(file), err)
	}
	rel, _ := filepath.Rel(s.Dir, file)
	if got := s.Git("ls-files", "--cached"); got != filepath.ToSlash(rel) {
		t.Errorf("staged %q", got)
	}
}
