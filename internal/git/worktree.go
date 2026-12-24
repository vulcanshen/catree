package git

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A StatusEntry is a file that differs between HEAD, the index and the
// work tree.
type StatusEntry struct {
	Path    string
	OldPath string // before a rename, staged
	// Staged is how the index differs from HEAD, and Unstaged how the work
	// tree differs from the index, as git's status letters: M, A, D, R, C,
	// T, ? for an untracked file and U for a conflict; 0 for no difference.
	Staged, Unstaged byte
}

// Status lists the files with changes not yet committed, by path.
func (r *Repo) Status() ([]StatusEntry, error) {
	out, err := r.run("status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	letter := func(b byte) byte {
		if b == '.' {
			return 0
		}
		return b
	}
	var entries []StatusEntry
	recs := strings.Split(string(out), "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if len(rec) < 3 {
			continue
		}
		switch rec[0] {
		case '1': // 1 XY sub mH mI mW hH hI path
			f := strings.SplitN(rec, " ", 9)
			if len(f) == 9 {
				entries = append(entries, StatusEntry{Path: f[8], Staged: letter(f[1][0]), Unstaged: letter(f[1][1])})
			}
		case '2': // 2 XY sub mH mI mW hH hI Xscore path, then the old path
			f := strings.SplitN(rec, " ", 10)
			if len(f) == 10 && i+1 < len(recs) {
				i++
				entries = append(entries, StatusEntry{Path: f[9], OldPath: recs[i], Staged: letter(f[1][0]), Unstaged: letter(f[1][1])})
			}
		case 'u': // u XY sub m1 m2 m3 mW h1 h2 h3 path
			if f := strings.SplitN(rec, " ", 11); len(f) == 11 {
				entries = append(entries, StatusEntry{Path: f[10], Unstaged: 'U'})
			}
		case '?':
			entries = append(entries, StatusEntry{Path: rec[2:], Unstaged: '?'})
		}
	}
	return entries, nil
}

// Head returns the commit checked out, "" in a repository without commits.
func (r *Repo) Head() string {
	out, err := r.run("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Stage puts the files' changes in the index, their deletions too.
func (r *Repo) Stage(paths ...string) error {
	_, err := r.run(append([]string{"add", "-A", "--"}, Literal(paths...)...)...)
	return err
}

// StageAll stages every change of the work tree.
func (r *Repo) StageAll() error {
	_, err := r.run("add", "-A")
	return err
}

// Unstage takes the files' changes out of the index, leaving the work
// tree as it is.
func (r *Repo) Unstage(paths ...string) error { return r.unstage(Literal(paths...)...) }

func (r *Repo) unstage(paths ...string) error {
	if r.Head() == "" { // nothing to go back to: the index forgets them
		_, err := r.run(append([]string{"rm", "-r", "-q", "--cached", "--"}, paths...)...)
		return err
	}
	_, err := r.run(append([]string{"restore", "--staged", "--"}, paths...)...)
	return err
}

// UnstageAll takes everything out of the index. The files in conflict
// are not in it to take out: reset with the others, they would be
// resolved to what was there, and a merge committed without the other
// side.
func (r *Repo) UnstageAll() error {
	if !r.unmerged() {
		return r.unstage(".")
	}
	// Each name on its own: of a file renamed, the old and the new.
	out, err := r.run("diff", "--cached", "--name-only", "--no-renames", "-z", "--diff-filter=u")
	if err != nil {
		return err
	}
	paths := strings.FieldsFunc(string(out), func(c rune) bool { return c == 0 })
	// A few at a time: a command is only so long.
	for len(paths) > 0 {
		n := min(len(paths), 200)
		if err := r.Unstage(paths[:n]...); err != nil {
			return err
		}
		paths = paths[n:]
	}
	return nil
}

// Commit commits what is staged. Hooks run as they do on the command
// line; when one stops the commit, the error says what it printed.
func (r *Repo) Commit(message string) error {
	cmd := r.command("commit", "-q", "-F", "-")
	cmd.Stdin = strings.NewReader(message)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

// WorkFile returns a file's text in the work tree, and whether it is
// binary, in which case the text is empty.
func (r *Repo) WorkFile(path string) (text string, binary bool, err error) {
	out, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(path)))
	if err != nil {
		return "", false, err
	}
	if bytes.IndexByte(out[:min(len(out), 8000)], 0) >= 0 {
		return "", true, nil
	}
	return string(out), false, nil
}

// IndexFile returns a file's text as staged.
func (r *Repo) IndexFile(path string) (text string, binary bool, err error) {
	return r.File("", path)
}

// WriteWorkFile writes a file of the work tree, which exists, keeping
// its permissions.
func (r *Repo) WriteWorkFile(path, text string) error {
	full := filepath.Join(r.Dir, filepath.FromSlash(path))
	info, err := os.Stat(full)
	if err != nil {
		return err
	}
	return os.WriteFile(full, []byte(text), info.Mode().Perm())
}

// LastMessage is the message of the commit checked out.
// StagedDiff returns what is staged, as git tells a change.
func (r *Repo) StagedDiff() (string, error) {
	out, err := r.run("diff", "--cached", "--no-color", "--no-ext-diff")
	return string(out), err
}

// Since returns what a branch brings since it left another: the messages
// of its commits, the newest first, and what they change together. Each
// is the remote's when the remote has it, which is what a request to
// merge is between.
func (r *Repo) Since(base, branch string) (messages []string, diff string, err error) {
	at := func(name string) string {
		for _, ref := range []string{"refs/remotes/origin/" + name, "refs/heads/" + name} {
			if _, err := r.run("rev-parse", "--verify", "--quiet", ref); err == nil {
				return ref
			}
		}
		return name
	}
	from, to := at(base), at(branch)
	// A branch not pushed yet is the repository's own.
	if _, err := r.run("rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		to = "refs/heads/" + branch
	}
	out, err := r.run("log", "--format=%B%x00", from+".."+to)
	if err != nil {
		return nil, "", err
	}
	for _, m := range strings.Split(string(out), "\x00") {
		if m = strings.TrimSpace(m); m != "" {
			messages = append(messages, m)
		}
	}
	out, err = r.run("diff", "--no-color", "--no-ext-diff", from+"..."+to)
	return messages, string(out), err
}

// Uncommitted returns what is not committed, staged or not, as a diff
// from the commit checked out. Files git does not track yet are not in
// it.
func (r *Repo) Uncommitted() (string, error) {
	out, err := r.run("diff", "--no-color", "--no-ext-diff", "HEAD")
	return string(out), err
}

// Changes returns what makes one commit of another, as a diff, its paths
// after a/ and b/ whatever the user has git put before them: it is read
// for them.
func (r *Repo) Changes(from, to string) (string, error) {
	out, err := r.run("diff", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/", "-M", from, to)
	return string(out), err
}

// Messages returns the messages of the last commits, n at most, the
// newest first.
func (r *Repo) Messages(n int) []string {
	out, err := r.run("log", "-n", strconv.Itoa(n), "--format=%B%x00")
	if err != nil {
		return nil
	}
	var messages []string
	for _, m := range strings.Split(string(out), "\x00") {
		if m = strings.TrimSpace(m); m != "" {
			messages = append(messages, m)
		}
	}
	return messages
}

func (r *Repo) LastMessage() string {
	out, _ := r.Git("log", "-1", "--format=%B")
	return out
}

// Amend replaces the commit checked out with one that has the message
// and, unless only the message changes, what is staged too. Hooks run as
// for a commit.
func (r *Repo) Amend(message string, messageOnly bool) error {
	args := []string{"commit", "-q", "--amend", "-F", "-"}
	if messageOnly {
		args = append(args, "--only")
	}
	cmd := r.command(args...)
	cmd.Stdin = strings.NewReader(message)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

// StageText puts a text in the index as the file's content, leaving the
// work tree alone: what is staged of a file is then any part of its
// changes. The file's filters apply, as when it is added.
func (r *Repo) StageText(path, text string) error {
	mode := "100644"
	if out, err := r.Git("ls-files", "-s", "--", ":(literal)"+path); err == nil && out != "" {
		mode, _, _ = strings.Cut(out, " ")
	}
	cmd := r.command("hash-object", "-w", "--path="+path, "--stdin")
	cmd.Stdin = strings.NewReader(text)
	out, err := output(cmd, "hash-object")
	if err != nil {
		return err
	}
	_, err = r.run("update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(string(out))+","+path)
	return err
}
