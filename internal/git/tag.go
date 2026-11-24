package git

import "strings"

// CheckoutRemote checks out the local branch of a remote's branch, as
// origin/topic: the branch of that name when there is one, else a new
// one that tracks it. It returns the local branch's name.
func (r *Repo) CheckoutRemote(remoteBranch string) (string, error) {
	_, local, ok := strings.Cut(remoteBranch, "/")
	if !ok {
		local = remoteBranch
	}
	if _, err := r.run("rev-parse", "--verify", "--quiet", "refs/heads/"+local); err == nil {
		return local, r.Checkout(local)
	}
	_, err := r.run("checkout", "-q", "-b", local, "--track", "refs/remotes/"+remoteBranch, "--")
	return local, err
}

// CreateTag tags a commit: with a message, an annotated tag, else a
// lightweight one.
func (r *Repo) CreateTag(name, at, message string) error {
	if strings.TrimSpace(message) == "" {
		_, err := r.run("tag", "--", name, at)
		return err
	}
	cmd := r.command("tag", "-a", "-F", "-", "--", name, at)
	cmd.Stdin = strings.NewReader(message)
	if out, err := cmd.CombinedOutput(); err != nil {
		return &gitError{"tag", strings.TrimSpace(string(out)), err}
	}
	return nil
}

// DeleteTag deletes a tag of this repository, not of its remotes.
func (r *Repo) DeleteTag(name string) error {
	_, err := r.run("tag", "-d", "--", name)
	return err
}

// ValidTagName reports whether git takes name for a tag.
func (r *Repo) ValidTagName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	_, err := r.run("check-ref-format", "refs/tags/"+name)
	return err == nil
}

// A gitError is a git command that failed, with what it said.
type gitError struct {
	command, said string
	err           error
}

func (e *gitError) Error() string {
	if e.said != "" {
		return "git " + e.command + ": " + e.said
	}
	return "git " + e.command + ": " + e.err.Error()
}

func (e *gitError) Unwrap() error { return e.err }
