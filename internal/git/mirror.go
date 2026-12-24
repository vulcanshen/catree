package git

import "strings"

// FetchedBranches returns the branches a fetch writes themselves, as a
// mirror's does, and not beside them under refs/remotes: the patterns of
// where the remotes are set to put what they fetch that are of
// refs/heads, as refs/heads/* or refs/heads/pr/*. None, as a rule.
func (r *Repo) FetchedBranches() []string {
	out, err := r.run("config", "--get-regexp", `^remote\..*\.fetch$`)
	if err != nil {
		return nil // none is set
	}
	var to []string
	for line := range strings.Lines(string(out)) {
		_, spec, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.HasPrefix(spec, "^") {
			continue // what is not fetched
		}
		_, dst, ok := strings.Cut(spec, ":")
		switch {
		case !ok || dst == "":
		case dst == "refs/*":
			to = append(to, "refs/heads/*")
		case strings.HasPrefix(dst, "refs/heads/"):
			to = append(to, dst)
		case !strings.HasPrefix(dst, "refs/"):
			to = append(to, "refs/heads/"+dst) // a branch, named short
		}
	}
	return to
}

// RebaseMovesOthers reports whether git is set to move the branches on
// the way as it rebases one (rebase.updateRefs).
func (r *Repo) RebaseMovesOthers() bool {
	out, err := r.run("config", "--type=bool", "--get", "rebase.updateRefs")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}
