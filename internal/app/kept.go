package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/vulcanshen/catree/internal/oplog"
)

// kept is what the window remembers of a repository from one time it is
// open to the next: beside its log of steps, in the app's directory at
// the top of the work tree, which ignores all it holds.
type kept struct {
	// Compare are the commits picked to be compared, in the order they
	// were picked, and Base the one the others are compared with.
	Compare []string `json:"compare,omitempty"`
	Base    string   `json:"base,omitempty"`
}

// keptPath is the file it is kept in, "" for a repository that has no
// work tree to keep it in.
func (a *App) keptPath() string {
	if a.ops == nil {
		return ""
	}
	return filepath.Join(a.repo.Dir, oplog.Dir, "view.json")
}

// recall reads what was kept. The commits picked that the repository no
// longer has, rewritten or pruned since, are left out.
func (a *App) recall() {
	path := a.keptPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var k kept
	if json.Unmarshal(data, &k) != nil {
		return
	}
	cmp := &a.compare
	for _, hash := range k.Compare {
		if _, err := a.repo.Git("cat-file", "-e", hash+"^{commit}"); err == nil {
			cmp.picked = append(cmp.picked, hash)
		}
	}
	cmp.base = k.Base
	a.comparePicked() // the base is one of those left
}

// keep writes what is to be remembered, when it changed. It makes the
// app's directory only once there is something to keep.
func (a *App) keep() {
	path := a.keptPath()
	if path == "" {
		return
	}
	k := kept{Compare: a.compare.picked, Base: a.compare.base}
	data, err := json.MarshalIndent(k, "", "\t")
	if err != nil || string(data) == a.keptAs {
		return
	}
	if len(k.Compare) == 0 && !exists(path) {
		return // nothing kept, and nothing to keep
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	// The directory ignores all it holds, itself included.
	if ignore := filepath.Join(dir, ".gitignore"); !exists(ignore) {
		os.WriteFile(ignore, []byte("*\n"), 0o644)
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil && os.Rename(tmp, path) == nil {
		a.keptAs = string(data)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
