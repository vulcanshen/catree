package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// A LineComment is what somebody wrote on a line of what a request
// changes: in a file, on a line of it as the request leaves it, or, with
// Old, as it was before.
type LineComment struct {
	// Thread names the talk on the line it is part of: what an answer is
	// sent to.
	Thread string
	Path   string
	Line   int // from 1; 0 when the host no longer places it on a line
	Old    bool
	Author string
	Avatar string
	Body   string
	When   time.Time
}

// A Place is a line of what a request changes, to write on. OldLine is
// the line of the file as it was that the line stands for, 0 when the
// request added it; Line is 0 for a line the request takes away.
type Place struct {
	Path, OldPath string
	Line, OldLine int
}

// LineComments returns what was written on the lines of what a request
// changes, the oldest first.
func LineComments(ctx context.Context, client *http.Client, repo Repo, token string, number int) ([]LineComment, error) {
	var said []LineComment
	if repo.Kind == GitLab {
		var talks []struct {
			ID    string `json:"id"`
			Notes []struct {
				Body   string    `json:"body"`
				System bool      `json:"system"`
				When   time.Time `json:"created_at"`
				Author struct {
					Username string `json:"username"`
					Avatar   string `json:"avatar_url"`
				} `json:"author"`
				Position *struct {
					NewPath string `json:"new_path"`
					OldPath string `json:"old_path"`
					NewLine int    `json:"new_line"`
					OldLine int    `json:"old_line"`
				} `json:"position"`
			} `json:"notes"`
		}
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d/discussions?per_page=100", repo.api(), url.PathEscape(repo.Path()), number)
		if err := call(ctx, client, http.MethodGet, address, token, nil, &talks); err != nil {
			return nil, err
		}
		for _, talk := range talks {
			// Where the first of a talk is, the answers to it are.
			if len(talk.Notes) == 0 || talk.Notes[0].Position == nil {
				continue
			}
			at := talk.Notes[0].Position
			for _, n := range talk.Notes {
				if n.System {
					continue
				}
				c := LineComment{Thread: talk.ID, Path: at.NewPath, Line: at.NewLine, Author: n.Author.Username, Avatar: n.Author.Avatar, Body: n.Body, When: n.When}
				if at.NewLine == 0 {
					c.Path, c.Line, c.Old = at.OldPath, at.OldLine, true
				}
				said = append(said, c)
			}
		}
		return said, nil
	}
	var found []struct {
		ID      int       `json:"id"`
		ReplyTo int       `json:"in_reply_to_id"`
		Path    string    `json:"path"`
		Line    int       `json:"line"`
		Side    string    `json:"side"`
		Body    string    `json:"body"`
		When    time.Time `json:"created_at"`
		User    struct {
			Login  string `json:"login"`
			Avatar string `json:"avatar_url"`
		} `json:"user"`
	}
	address := fmt.Sprintf("%s/repos/%s/pulls/%d/comments?per_page=100", repo.api(), repo.Path(), number)
	if err := call(ctx, client, http.MethodGet, address, token, nil, &found); err != nil {
		return nil, err
	}
	for _, c := range found {
		thread := c.ID
		if c.ReplyTo != 0 {
			thread = c.ReplyTo
		}
		said = append(said, LineComment{Thread: strconv.Itoa(thread), Path: c.Path, Line: c.Line, Old: c.Side == "LEFT",
			Author: c.User.Login, Avatar: c.User.Avatar, Body: c.Body, When: c.When})
	}
	slices.SortStableFunc(said, func(a, b LineComment) int { return a.When.Compare(b.When) })
	return said, nil
}

// SayOnLine writes on a line of what a request changes, as the account
// the token is of: at a place, or, with a thread, in answer to what was
// written there.
func SayOnLine(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, at Place, thread, body string) error {
	if repo.Kind == GitLab {
		base := fmt.Sprintf("%s/projects/%s/merge_requests/%d", repo.api(), url.PathEscape(repo.Path()), d.Number)
		if thread != "" {
			return call(ctx, client, http.MethodPost, base+"/discussions/"+url.PathEscape(thread)+"/notes", token, map[string]string{"body": body}, nil)
		}
		// The line is told between the commits GitLab compares, which it
		// says with the request.
		var mr struct {
			Refs struct {
				Base  string `json:"base_sha"`
				Start string `json:"start_sha"`
				Head  string `json:"head_sha"`
			} `json:"diff_refs"`
		}
		if err := call(ctx, client, http.MethodGet, base, token, nil, &mr); err != nil {
			return err
		}
		old := at.OldPath
		if old == "" {
			old = at.Path
		}
		position := map[string]any{"position_type": "text", "base_sha": mr.Refs.Base, "start_sha": mr.Refs.Start, "head_sha": mr.Refs.Head,
			"new_path": at.Path, "old_path": old}
		if at.Line > 0 {
			position["new_line"] = at.Line
		}
		if at.OldLine > 0 {
			position["old_line"] = at.OldLine
		}
		return call(ctx, client, http.MethodPost, base+"/discussions", token, map[string]any{"body": body, "position": position}, nil)
	}
	base := fmt.Sprintf("%s/repos/%s/pulls/%d/comments", repo.api(), repo.Path(), d.Number)
	if thread != "" {
		return call(ctx, client, http.MethodPost, base+"/"+url.PathEscape(thread)+"/replies", token, map[string]string{"body": body}, nil)
	}
	send := map[string]any{"body": body, "commit_id": d.Head, "path": at.Path, "line": at.Line, "side": "RIGHT"}
	if at.Line == 0 {
		send["line"], send["side"] = at.OldLine, "LEFT"
	}
	return call(ctx, client, http.MethodPost, base, token, send, nil)
}
