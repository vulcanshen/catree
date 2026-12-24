package oplog

import (
	"slices"
	"strings"
)

// Brought tells the steps of the tags that came meanwhile, between two
// snapshots, as by a fetch: it is no step, there being nothing of it to
// undo, but unknown to the steps it would have the repository changed
// outside for all of them. Branches are not its concern: one that moved
// meanwhile was moved outside.
func (l *Log) Brought(before, after Snapshot) error {
	l.op.Lock()
	defer l.op.Unlock()
	l.mu.Lock()
	told := l.tell(before, after)
	l.mu.Unlock()
	if !told {
		return nil
	}
	return l.save()
}

// tell has each step take a tag as it is after wherever it had it as it
// was before, so that it moves it no more than it did; a step that made
// the tag, or moved it, still does. It reports whether any tag differed.
func (l *Log) tell(before, after Snapshot) bool {
	tags := map[string]bool{}
	for _, s := range []Snapshot{before, after} {
		for name := range s.Refs {
			if strings.HasPrefix(name, "refs/tags/") && before.Refs[name] != after.Refs[name] {
				tags[name] = true
			}
		}
	}
	for i := range l.Steps {
		for _, s := range []*Snapshot{&l.Steps[i].Before, &l.Steps[i].After} {
			if s.Refs == nil {
				continue // a step that moves no ref, as a discard
			}
			for name := range tags {
				if s.Refs[name] != before.Refs[name] {
					continue
				}
				if now, ok := after.Refs[name]; ok {
					s.Refs[name] = now
				} else {
					delete(s.Refs, name)
				}
			}
		}
	}
	return len(tags) > 0
}

// fetched drops the steps that earlier versions made of a fetch, telling
// the others of what each brought. One that moved a branch too, as with a
// remote set to bring branches, stays: it has that to undo.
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
		l.tell(step.Before, step.After)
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
