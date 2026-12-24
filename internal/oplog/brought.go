package oplog

import "strings"

// Brought tells the steps of the tags that came meanwhile, between two
// snapshots, as by a fetch: it is no step, there being nothing of it to
// undo, but unknown to the steps it would have the repository changed
// outside for all of them. Each step takes a tag as it is now wherever
// it had it as it was before, so that it moves it no more than it did;
// one that made the tag, or moved it, still does. Branches are not its
// concern: one that moved meanwhile was moved outside.
func (l *Log) Brought(before, after Snapshot) error {
	l.op.Lock()
	defer l.op.Unlock()
	tags := map[string]bool{}
	for _, s := range []Snapshot{before, after} {
		for name := range s.Refs {
			if strings.HasPrefix(name, "refs/tags/") && before.Refs[name] != after.Refs[name] {
				tags[name] = true
			}
		}
	}
	if len(tags) == 0 {
		return nil
	}
	l.mu.Lock()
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
	l.mu.Unlock()
	return l.save()
}
