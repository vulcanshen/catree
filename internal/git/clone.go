package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// A Cred is what lets git in at a host over http or https, for the user:
// a name and a password, which for the hosts of repositories is a token.
type Cred struct {
	Origin   string // https://github.com, or http://10.0.0.5:8080
	User     string
	Password string
}

// The helper git asks for a name and a password, which reads them from
// its environment: they are in no file and on no command line.
const credHelper = `!f() { test "$1" = get && printf 'username=%%s\npassword=%%s\n' "$CATREE_USER_%d" "$CATREE_PASSWORD_%d"; }; f`

// withCreds returns an environment in which git, asked for a name and a
// password at one of the origins, gives those of creds, and asks nothing
// else for them: not a helper of the user's, nor the user at a terminal.
// Elsewhere it does as it is configured.
func withCreds(env []string, creds []Cred) []string {
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	n := 0
	set := func(key, value string) {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, value))
		n++
	}
	for i, c := range creds {
		if c.Origin == "" || c.Password == "" {
			continue
		}
		key := "credential." + c.Origin + ".helper"
		set(key, "") // those configured before, for this origin, are not asked
		set(key, fmt.Sprintf(credHelper, i, i))
		env = append(env, fmt.Sprintf("CATREE_USER_%d=%s", i, c.User), fmt.Sprintf("CATREE_PASSWORD_%d=%s", i, c.Password))
	}
	if n > 0 {
		env = append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", n))
	}
	return env
}

// Why a clone did not begin, or end.
var (
	// ErrAuth: the host wants a name and a password it was not given, or
	// does not take those it was.
	ErrAuth = errors.New("the host wants the user to sign in")
	// ErrNoRepo: there is no repository at the address, for who asks.
	ErrNoRepo = errors.New("no repository at this address")
	// ErrLeft: a clone was given up, and what it had made by then could
	// not be removed.
	ErrLeft = errors.New("what the clone made could not be removed")
	// ErrExists: the directory to clone into is there and not empty.
	ErrExists = errors.New("the directory exists and is not empty")
)

// Clone copies the repository at an address into a directory, which it
// makes: git's clone. Progress is told what git says of how far it is,
// a line at a time. Ending ctx gives up, and what was copied is removed,
// as git does when it fails.
func Clone(ctx context.Context, address, dir string, creds []Cred, progress func(string)) error {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) > 0 {
		return ErrExists
	}
	// The directory is there, empty, or is not there and is git's to
	// make. One that could not be read is neither, and is left alone.
	was, made := err == nil, os.IsNotExist(err)
	cmd := exec.CommandContext(ctx, bundled.Git(), "clone", "--progress", "--", address, dir)
	// Given up, the git that does the work is ended with the one that
	// started it.
	cmd.Cancel = func() error { return bundled.Stop(cmd) }
	cmd.Env = withCreds(bundled.Environ(), creds)
	bundled.Quiet(cmd)
	all, err := follow(cmd, progress)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		// Git was ended at once, and removed nothing: what it made is
		// removed here. The directory, when it made that; in one that
		// was there empty, only what git keeps of a repository, which it
		// makes first and fills last: what else is in it by now may be
		// the user's, put there meanwhile. In one not known to have been
		// empty, nothing.
		var left error
		if made {
			left = removed(func() error { return os.RemoveAll(dir) })
		} else if was {
			left = uncloned(dir)
		}
		if left != nil {
			return fmt.Errorf("%w: %v", ErrLeft, left)
		}
		return ctx.Err()
	}
	switch low := strings.ToLower(all); {
	case strings.Contains(low, "authentication failed"), strings.Contains(low, "could not read username"),
		strings.Contains(low, "could not read password"), strings.Contains(low, "permission denied"),
		strings.Contains(low, "terminal prompts disabled"), strings.Contains(low, "http basic: access denied"):
		return ErrAuth
	case strings.Contains(low, "not found"), strings.Contains(low, "does not appear to be a git repository"),
		strings.Contains(low, "does not exist"):
		return ErrNoRepo
	case all != "":
		return errors.New(all)
	}
	return err
}

// follow runs a git command that tells how far it is, as those that talk
// to a remote do with --progress, and tells progress each line of that.
// It returns the rest of what git said, which is why it failed when it
// did. Git writes over its line of progress with a carriage return: each
// is a line here.
func follow(cmd *exec.Cmd, progress func(string)) (said string, err error) {
	return followHeard(cmd, progress, nil)
}

// howFar reports whether a line of git's tells how far it is, and not
// why it failed.
func howFar(line string) bool {
	return counted.MatchString(line) || strings.HasPrefix(line, "Cloning into")
}

// How git writes how far it is: what it does, then "45% (9/20)". A
// percent sign alone is in what it complains of too, as in an address.
var counted = regexp.MustCompile(`: +\d+% \(\d+/\d+\)`)

// followHeard is follow, telling heard each time git says anything at
// all: for who gives up on one that has gone silent.
func followHeard(cmd *exec.Cmd, progress func(string), heard func()) (said string, err error) {
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	if heard != nil {
		heard() // started
	}
	var lines []string
	scan := bufio.NewScanner(stderr)
	scan.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if heard != nil {
			heard()
		}
		if line == "" {
			continue
		}
		if howFar(line) {
			if progress != nil {
				progress(line)
			}
			continue
		}
		lines = append(lines, line)
	}
	io.Copy(io.Discard, stderr)
	return strings.Join(lines, "\n"), cmd.Wait()
}

// uncloned removes from a directory what a clone into it made: the files
// it checked out, which are those of the commit it was at, the
// directories they left empty, and what git keeps of the repository.
// What else is in the directory stays, and nothing out of it is reached:
// not through a link in it, and not by asking a repository it is in.
func uncloned(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	// A repository of its own, or nothing was made: asked here without
	// one, git would tell the files of a repository the directory is in.
	if info, err := root.Lstat(".git"); err != nil || !info.IsDir() {
		return nil
	}
	cmd := exec.Command(bundled.Git(), "--git-dir", filepath.Join(dir, ".git"), "ls-tree", "-r", "-z", "--name-only", "HEAD")
	cmd.Env = bundled.Environ()
	bundled.Quiet(cmd)
	// With no commit to be at yet, nothing was checked out.
	out, _ := cmd.Output()
	// The files first, while git's own record of which they are is
	// there: all of them again when one could not be removed.
	left := removed(func() error {
		var failed error
		for _, name := range strings.Split(string(out), "\x00") {
			name = filepath.Clean(filepath.FromSlash(name))
			if name == "." || !filepath.IsLocal(name) {
				continue
			}
			if err := root.Remove(name); err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					failed = err
				}
				continue
			}
			// The directories it was alone in: one that holds something
			// else is not removed, and ends the way up.
			for up := filepath.Dir(name); up != "." && root.Remove(up) == nil; up = filepath.Dir(up) {
			}
		}
		return failed
	})
	// What git keeps, whether or not all of them went: one of them
	// that stays may be the user's by now, in the place of git's.
	if err := removed(func() error { return root.RemoveAll(".git") }); err != nil {
		return err
	}
	return left
}

// removed tries a removal again for a while when it fails: on Windows,
// what a program that was just ended had open cannot be removed until
// the system has let go of it, which is a moment later.
func removed(remove func() error) error {
	var err error
	for i := range 10 {
		if i > 0 {
			time.Sleep(removeAgain)
		}
		if err = remove(); err == nil {
			return nil
		}
	}
	return err
}

// How long after a removal that failed it is tried again.
var removeAgain = 200 * time.Millisecond
