package forge

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A Suggestion is lines of what a request brings, written as somebody
// would have them: the host can make them so, or the app for it.
type Suggestion struct {
	// ID is what GitLab names it by. GitHub has no name for one, and
	// leaves it "".
	ID       string
	From, To int      // the lines of the file it would replace, from 1
	Lines    []string // what it would put there: none takes the lines away
	Applied  bool
	// Able: it can still be made, as far as the host tells.
	Able bool
}

// suggested reads what a comment of GitHub's suggests of the lines it is
// on: GitHub keeps it in what was written, between fences, and nowhere
// else.
func suggested(body string, from, to int, able bool) []Suggestion {
	var found []Suggestion
	var lines []string
	fence := ""
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		mark := strings.TrimSpace(line)
		switch {
		case fence == "":
			// As many backticks as it takes to hold those of the lines.
			ticks := mark[:len(mark)-len(strings.TrimLeft(mark, "`"))]
			if len(ticks) >= 3 && strings.HasPrefix(mark[len(ticks):], "suggestion") {
				fence, lines = ticks, nil
			}
		case mark == fence:
			fence = ""
			found = append(found, Suggestion{From: from, To: to, Lines: lines, Able: able})
		default:
			lines = append(lines, line)
		}
	}
	return found
}

// moved is how often, and how long apart, a host is asked whether a
// request has the commit just made on its branch.
var movedTries, movedEvery = 20, 500 * time.Millisecond

// moved waits for a request to have another commit than the one it had:
// the hosts take a commit on a branch at once, and tell the requests of
// the branch a moment later. It waits no longer than a few seconds, and
// not at all once the host does not answer.
func moved(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail) {
	address, field := fmt.Sprintf("%s/repos/%s/pulls/%d", repo.api(), repo.Path(), d.Number), "head"
	if repo.Kind == GitLab {
		address, field = fmt.Sprintf("%s/projects/%s/merge_requests/%d", repo.api(), url.PathEscape(repo.Path()), d.Number), ""
	}
	for range movedTries {
		var got struct {
			SHA  string `json:"sha"`
			Head struct {
				SHA string `json:"sha"`
			} `json:"head"`
		}
		if call(ctx, client, http.MethodGet, address, token, nil, &got) != nil {
			return
		}
		now := got.SHA
		if field == "head" {
			now = got.Head.SHA
		}
		if now != d.Head {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(movedEvery):
		}
	}
}

// Apply makes the lines of a request what somebody suggested, in a
// commit on its branch, as the account the token is of, and returns
// once the request has the commit. GitLab does it when asked; GitHub
// has nothing to ask, and is given the file with the lines changed.
// credit is who suggested them, by the name of their account, to be
// written in GitHub's commit as having made it too, as GitHub's own
// pages do, and "" for nobody; GitLab writes its commit as it is set to.
func Apply(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, path string, s Suggestion, credit string) error {
	if repo.Kind == GitLab {
		if err := call(ctx, client, http.MethodPut, repo.api()+"/suggestions/"+url.PathEscape(s.ID)+"/apply", token, struct{}{}, nil); err != nil {
			return err
		}
		moved(ctx, client, repo, token, d)
		return nil
	}
	if d.Source == "" {
		return &ErrNotAllowed{Why: "the repository of the branch is gone"}
	}
	parts := strings.Split(path, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	address := fmt.Sprintf("%s/repos/%s/contents/%s", repo.api(), d.Source, strings.Join(parts, "/"))
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		SHA      string `json:"sha"`
	}
	if err := call(ctx, client, http.MethodGet, address+"?ref="+url.QueryEscape(d.Head), token, nil, &file); err != nil {
		return err
	}
	if file.Encoding != "base64" {
		return &ErrNotAllowed{Why: "the file is too large to change from here"}
	}
	data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	if s.From < 1 || s.To < s.From || s.To > len(lines) {
		return &ErrNotAllowed{Why: "the lines are no longer there"}
	}
	put := slices.Clone(s.Lines)
	if strings.HasSuffix(lines[s.To-1], "\r") {
		// A file whose lines end as Windows ends them keeps them so.
		for i := range put {
			put[i] += "\r"
		}
	}
	lines = slices.Replace(lines, s.From-1, s.To, put...)
	// The file as it was read is named with it: changed since on the
	// branch, GitHub refuses rather than write over what it has become.
	message := "Apply suggestion from code review"
	if credit != "" {
		// By the address GitHub keeps for an account, which tells nobody
		// one of their own. Without it nobody is named: the lines are
		// what was asked for.
		var who struct {
			ID    int    `json:"id"`
			Login string `json:"login"`
		}
		if call(ctx, client, http.MethodGet, repo.api()+"/users/"+url.PathEscape(credit), token, nil, &who) == nil && who.ID != 0 && who.Login != "" {
			message += fmt.Sprintf("\n\nCo-authored-by: %s <%d+%s@users.noreply.github.com>", who.Login, who.ID, who.Login)
		}
	}
	if err := call(ctx, client, http.MethodPut, address, token, map[string]string{
		"message": message,
		"content": base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n"))),
		"sha":     file.SHA,
		"branch":  d.Branch,
	}, nil); err != nil {
		return err
	}
	moved(ctx, client, repo, token, d)
	return nil
}
