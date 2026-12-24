package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// What a Todo does with its commit.
const (
	Keep   = "pick"
	Reword = "reword" // keep it, with another message
	Squash = "squash" // make it one with the commit before it, with both messages
	Fixup  = "fixup"  // the same, with the message of the one before alone
	Drop   = "drop"
)

// A Todo is a commit of a Rework and what becomes of it.
type Todo struct {
	Action  string
	Hash    string
	Message string // the new message, for Reword
}

// quote writes a path for a shell, which git runs its editors and the
// commands of a rebase with, on Windows too.
func quote(path string) string {
	return "'" + strings.ReplaceAll(filepath.ToSlash(path), "'", `'\''`) + "'"
}

// Rework makes again the commits after base, all of the branch when base
// is "", as the todos say, which list them from the oldest: in that
// order, and each kept, reworded, joined to the one before or left out.
// Changes not committed are put aside and brought back. It stops at a
// commit that conflicts, as Rebase does, for ContinueRebase to go on
// from. With an operation under way it begins nothing, as Rebase, and
// what a rebase stopped halfway has still to read is left there.
func (r *Repo) Rework(base string, todos []Todo) error {
	if p := r.Progress(); p.Kind != "" {
		return ErrUnderWay
	}
	gitDir, err := r.Git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	// What the rebase reads, which it may need again after it stopped:
	// kept until the next one.
	dir := filepath.Join(gitDir, "catree-rework")
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var list strings.Builder
	for i, todo := range todos {
		switch todo.Action {
		case Reword:
			message := filepath.Join(dir, fmt.Sprintf("message-%d", i))
			if err := os.WriteFile(message, []byte(todo.Message), 0o644); err != nil {
				return err
			}
			// The message goes to the commit picked: one that came to
			// nothing, at conflicts resolved to what was there, leaves the
			// one before it at the tip, which is not to be told so.
			before := quote(filepath.Join(dir, fmt.Sprintf("before-%d", i)))
			fmt.Fprintf(&list, "exec git rev-parse -q --verify HEAD >%s || true\n", before)
			fmt.Fprintf(&list, "pick %s\n", todo.Hash)
			fmt.Fprintf(&list, "exec test \"$(git rev-parse -q --verify HEAD)\" = \"$(cat %s)\" || git commit -q --amend --no-verify -F %s\n", before, quote(message))
		// One left out is said to be: missing from the list, git may
		// take it for forgotten, and refuse.
		case Keep, Squash, Fixup, Drop:
			fmt.Fprintf(&list, "%s %s\n", todo.Action, todo.Hash)
		default:
			return fmt.Errorf("git: no such action as %q", todo.Action)
		}
	}
	todo := filepath.Join(dir, "todo")
	if err := os.WriteFile(todo, []byte(list.String()), 0o644); err != nil {
		return err
	}
	args := []string{"rebase", "--quiet", "--interactive", "--autostash"}
	if base == "" {
		args = append(args, "--root")
	} else {
		args = append(args, base)
	}
	cmd := r.unattended(args...)
	// Git gives the editor of the list its file: the list made here
	// replaces what it holds.
	cmd.Env = append(cmd.Env, "GIT_SEQUENCE_EDITOR=cp "+quote(todo))
	_, err = output(cmd, "rebase")
	return r.rebaseStopped(err)
}

// Patch returns what a commit changes, as a diff, without its message.
func (r *Repo) Patch(hash string) string {
	out, _ := r.run("show", "--no-color", "--no-ext-diff", "--format=", hash)
	return string(out)
}

// Body returns the message of a commit after its first line.
func (r *Repo) Body(hash string) string {
	out, _ := r.Git("log", "-1", "--format=%b", hash)
	return out
}
