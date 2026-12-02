package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/vulcanshen/catree/internal/git"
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
	// BaseChosen tells that the user made Base the base: otherwise it is
	// the newest of them.
	BaseChosen bool `json:"baseChosen,omitempty"`
	// Hidden are the refs whose lines the graph leaves out, and Solo
	// those it shows alone: by the names git knows them by.
	Hidden []string `json:"hidden,omitempty"`
	Solo   []string `json:"solo,omitempty"`
	// Folds is, by its key, whether a title or a folder of the sidebar is
	// shut, where the user said.
	Folds map[string]bool `json:"folds,omitempty"`
	// Across tells that the graph is laid across.
	Across bool `json:"across,omitempty"`
	// All tells that the graph is of every branch, not of one alone.
	All bool `json:"all,omitempty"`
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
	cmp.base, cmp.chosen = k.Base, k.BaseChosen
	// The refs gone since are forgotten once the refs are read.
	a.hidden, a.solo = map[string]bool{}, map[string]bool{}
	for _, ref := range k.Hidden {
		a.hidden[ref] = true
	}
	for _, ref := range k.Solo {
		a.solo[ref] = true
	}
	a.sideFold = k.Folds
	a.sideways, a.all = k.Across, k.All
	a.wide.to = -1
	a.layoutSide()
	a.comparePicked() // the base is one of those left
}

// forget drops the refs hidden or shown alone that the repository no
// longer has, deleted since: a name left there would hide, or show alone,
// a branch made later under it.
func (a *App) forget(refs []git.Ref) {
	if len(a.hidden) == 0 && len(a.solo) == 0 {
		return
	}
	have := map[string]bool{}
	for _, ref := range refs {
		have[ref.Full()] = true
	}
	for _, set := range []map[string]bool{a.hidden, a.solo} {
		for name := range set {
			if !have[name] {
				delete(set, name)
			}
		}
	}
	a.keep()
}

// keep writes what is to be remembered, when it changed. It makes the
// app's directory only once there is something to keep.
func (a *App) keep() {
	path := a.keptPath()
	if path == "" {
		return
	}
	k := kept{Compare: a.compare.picked, Base: a.compare.base, BaseChosen: a.compare.chosen, Hidden: keys(a.hidden), Solo: keys(a.solo), Folds: a.sideFold, Across: a.sideways, All: a.all}
	data, err := json.MarshalIndent(k, "", "\t")
	if err != nil || string(data) == a.keptAs {
		return
	}
	if len(k.Compare)+len(k.Hidden)+len(k.Solo)+len(k.Folds) == 0 && !k.Across && !k.All && !exists(path) {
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
