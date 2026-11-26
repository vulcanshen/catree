package git

import (
	"strconv"
	"strings"
	"time"
)

// A ReflogEntry is a place HEAD has been: the commit it came to, what
// brought it there as git noted it, and when.
type ReflogEntry struct {
	Hash     string
	Selector string // HEAD@{3}
	Said     string // checkout: moving from main to feature
	When     time.Time
}

// How many of the places HEAD has been are read: the newest.
const reflogMax = 1000

// Reflog lists where HEAD has been, newest first.
func (r *Repo) Reflog() ([]ReflogEntry, error) {
	// With its date for a selector, an entry says when: nothing else of
	// the format does. Its number is its place in the list.
	out, err := r.run("reflog", "-n", strconv.Itoa(reflogMax), "--date=unix", "--format=%H%x1f%gd%x1f%gs")
	if err != nil {
		return nil, err
	}
	var entries []ReflogEntry
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, "\x1f")
		if len(f) != 3 {
			continue
		}
		e := ReflogEntry{Hash: f[0], Selector: "HEAD@{" + strconv.Itoa(len(entries)) + "}", Said: f[2]}
		if _, at, ok := strings.Cut(strings.TrimSuffix(f[1], "}"), "@{"); ok {
			if secs, err := strconv.ParseInt(at, 10, 64); err == nil {
				e.When = time.Unix(secs, 0)
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}
