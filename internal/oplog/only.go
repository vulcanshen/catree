package oplog

import "maps"

// Only returns the snapshot before an operation that took its time, as
// a rebase stopped at conflicts does, with every ref but its own where
// it is after: the step made of it and of after moves its own refs and
// no other. What was done elsewhere meanwhile, to another branch or a
// tag, is not the operation's, and is not undone with it.
func Only(before, after Snapshot, own ...string) Snapshot {
	mine := map[string]bool{}
	for _, name := range own {
		mine[name] = true
	}
	only := Snapshot{Head: before.Head, Refs: maps.Clone(after.Refs), Config: before.Config}
	if only.Refs == nil {
		only.Refs = map[string]string{}
	}
	for name := range mine {
		if at, ok := before.Refs[name]; ok {
			only.Refs[name] = at
		} else {
			delete(only.Refs, name)
		}
	}
	return only
}
