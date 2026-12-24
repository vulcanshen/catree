package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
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
	// From is the first of the lines it is on, when it is on several
	// that end with Line, and 0 on one.
	From int
	Old  bool
	// Outdated: the line it was written on has changed since, and Line
	// is where it was then. Resolved: the talk it is part of was said
	// to be settled.
	Outdated, Resolved bool
	Author             string
	Avatar             string
	Body               string
	When               time.Time
	// Suggestions are the lines it would have otherwise, when it says.
	Suggestions []Suggestion
}

// A Place is a line of what a request changes, to write on. OldLine is
// the line of the file as it was that the line stands for, 0 when the
// request added it; Line is 0 for a line the request takes away. From,
// or OldFrom on the side of what was, is the first of several lines that
// end there, and 0 for one.
type Place struct {
	Path, OldPath string
	Line, OldLine int
	From, OldFrom int
}

// LineComments returns what was written on the lines of what a request
// changes, the oldest first.
func LineComments(ctx context.Context, client *http.Client, repo Repo, token string, number int) ([]LineComment, error) {
	var said []LineComment
	if repo.Kind == GitLab {
		var talks []struct {
			ID    string `json:"id"`
			Notes []struct {
				Body     string    `json:"body"`
				System   bool      `json:"system"`
				Resolved bool      `json:"resolved"`
				When     time.Time `json:"created_at"`
				Author   struct {
					Username string `json:"username"`
					Avatar   string `json:"avatar_url"`
				} `json:"author"`
				Position *struct {
					NewPath string `json:"new_path"`
					OldPath string `json:"old_path"`
					NewLine int    `json:"new_line"`
					OldLine int    `json:"old_line"`
					Head    string `json:"head_sha"`
					Range   *struct {
						Start struct {
							NewLine int `json:"new_line"`
							OldLine int `json:"old_line"`
						} `json:"start"`
					} `json:"line_range"`
				} `json:"position"`
				Suggestions []struct {
					ID      int    `json:"id"`
					From    int    `json:"from_line"`
					To      int    `json:"to_line"`
					Able    bool   `json:"appliable"`
					Applied bool   `json:"applied"`
					Text    string `json:"to_content"`
				} `json:"suggestions"`
			} `json:"notes"`
		}
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d/discussions?per_page=100", repo.api(), url.PathEscape(repo.Path()), number)
		if err := every(ctx, client, address, token, &talks); err != nil {
			return nil, err
		}
		// What was written before the last of what the request brings is
		// on lines that may have changed since: GitLab says which commit
		// each was written at, and the request which is its last.
		var mr struct {
			Refs struct {
				Head string `json:"head_sha"`
			} `json:"diff_refs"`
		}
		call(ctx, client, http.MethodGet, fmt.Sprintf("%s/projects/%s/merge_requests/%d", repo.api(), url.PathEscape(repo.Path()), number), token, nil, &mr)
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
				c := LineComment{Thread: talk.ID, Path: at.NewPath, Line: at.NewLine, Author: n.Author.Username, Avatar: n.Author.Avatar, Body: n.Body, When: n.When,
					Resolved: talk.Notes[0].Resolved, Outdated: mr.Refs.Head != "" && at.Head != "" && at.Head != mr.Refs.Head}
				if at.Range != nil {
					c.From = at.Range.Start.NewLine
				}
				if at.NewLine == 0 {
					c.Path, c.Line, c.Old = at.OldPath, at.OldLine, true
					if at.Range != nil {
						c.From = at.Range.Start.OldLine
					}
				}
				if c.From >= c.Line {
					c.From = 0
				}
				for _, s := range n.Suggestions {
					to := Suggestion{ID: strconv.Itoa(s.ID), From: s.From, To: s.To, Applied: s.Applied, Able: s.Able}
					if s.Text != "" {
						to.Lines = strings.Split(strings.TrimSuffix(s.Text, "\n"), "\n")
					}
					c.Suggestions = append(c.Suggestions, to)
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
		From    int       `json:"start_line"`
		Was     int       `json:"original_line"`
		WasFrom int       `json:"original_start_line"`
		Side    string    `json:"side"`
		Start   string    `json:"start_side"`
		Body    string    `json:"body"`
		When    time.Time `json:"created_at"`
		User    struct {
			Login  string `json:"login"`
			Avatar string `json:"avatar_url"`
		} `json:"user"`
	}
	address := fmt.Sprintf("%s/repos/%s/pulls/%d/comments?per_page=100", repo.api(), repo.Path(), number)
	if err := every(ctx, client, address, token, &found); err != nil {
		return nil, err
	}
	// Which talks are settled is not said with what was written: it is
	// asked apart, and left unsaid when the host does not answer.
	threads, _ := reviewThreads(ctx, client, repo, token, number)
	for _, c := range found {
		thread := c.ID
		if c.ReplyTo != 0 {
			thread = c.ReplyTo
		}
		to := LineComment{Thread: strconv.Itoa(thread), Path: c.Path, Line: c.Line, From: c.From, Old: c.Side == "LEFT",
			Author: c.User.Login, Avatar: c.User.Avatar, Body: c.Body, When: c.When, Resolved: threads[thread].resolved}
		if c.Line == 0 {
			// No longer on a line of what the request brings.
			to.Line, to.From, to.Outdated = c.Was, c.WasFrom, true
		}
		// From a line of the file as it was to one of the file as it is,
		// or the other way: the first is not a line of the file of the
		// last, and it is shown on the last alone.
		across := c.Start != "" && c.Start != c.Side
		if to.From >= to.Line || across {
			to.From = 0
		}
		// Of the lines it is on, while they are as they were: those of
		// what the request brings.
		from := to.From
		if from == 0 {
			from = to.Line
		}
		to.Suggestions = suggested(c.Body, from, to.Line, !to.Old && !to.Outdated && !across)
		said = append(said, to)
	}
	slices.SortStableFunc(said, func(a, b LineComment) int { return a.When.Compare(b.When) })
	return said, nil
}

// graph asks GitHub what its other interface does not answer: a query,
// with what it is about, read into v.
func graph(ctx context.Context, client *http.Client, repo Repo, token, query string, about map[string]any, v any) error {
	address := "https://api.github.com/graphql"
	if repo.Host != "github.com" {
		address = Origin(repo.Host) + "/api/graphql" // GitHub Enterprise
	}
	var got struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := call(ctx, client, http.MethodPost, address, token, map[string]any{"query": query, "variables": about}, &got); err != nil {
		return err
	}
	if len(got.Errors) > 0 {
		return &ErrNotAllowed{Why: got.Errors[0].Message}
	}
	if v == nil || len(got.Data) == 0 {
		return nil
	}
	return json.Unmarshal(got.Data, v)
}

// A reviewThread is a talk on the lines of a request as GitHub names it
// to settle it, and whether it is settled.
type reviewThread struct {
	id       string
	resolved bool
}

// reviewThreads returns the talks on the lines of a request, by the
// number of the first that was written in each.
func reviewThreads(ctx context.Context, client *http.Client, repo Repo, token string, number int) (map[int]reviewThread, error) {
	const query = `query($owner: String!, $name: String!, $number: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { id isResolved comments(first: 1) { nodes { databaseId } } } } } } }`
	threads := map[int]reviewThread{}
	// A hundred at a time, each asked for after where the last ended.
	var after any
	for page := 1; page <= talkPages; page++ {
		var got struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						PageInfo struct {
							More bool   `json:"hasNextPage"`
							End  string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []struct {
							ID         string `json:"id"`
							IsResolved bool   `json:"isResolved"`
							Comments   struct {
								Nodes []struct {
									DatabaseID int `json:"databaseId"`
								} `json:"nodes"`
							} `json:"comments"`
						} `json:"nodes"`
					} `json:"reviewThreads"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		if err := graph(ctx, client, repo, token, query, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number, "after": after}, &got); err != nil {
			// What was read before it is told still.
			return threads, err
		}
		for _, n := range got.Repository.PullRequest.ReviewThreads.Nodes {
			if len(n.Comments.Nodes) > 0 {
				threads[n.Comments.Nodes[0].DatabaseID] = reviewThread{id: n.ID, resolved: n.IsResolved}
			}
		}
		at := got.Repository.PullRequest.ReviewThreads.PageInfo
		if !at.More || at.End == "" {
			break
		}
		after = at.End
	}
	return threads, nil
}

// Resolve says that a talk on the lines of a request is settled, or,
// with resolved false, that it is not after all.
func Resolve(ctx context.Context, client *http.Client, repo Repo, token string, number int, thread string, resolved bool) error {
	if repo.Kind == GitLab {
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d/discussions/%s?resolved=%t", repo.api(), url.PathEscape(repo.Path()), number, url.PathEscape(thread), resolved)
		return call(ctx, client, http.MethodPut, address, token, struct{}{}, nil)
	}
	threads, err := reviewThreads(ctx, client, repo, token, number)
	if err != nil {
		return err
	}
	first, _ := strconv.Atoi(thread)
	at, ok := threads[first]
	if !ok {
		return &ErrNotAllowed{Why: "the host no longer has this thread"}
	}
	query := `mutation($thread: ID!) { resolveReviewThread(input: {threadId: $thread}) { thread { id } } }`
	if !resolved {
		query = `mutation($thread: ID!) { unresolveReviewThread(input: {threadId: $thread}) { thread { id } } }`
	}
	return graph(ctx, client, repo, token, query, map[string]any{"thread": at.id}, nil)
}

// SayOnLine writes on a line of what a request changes, as the account
// the token is of: at a place, or, with a thread, in answer to what was
// written there.
func SayOnLine(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, at Place, thread, body string) error {
	return sayOnLine(ctx, client, repo, token, d, at, thread, body, "")
}

// ErrNoVersion: the host has no more the commit of a request that
// something was written on, and cannot be told which line it is on.
var ErrNoVersion = errors.New("the version of the request this was written on is not there any more")

// sayOnLine is SayOnLine on the commit of the request the place is of:
// "" for the one the request was read at, which other commits may have
// come after.
func sayOnLine(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, at Place, thread, body, head string) error {
	if head == "" {
		head = d.Head
	}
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
		if head != "" && head != mr.Refs.Head {
			// Written before other commits came: between the commits
			// GitLab compared then, which it keeps as a version of the
			// request. Of one it has not, the line is not known to be
			// the same in what the request is at: it is not sent there.
			var versions []struct {
				Head  string `json:"head_commit_sha"`
				Base  string `json:"base_commit_sha"`
				Start string `json:"start_commit_sha"`
			}
			if err := every(ctx, client, base+"/versions?per_page=100", token, &versions); err != nil {
				return err
			}
			i := slices.IndexFunc(versions, func(v struct {
				Head  string `json:"head_commit_sha"`
				Base  string `json:"base_commit_sha"`
				Start string `json:"start_commit_sha"`
			}) bool {
				return v.Head == head
			})
			if i < 0 {
				return fmt.Errorf("%s: %w", repo.Host, ErrNoVersion)
			}
			mr.Refs.Base, mr.Refs.Start, mr.Refs.Head = versions[i].Base, versions[i].Start, versions[i].Head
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
		// On several lines: from the first of them to this one, each on
		// the side it is of.
		switch {
		case at.From > 0:
			position["line_range"] = map[string]any{"start": map[string]any{"type": "new", "new_line": at.From},
				"end": map[string]any{"type": "new", "new_line": at.Line}}
		case at.OldFrom > 0:
			position["line_range"] = map[string]any{"start": map[string]any{"type": "old", "old_line": at.OldFrom},
				"end": map[string]any{"type": "old", "old_line": at.OldLine}}
		}
		return call(ctx, client, http.MethodPost, base+"/discussions", token, map[string]any{"body": body, "position": position}, nil)
	}
	base := fmt.Sprintf("%s/repos/%s/pulls/%d/comments", repo.api(), repo.Path(), d.Number)
	if thread != "" {
		return call(ctx, client, http.MethodPost, base+"/"+url.PathEscape(thread)+"/replies", token, map[string]string{"body": body}, nil)
	}
	send := map[string]any{"body": body, "commit_id": head, "path": at.Path, "line": at.Line, "side": "RIGHT"}
	if at.From > 0 {
		send["start_line"], send["start_side"] = at.From, "RIGHT"
	}
	if at.Line == 0 || at.OldFrom > 0 {
		send["line"], send["side"] = at.OldLine, "LEFT"
		if at.OldFrom > 0 {
			send["start_line"], send["start_side"] = at.OldFrom, "LEFT"
		}
	}
	return call(ctx, client, http.MethodPost, base, token, send, nil)
}

// A Draft is something written on the lines of a request and not sent
// yet: where, and what.
type Draft struct {
	At   Place
	Body string
	// Head is the commit of the request it was written on, whose lines
	// At tells: "" for the one the request is at.
	Head string
}

// ErrSentSome: of what was sent one after the other, the host took the
// first Sent and then failed, as Err says. Those are written: sent again,
// they would be twice.
type ErrSentSome struct {
	Sent int
	Err  error
}

func (e *ErrSentSome) Error() string { return e.Err.Error() }
func (e *ErrSentSome) Unwrap() error { return e.Err }

// SendReview sends what was written on the lines of a request together, as
// the account the token is of: one review on GitHub, which tells of it
// once; one after the other on GitLab, which has them each a talk, and
// may so have taken some when it fails: see ErrSentSome.
func SendReview(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, drafts []Draft) error {
	if len(drafts) == 0 {
		return nil
	}
	if repo.Kind == GitLab {
		for i, draft := range drafts {
			if err := sayOnLine(ctx, client, repo, token, d, draft.At, "", draft.Body, draft.Head); err != nil {
				if i > 0 {
					return &ErrSentSome{Sent: i, Err: err}
				}
				return err
			}
		}
		return nil
	}
	// Those of a commit together, one review for each commit they were
	// written on, in the order they come: a review is of one commit.
	if n := slices.IndexFunc(drafts, func(k Draft) bool { return k.Head != drafts[0].Head }); n > 0 {
		if err := SendReview(ctx, client, repo, token, d, drafts[:n]); err != nil {
			return err
		}
		if err := SendReview(ctx, client, repo, token, d, drafts[n:]); err != nil {
			sent := n
			var some *ErrSentSome
			if errors.As(err, &some) {
				sent, err = n+some.Sent, some.Err
			}
			return &ErrSentSome{Sent: sent, Err: err}
		}
		return nil
	}
	on := d.Head
	if drafts[0].Head != "" {
		on = drafts[0].Head
	}
	comments := make([]map[string]any, 0, len(drafts))
	for _, draft := range drafts {
		at := draft.At
		one := map[string]any{"path": at.Path, "body": draft.Body, "line": at.Line, "side": "RIGHT"}
		if at.From > 0 {
			one["start_line"], one["start_side"] = at.From, "RIGHT"
		}
		if at.Line == 0 || at.OldFrom > 0 {
			one["line"], one["side"] = at.OldLine, "LEFT"
			if at.OldFrom > 0 {
				one["start_line"], one["start_side"] = at.OldFrom, "LEFT"
			}
		}
		comments = append(comments, one)
	}
	address := fmt.Sprintf("%s/repos/%s/pulls/%d/reviews", repo.api(), repo.Path(), d.Number)
	return call(ctx, client, http.MethodPost, address, token, map[string]any{"commit_id": on, "event": "COMMENT", "comments": comments}, nil)
}
