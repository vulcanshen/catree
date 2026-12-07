package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A Comment is what somebody wrote on a request to merge: in the talk
// under it, or with a review of it.
type Comment struct {
	Author string
	Avatar string
	Body   string
	When   time.Time
	// What a review said with it: ReviewApproved, ReviewChanges, or "".
	State string
}

// What is said of a request with Say.
const (
	SayComment = "comment" // only what is written
	SayApprove = "approve" // that it may be merged
	SayChanges = "changes" // that it may not, as it is: GitHub's alone
	// SayWithdraw takes back the approval the account gave.
	SayWithdraw = "withdraw"
)

// Comments returns what was written on a request, the oldest first: the
// talk under it, and what the reviews said. What was written on a line of
// its changes is not among them.
func Comments(ctx context.Context, client *http.Client, repo Repo, token string, number int) ([]Comment, error) {
	var said []Comment
	if repo.Kind == GitLab {
		var notes []struct {
			Body   string    `json:"body"`
			System bool      `json:"system"` // what GitLab itself notes: a push, a label
			When   time.Time `json:"created_at"`
			Type   string    `json:"type"` // DiffNote on a line of the changes
			Author struct {
				Username string `json:"username"`
				Avatar   string `json:"avatar_url"`
			} `json:"author"`
		}
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d/notes?sort=asc&per_page=100", repo.api(), url.PathEscape(repo.Path()), number)
		if err := every(ctx, client, address, token, &notes); err != nil {
			return nil, err
		}
		for _, n := range notes {
			if !n.System && n.Type != "DiffNote" {
				said = append(said, Comment{Author: n.Author.Username, Avatar: n.Author.Avatar, Body: n.Body, When: n.When})
			}
		}
		return said, nil
	}
	type user struct {
		Login  string `json:"login"`
		Avatar string `json:"avatar_url"`
	}
	base := fmt.Sprintf("%s/repos/%s", repo.api(), repo.Path())
	var talk []struct {
		Body string    `json:"body"`
		When time.Time `json:"created_at"`
		User user      `json:"user"`
	}
	if err := every(ctx, client, fmt.Sprintf("%s/issues/%d/comments?per_page=100", base, number), token, &talk); err != nil {
		return nil, err
	}
	for _, c := range talk {
		said = append(said, Comment{Author: c.User.Login, Avatar: c.User.Avatar, Body: c.Body, When: c.When})
	}
	var reviews []struct {
		Body  string    `json:"body"`
		State string    `json:"state"`
		When  time.Time `json:"submitted_at"`
		User  user      `json:"user"`
	}
	if every(ctx, client, fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", base, number), token, &reviews) == nil {
		for _, r := range reviews {
			state := ""
			switch r.State {
			case "APPROVED":
				state = ReviewApproved
			case "CHANGES_REQUESTED":
				state = ReviewChanges
			}
			// A review with nothing written and nothing said is the cover
			// of comments on lines, which are not shown.
			if r.Body != "" || state != "" {
				said = append(said, Comment{Author: r.User.Login, Avatar: r.User.Avatar, Body: r.Body, When: r.When, State: state})
			}
		}
	}
	slices.SortStableFunc(said, func(a, b Comment) int { return a.When.Compare(b.When) })
	return said, nil
}

// approvedLab reports whether the account the token is of approves a
// request of GitLab's, which is at base: ErrRefused when GitLab does not
// take the token.
func approvedLab(ctx context.Context, client *http.Client, repo Repo, token, base string) (bool, error) {
	login, err := Login(ctx, client, repo.Kind, repo.Host, token)
	if err != nil {
		return false, err
	}
	var approvals struct {
		By []struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"approved_by"`
	}
	if err := call(ctx, client, http.MethodGet, base+"/approvals", token, nil, &approvals); err != nil {
		// A GitLab that does not answer this, or not to this account,
		// says nothing of whose the approval is: not known to be given.
		// One that fails, as when it is down, says what failed.
		var refused *ErrNotAllowed
		if errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusNotFound) {
			return false, nil
		}
		return false, err
	}
	for _, by := range approvals.By {
		if strings.EqualFold(by.User.Username, login) {
			return true, nil
		}
	}
	return false, nil
}

// Say writes on a request, as the account the token is of: a comment, or
// a review that approves it or asks for changes, with what is written.
func Say(ctx context.Context, client *http.Client, repo Repo, token string, number int, what, body string) error {
	if repo.Kind == GitLab {
		base := fmt.Sprintf("%s/projects/%s/merge_requests/%d", repo.api(), url.PathEscape(repo.Path()), number)
		switch what {
		case SayApprove:
			if err := call(ctx, client, http.MethodPost, base+"/approve", token, struct{}{}, nil); err != nil {
				// GitLab answers as to a token it does not take when the
				// approval is not the account's to give: given already, or
				// of its own request.
				if !errors.Is(err, ErrRefused) {
					return err
				}
				// Which of them it is, the request tells; and a token it
				// does not take, that nothing else is answered either.
				given, err := approvedLab(ctx, client, repo, token, base)
				switch {
				case err != nil:
					return err
				case !given:
					return &ErrNotAllowed{Why: "the approval is not this account's to give"}
				case body == "":
					return &ErrNotAllowed{Why: "the approval is given already"}
				}
				// Given already, what is written with it may not have been
				// sent: it is now.
			}
			if body == "" {
				return nil
			}
		case SayChanges:
			return &ErrNotAllowed{Why: "GitLab has no review that asks for changes"}
		case SayWithdraw:
			return call(ctx, client, http.MethodPost, base+"/unapprove", token, struct{}{}, nil)
		}
		return call(ctx, client, http.MethodPost, base+"/notes", token, map[string]string{"body": body}, nil)
	}
	base := fmt.Sprintf("%s/repos/%s", repo.api(), repo.Path())
	switch what {
	case SayWithdraw:
		// GitHub has a review dismissed: the last of the account's that
		// approves, which it has to be told of by its number.
		login, err := Login(ctx, client, repo.Kind, repo.Host, token)
		if err != nil {
			return err
		}
		var reviews []struct {
			ID    int    `json:"id"`
			State string `json:"state"`
			User  struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := every(ctx, client, fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", base, number), token, &reviews); err != nil {
			return err
		}
		for i := len(reviews) - 1; i >= 0; i-- {
			if r := reviews[i]; r.State == "APPROVED" && strings.EqualFold(r.User.Login, login) {
				return call(ctx, client, http.MethodPut, fmt.Sprintf("%s/pulls/%d/reviews/%d/dismissals", base, number, r.ID), token,
					map[string]string{"message": "Approval withdrawn.", "event": "DISMISS"}, nil)
			}
		}
		return &ErrNotAllowed{Why: "this account has no approval to take back"}
	case SayApprove:
		return call(ctx, client, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", base, number), token, map[string]string{"event": "APPROVE", "body": body}, nil)
	case SayChanges:
		return call(ctx, client, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", base, number), token, map[string]string{"event": "REQUEST_CHANGES", "body": body}, nil)
	}
	return call(ctx, client, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", base, number), token, map[string]string{"body": body}, nil)
}
