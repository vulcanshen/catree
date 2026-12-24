package git

import "strings"

// FetchBringsBranches reports whether a remote is set to have a fetch
// write the branches themselves, as a mirror is: what it fetches goes to
// refs/heads, or to all the refs, and not beside them under refs/remotes.
func (r *Repo) FetchBringsBranches() bool {
	out, err := r.run("config", "--get-regexp", `^remote\..*\.fetch$`)
	if err != nil {
		return false // none is set
	}
	for line := range strings.Lines(string(out)) {
		_, spec, _ := strings.Cut(strings.TrimSpace(line), " ")
		_, to, ok := strings.Cut(spec, ":")
		if ok && (strings.HasPrefix(to, "refs/heads/") || to == "refs/*") {
			return true
		}
	}
	return false
}
