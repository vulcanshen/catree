package oplog

import (
	"slices"
	"strings"
)

// fetched drops the steps that earlier versions made of a fetch: there
// is nothing of one to undo, and the tags it brought refuse no step. One
// that moved a branch, as with a remote set to bring branches, stays: it
// has that to undo.
func (l *Log) fetched() {
	for i := 0; i < len(l.Steps); {
		step := l.Steps[i]
		if step.Kind != "fetch" || !sameHeads(step.Before, step.After) {
			i++
			continue
		}
		l.Steps = slices.Delete(l.Steps, i, i+1)
		if i < l.Done {
			l.Done--
		}
	}
}

// sameHeads reports whether HEAD and every branch are where they were.
func sameHeads(before, after Snapshot) bool {
	if before.Head != after.Head {
		return false
	}
	for _, s := range []Snapshot{before, after} {
		for name := range s.Refs {
			if strings.HasPrefix(name, "refs/heads/") && before.Refs[name] != after.Refs[name] {
				return false
			}
		}
	}
	return true
}
