package app

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"syscall"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// What is not a failure: an operation the user gave up, and one the app
// would not begin, or that stopped for the user to go on.
var notFailures = []error{
	context.Canceled,
	git.ErrNoRemote, git.ErrDetached, git.ErrNoUpstream, git.ErrDiverged, git.ErrOtherName,
	git.ErrUnderWay, git.ErrConflicts, git.ErrExists,
}

// entryOf is what the log keeps of an error, and whether it is a
// failure at all. said is the failure in a line, as the user was told
// it; without one it is the first line of the error.
func entryOf(kind, repo string, err error, said string) (applog.Entry, bool) {
	if err == nil {
		return applog.Entry{}, false
	}
	for _, not := range notFailures {
		if errors.Is(err, not) {
			return applog.Entry{}, false
		}
	}
	// What the app itself told the user, of something it would not do.
	if _, ok := err.(told); ok {
		return applog.Entry{}, false
	}
	e := applog.Entry{Kind: kind, Repo: repo, Summary: said, Detail: err.Error()}
	if e.Summary == "" {
		e.Summary = e.Detail
	}
	e.Summary, _, _ = strings.Cut(strings.TrimSpace(e.Summary), "\n")
	if len(e.Summary) > 200 {
		e.Summary = strings.ToValidUTF8(e.Summary[:200], "") + "…"
	}
	var cmd *git.Error
	if errors.As(err, &cmd) {
		e.Command, e.Code, e.Took = cmd.Command(), cmd.Code, cmd.Took.Milliseconds()
	}
	return e, true
}

// failed keeps in the log of the app what failed in this repository;
// said is the failure as the user was told it, "" for what the error
// says. It is safe from any goroutine.
func (a *App) failed(kind string, err error, said string) {
	if a.Log == nil {
		return
	}
	repo := ""
	if a.repo != nil {
		repo = a.repo.Dir
	}
	if e, ok := entryOf(kind, repo, err, said); ok {
		a.Log.Add(e)
	}
}

// saying keeps a failure in the log and returns what it says, for where
// the user is told the error as it is.
func (a *App) saying(kind string, err error) string {
	a.failed(kind, err, "")
	if diskFull(err) {
		return locales.DiskFull()
	}
	return err.Error()
}

// diskFull reports whether an error is the system saying that a disk has
// no room left.
func diskFull(err error) bool {
	var no syscall.Errno
	if !errors.As(err, &no) {
		return false
	}
	if runtime.GOOS == "windows" && (no == 112 || no == 39) { // ERROR_DISK_FULL, ERROR_HANDLE_DISK_FULL
		return true
	}
	return no == syscall.ENOSPC
}

// failed keeps in the log what failed outside any repository.
func (s *Shell) failed(kind string, err error, said string) {
	if e, ok := entryOf(kind, "", err, said); ok && s.Log != nil {
		s.Log.Add(e)
	}
}

// NotSaved keeps in the log that the settings could not be saved: the
// user sees them changed, and would not know they are lost otherwise.
func (s *Shell) NotSaved(err error) {
	s.failed(applog.Config, err, locales.LogNotSaved())
}

// kindOf is the kind of failure of an operation, by what the app calls
// it.
func kindOf(operation string) string {
	switch {
	case operation == "fetch":
		return applog.Fetch
	case strings.Contains(operation, "push"):
		return applog.Push
	}
	return applog.Git
}

// forgeFailed keeps in the log that a host did not do what it was asked,
// and says why in the user's words.
func (a *App) forgeFailed(err error) string {
	said := a.forgeError(err)
	a.failed(applog.Forge, err, said)
	return said
}

// aiReason is why a model did not answer, as the log names it.
func aiReason(err error) string {
	switch {
	case errors.Is(err, ai.ErrKey):
		return "key"
	case errors.Is(err, ai.ErrQuota):
		return "quota"
	case errors.Is(err, ai.ErrLarge):
		return "large"
	case errors.Is(err, ai.ErrBusy):
		return "busy"
	case errors.Is(err, ai.ErrSilent):
		return "silent"
	case errors.Is(err, ai.ErrModel):
		return "model"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	var said *ai.Error
	if errors.As(err, &said) {
		return "refused"
	}
	return "network"
}

// vendorAt names who answers at an address: one of those the app
// offers, or the host of an address the user gave.
func vendorAt(base string) string {
	for _, v := range ai.Vendors {
		if v.Base != "" && v.Base == base {
			return v.ID
		}
	}
	rest := base
	if _, after, ok := strings.Cut(base, "://"); ok {
		rest = after
	}
	host, _, _ := strings.Cut(rest, "/")
	return host
}
