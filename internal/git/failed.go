package git

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// An Error is a command of git that failed, for who wants more of it
// than what git said: it reads as the errors of this package always did,
// "git push: " and what git complained of.
type Error struct {
	// Args is the command, without the git nor what every command of a
	// repository is given before its own.
	Args []string
	// Code is what the command ended with, -1 when it did not end by
	// itself.
	Code int
	// Took is how long it ran.
	Took time.Duration

	said string
	err  error
}

func (e *Error) Error() string { return e.said }
func (e *Error) Unwrap() error { return e.err }

// Command is the command as one would type it.
func (e *Error) Command() string { return "git " + strings.Join(e.Args, " ") }

// failed is the error of a command that failed, which reads as said; it
// began at began.
func failed(cmd *exec.Cmd, began time.Time, said string, err error) error {
	args := cmd.Args
	if len(args) > 0 {
		args = args[1:]
	}
	// What command gives every command of a repository.
	if n := 2 + len(always); len(args) >= n && args[0] == "-C" && slices.Equal(args[2:n], always) {
		args = args[n:]
	}
	e := &Error{Args: append([]string(nil), args...), Code: -1, Took: time.Since(began), said: said, err: err}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		e.Code = exit.ExitCode()
	}
	return e
}
