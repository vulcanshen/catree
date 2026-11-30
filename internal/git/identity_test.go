package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

// Who commits are by is read where git reads it, and written at one
// level or the other: in the repository, for it alone, or in the user's
// own configuration, of which nothing else is touched.
func TestIdentityIsReadAndSetAtEachLevel(t *testing.T) {
	// A configuration of the user's made for the test: never their own.
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\teditor = vi\n[user]\n\tname = Ada\n\temail = ada@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	s := gittest.Sample(t)
	r := open(t, s.Dir)
	ada := git.Identity{Name: "Ada", Email: "ada@example.com"}
	if id, own := r.Identity(); id != ada || own {
		t.Fatalf("as the user says: %+v, own %v", id, own)
	}
	if got := r.GlobalIdentity(); got != ada {
		t.Fatalf("the user's: %+v", got)
	}
	// For the repository alone.
	work := git.Identity{Name: "Ada Lovelace", Email: "ada@work.example"}
	if err := r.SetIdentity(work); err != nil {
		t.Fatal(err)
	}
	if id, own := r.Identity(); id != work || !own {
		t.Fatalf("as the repository says: %+v, own %v", id, own)
	}
	if got := r.GlobalIdentity(); got != ada {
		t.Fatalf("the user's changed: %+v", got)
	}
	// And no more: as the user says again.
	if err := r.SetIdentity(git.Identity{}); err != nil {
		t.Fatal(err)
	}
	if id, own := r.Identity(); id != ada || own {
		t.Fatalf("taken away: %+v, own %v", id, own)
	}
	// The user's own: the two values, and the rest as it was.
	grace := git.Identity{Name: "Grace", Email: "grace@example.com"}
	if err := r.SetGlobalIdentity(grace); err != nil {
		t.Fatal(err)
	}
	if id, _ := r.Identity(); id != grace {
		t.Fatalf("the user's set: %+v", id)
	}
	text, _ := os.ReadFile(global)
	if !strings.Contains(string(text), "editor = vi") || !strings.Contains(string(text), "name = Grace") || strings.Contains(string(text), "Ada") {
		t.Errorf("the configuration:\n%s", text)
	}
}
