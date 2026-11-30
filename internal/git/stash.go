package git

import "strings"

// Stash puts the changes not committed away, new files too, and leaves
// the work tree as HEAD has it. With a name, the stash is told by it;
// with none, by the commit it was made on, as git does.
func (r *Repo) Stash(name string) error {
	args := []string{"stash", "push", "--include-untracked", "--quiet"}
	if name != "" {
		args = append(args, "-m", name)
	}
	_, err := r.run(args...)
	return err
}

// ApplyStash brings back what a stash, as stash@{0}, put away, and keeps
// the stash. It fails, changing nothing, when changes not committed are
// in its way.
func (r *Repo) ApplyStash(name string) error {
	_, err := r.run("stash", "apply", "--index", "--quiet", name)
	if err != nil && !r.unmerged() {
		// What was staged cannot always be staged again.
		_, err = r.run("stash", "apply", "--quiet", name)
	}
	if err != nil && r.unmerged() {
		// It applied, with conflicts left in the files to resolve.
		return ErrConflicts
	}
	return err
}

// unmerged reports whether files are in conflict.
func (r *Repo) unmerged() bool {
	out, _ := r.run("diff", "--name-only", "--diff-filter=U")
	return strings.TrimSpace(string(out)) != ""
}

// PopStash brings a stash back and, when that went well, drops it: with
// conflicts the stash is kept, and the error is ErrConflicts.
func (r *Repo) PopStash(name string) error {
	if err := r.ApplyStash(name); err != nil {
		return err
	}
	return r.DropStash(name)
}

// DropStash deletes a stash.
func (r *Repo) DropStash(name string) error {
	_, err := r.run("stash", "drop", "--quiet", name)
	return err
}
