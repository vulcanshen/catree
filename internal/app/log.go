package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/vulcanshen/catree/internal/ai"
	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/git"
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
	return err.Error()
}

// failed keeps in the log what failed outside any repository.
func (s *Shell) failed(kind string, err error, said string) {
	if e, ok := entryOf(kind, "", err, said); ok && s.Log != nil {
		s.Log.Add(e)
	}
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

// ask asks a model, and keeps in the log that it did not answer: who
// was asked, for which model, and why. It is called off the UI thread.
func (a *App) ask(ctx context.Context, q ai.Question, sofar func(string)) (string, error) {
	began := time.Now()
	text, err := a.AI.Ask(ctx, q, sofar)
	// Given up by the user: no failure.
	if err == nil || ctx.Err() != nil || a.Log == nil {
		return text, err
	}
	e, ok := entryOf(applog.AI, "", err, "")
	if !ok {
		return text, err
	}
	if a.repo != nil {
		e.Repo = a.repo.Dir
	}
	e.Vendor, e.Model, e.Reason, e.Took = vendorAt(q.Base), q.Model, aiReason(err), time.Since(began).Milliseconds()
	e.Summary = e.Vendor + ": " + aiError(err)
	var said *ai.Error
	if errors.As(err, &said) {
		e.Code = said.Status
	}
	a.Log.Add(e)
	return text, err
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
