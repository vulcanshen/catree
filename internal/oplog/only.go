package oplog

import (
	"maps"
	"strings"
)

// Only returns the snapshot before an operation with every ref but its
// own where it is after, and the configuration of every branch but its
// own as it is after: the step made of it and of after moves its own and
// no other. What was done elsewhere meanwhile, to another branch or a
// tag, or to the upstream of another branch, is not the operation's, and
// is not undone with it.
func Only(before, after Snapshot, own ...string) Snapshot {
	only := Snapshot{Head: before.Head, Refs: maps.Clone(after.Refs), Config: map[string][]string{}}
	if only.Refs == nil {
		only.Refs = map[string]string{}
	}
	mine := func(key string) bool {
		for _, name := range own {
			// branch.<name>.<what>: a name may have dots, what has none.
			if branch, ok := strings.CutPrefix(name, "refs/heads/"); ok && key[:max(0, strings.LastIndex(key, "."))] == "branch."+branch {
				return true
			}
		}
		return false
	}
	for _, name := range own {
		if at, ok := before.Refs[name]; ok {
			only.Refs[name] = at
		} else {
			delete(only.Refs, name)
		}
	}
	for key, values := range after.Config {
		if !mine(key) {
			only.Config[key] = values
		}
	}
	for key, values := range before.Config {
		if mine(key) {
			only.Config[key] = values
		}
	}
	if len(only.Config) == 0 {
		only.Config = nil
	}
	return only
}
