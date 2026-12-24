package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// How a check of a commit ended, or that it has not.
const (
	CheckPassed  = "passed"
	CheckFailed  = "failed"
	CheckRunning = "running" // or waiting to
	CheckSkipped = "skipped" // or ended neither way
)

// A Check is something the host ran on the commit of a request: a job
// of its CI, most often.
type Check struct {
	Name  string
	State string // CheckPassed and the like
	URL   string // its page
}

// What somebody who looked at a request said of it.
const (
	ReviewApproved = "approved"
	ReviewChanges  = "changes" // wants changes before it is merged
)

// A Review is the last word of somebody on a request.
type Review struct {
	User  string
	State string // ReviewApproved or ReviewChanges
}

// Whether a request can be merged, as the host says.
const (
	MergeReady    = "ready"
	MergeConflict = "conflict" // it conflicts with its base
	MergeBlocked  = "blocked"  // the rules of the repository are not met yet
	MergeUnknown  = "unknown"  // the host has not worked it out
)

// A PullDetail is a request to merge, with what a list of them leaves
// out.
type PullDetail struct {
	Pull
	Body  string // what its author wrote of it, in Markdown
	State string // "open", "merged" or "closed"
	Head  string // the commit to merge
	Merge string // MergeReady and the like
	// Denied: the host tells that the user may not merge it, nor so say
	// whether it is a draft.
	Denied bool
	// ID is what GitHub names it by where its number does not do.
	ID string
	// Source is the repository its branch is in, as GitHub names it:
	// another than the one asked, for a fork, and "" for one that is gone.
	Source  string
	Created time.Time
	Checks  []Check
	Reviews []Review
}

// ErrNotAllowed: the host refuses what was asked, and says why.
type ErrNotAllowed struct {
	Why string
	// Status is the number the host answered with, 0 when it said so
	// otherwise.
	Status int
}

func (e *ErrNotAllowed) Error() string { return e.Why }

// told is what a host says of what it refused, in the shapes it has for
// it: words, several of them, what it says of each field by its name, or
// GitHub's, of one thing wrong, which has words or the field and how it
// is wrong.
func told(v any) string {
	switch m := v.(type) {
	case nil:
		return ""
	case string:
		return m
	case []any:
		var parts []string
		for _, part := range m {
			if s := told(part); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "; ")
	case map[string]any:
		if s, ok := m["message"].(string); ok && s != "" {
			return s
		}
		if code, ok := m["code"].(string); ok {
			field, _ := m["field"].(string)
			return strings.TrimSpace(field + " " + code)
		}
		var parts []string
		for _, name := range slices.Sorted(maps.Keys(m)) {
			if s := told(m[name]); s != "" {
				parts = append(parts, name+": "+s)
			}
		}
		return strings.Join(parts, "; ")
	}
	return fmt.Sprint(v)
}

// call asks a host with a token, sending body when there is one, and
// reads its answer into v when there is one to read.
func call(ctx context.Context, client *http.Client, method, address, token string, body, v any) error {
	var send io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, send)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "catree")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if client == nil {
		client = http.DefaultClient
	}
	if method != http.MethodGet && method != http.MethodHead {
		// Sent elsewhere as something to read, what was to be written
		// is not: the answer of the host is taken as it is, and said.
		follows := *client
		follows.CheckRedirect = func(next *http.Request, via []*http.Request) error {
			if next.Method != via[0].Method {
				return http.ErrUseLastResponse
			}
			if client.CheckRedirect != nil {
				return client.CheckRedirect(next, via)
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return nil
		}
		client = &follows
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answered(ctx, res)
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return &ErrNotAllowed{Why: "the host has moved to " + res.Header.Get("Location") + ": nothing was sent", Status: res.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrRefused
	case res.StatusCode >= 400:
		// The hosts say why in the answer, each in its own way.
		var said struct {
			Message any    `json:"message"`
			Errors  any    `json:"errors"`
			Error   string `json:"error"`
		}
		json.Unmarshal(data, &said)
		why := said.Error
		if m := told(said.Message); m != "" {
			why = m
		}
		// What was wrong, one by one, or said as one.
		each, several := said.Errors.([]any)
		if !several {
			each = []any{said.Errors}
		}
		for _, e := range each {
			if m := told(e); m != "" && why != "" {
				why += ": " + m
			} else if m != "" {
				why = m
			}
		}
		if why == "" {
			why = res.Status
		}
		return &ErrNotAllowed{Why: why, Status: res.StatusCode}
	}
	if v == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

// As many pages of what is written on a request as are read: a hundred
// a page.
const talkPages = 20

// every reads into v all of a list the host gives a hundred at a time: a
// page after another of what is at address, which asks for a hundred.
func every[T any](ctx context.Context, client *http.Client, address, token string, v *[]T) error {
	var said http.Header
	ctx = heads(ctx, &said)
	for page := 1; page <= talkPages; page++ {
		var more []T
		if err := call(ctx, client, http.MethodGet, fmt.Sprintf("%s&page=%d", address, page), token, nil, &more); err != nil {
			return err
		}
		*v = append(*v, more...)
		if len(more) == 0 || !follows(said, len(more)) {
			break
		}
	}
	return nil
}

// Detail reads a request to merge, with its checks and what those who
// looked at it said.
func Detail(ctx context.Context, client *http.Client, repo Repo, token string, number int) (*PullDetail, error) {
	if repo.Kind == GitLab {
		return detailLab(ctx, client, repo, token, number)
	}
	base := fmt.Sprintf("%s/repos/%s", repo.api(), repo.Path())
	var p struct {
		Number  int       `json:"number"`
		ID      string    `json:"node_id"`
		Title   string    `json:"title"`
		Body    string    `json:"body"`
		URL     string    `json:"html_url"`
		Draft   bool      `json:"draft"`
		State   string    `json:"state"`
		Merged  bool      `json:"merged"`
		Able    *bool     `json:"mergeable"`
		AbleHow string    `json:"mergeable_state"`
		Created time.Time `json:"created_at"`
		User    struct {
			Login  string `json:"login"`
			Avatar string `json:"avatar_url"`
		} `json:"user"`
		Head struct {
			Ref  string `json:"ref"`
			SHA  string `json:"sha"`
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := call(ctx, client, http.MethodGet, fmt.Sprintf("%s/pulls/%d", base, number), token, nil, &p); err != nil {
		return nil, err
	}
	d := &PullDetail{
		Pull: Pull{p.Number, p.Title, p.User.Login, p.Head.Ref, p.Base.Ref, p.URL, p.Draft,
			p.Head.Repo == nil || !strings.EqualFold(p.Head.Repo.FullName, repo.Path()), p.User.Avatar, ""},
		Body: p.Body, State: p.State, Head: p.Head.SHA, Created: p.Created, Merge: MergeUnknown, ID: p.ID,
	}
	if p.Merged {
		d.State = "merged"
	}
	if p.Head.Repo != nil {
		d.Source = p.Head.Repo.FullName
	}
	// Who may push to the repository may merge into it: said of the
	// repository, to who is signed in.
	var may struct {
		Permissions *struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if call(ctx, client, http.MethodGet, base, token, nil, &may) == nil && may.Permissions != nil {
		d.Denied = !may.Permissions.Push
	}
	switch {
	case p.Able != nil && !*p.Able || p.AbleHow == "dirty":
		d.Merge = MergeConflict
	case p.AbleHow == "blocked" || p.AbleHow == "behind" || p.AbleHow == "draft":
		d.Merge = MergeBlocked
	case p.Able != nil && *p.Able:
		d.Merge = MergeReady
	}

	// The last word of each who looked, in the order they first did.
	var reviews []struct {
		State string `json:"state"`
		User  struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if every(ctx, client, fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", base, number), token, &reviews) == nil {
		at := map[string]int{}
		for _, r := range reviews {
			state := ""
			switch r.State {
			case "APPROVED":
				state = ReviewApproved
			case "CHANGES_REQUESTED":
				state = ReviewChanges
			case "DISMISSED":
			default:
				continue // a comment changes nobody's word
			}
			i, seen := at[r.User.Login]
			if !seen {
				i = len(d.Reviews)
				at[r.User.Login] = i
				d.Reviews = append(d.Reviews, Review{User: r.User.Login})
			}
			d.Reviews[i].State = state
		}
		said := d.Reviews[:0]
		for _, r := range d.Reviews {
			if r.State != "" {
				said = append(said, r)
			}
		}
		d.Reviews = said
	}

	// What ran on its commit: the checks of apps, and the statuses that
	// other services set.
	var runs struct {
		Runs []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			URL        string `json:"html_url"`
		} `json:"check_runs"`
	}
	if call(ctx, client, http.MethodGet, fmt.Sprintf("%s/commits/%s/check-runs?per_page=100", base, d.Head), token, nil, &runs) == nil {
		for _, r := range runs.Runs {
			state := CheckRunning
			if r.Status == "completed" {
				switch r.Conclusion {
				case "success":
					state = CheckPassed
				case "failure", "timed_out", "cancelled", "action_required", "startup_failure":
					state = CheckFailed
				default:
					state = CheckSkipped
				}
			}
			d.Checks = append(d.Checks, Check{r.Name, state, r.URL})
		}
	}
	var status struct {
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
			URL     string `json:"target_url"`
		} `json:"statuses"`
	}
	if call(ctx, client, http.MethodGet, fmt.Sprintf("%s/commits/%s/status", base, d.Head), token, nil, &status) == nil {
		for _, s := range status.Statuses {
			state := CheckRunning
			switch s.State {
			case "success":
				state = CheckPassed
			case "failure", "error":
				state = CheckFailed
			}
			d.Checks = append(d.Checks, Check{s.Context, state, s.URL})
		}
	}
	return d, nil
}

func detailLab(ctx context.Context, client *http.Client, repo Repo, token string, number int) (*PullDetail, error) {
	project := repo.api() + "/projects/" + url.PathEscape(repo.Path())
	base := fmt.Sprintf("%s/merge_requests/%d", project, number)
	var p struct {
		Number  int       `json:"iid"`
		Title   string    `json:"title"`
		Body    string    `json:"description"`
		URL     string    `json:"web_url"`
		Draft   bool      `json:"draft"`
		State   string    `json:"state"`
		SHA     string    `json:"sha"`
		Branch  string    `json:"source_branch"`
		Base    string    `json:"target_branch"`
		From    int       `json:"source_project_id"`
		Into    int       `json:"target_project_id"`
		Created time.Time `json:"created_at"`
		Able    string    `json:"detailed_merge_status"`
		AbleOld string    `json:"merge_status"`
		Clash   bool      `json:"has_conflicts"`
		Author  struct {
			Username string `json:"username"`
			Avatar   string `json:"avatar_url"`
		} `json:"author"`
		User *struct {
			CanMerge bool `json:"can_merge"`
		} `json:"user"`
		Pipeline *struct {
			ID int `json:"id"`
		} `json:"head_pipeline"`
	}
	if err := call(ctx, client, http.MethodGet, base, token, nil, &p); err != nil {
		return nil, err
	}
	d := &PullDetail{
		Pull: Pull{p.Number, p.Title, p.Author.Username, p.Branch, p.Base, p.URL, p.Draft, p.From != p.Into, p.Author.Avatar, ""},
		Body: p.Body, State: p.State, Head: p.SHA, Created: p.Created, Merge: MergeUnknown,
		Denied: p.User != nil && !p.User.CanMerge,
	}
	if d.State == "opened" {
		d.State = "open"
	}
	switch {
	case p.Able == "conflict" && !p.Clash && p.AbleOld == "can_be_merged":
		// Just after a push it says both for a moment: it is working it
		// out again, and what it will say is not known yet.
	case p.Clash || p.Able == "conflict" || p.Able == "broken_status" || p.AbleOld == "cannot_be_merged":
		d.Merge = MergeConflict
	case p.Able == "mergeable" || p.Able == "" && p.AbleOld == "can_be_merged":
		d.Merge = MergeReady
	case p.Able == "checking" || p.Able == "unchecked" || p.Able == "preparing" || p.Able == "":
	default:
		d.Merge = MergeBlocked // not approved, a draft, the pipeline must pass…
	}

	var approvals struct {
		By []struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"approved_by"`
	}
	if call(ctx, client, http.MethodGet, base+"/approvals", token, nil, &approvals) == nil {
		for _, by := range approvals.By {
			d.Reviews = append(d.Reviews, Review{by.User.Username, ReviewApproved})
		}
	}
	if p.Pipeline != nil {
		var jobs []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			URL    string `json:"web_url"`
		}
		if call(ctx, client, http.MethodGet, fmt.Sprintf("%s/pipelines/%d/jobs?per_page=100", project, p.Pipeline.ID), token, nil, &jobs) == nil {
			for _, j := range jobs {
				state := CheckRunning
				switch j.Status {
				case "success":
					state = CheckPassed
				case "failed", "canceled":
					state = CheckFailed
				case "skipped", "manual":
					state = CheckSkipped
				}
				d.Checks = append(d.Checks, Check{j.Name, state, j.URL})
			}
		}
	}
	return d, nil
}

// PullRef is the ref of a remote that the commit of a request is at,
// whichever repository its branch is of: what git fetches to have it.
func (r Repo) PullRef(number int) string {
	if r.Kind == GitLab {
		return fmt.Sprintf("refs/merge-requests/%d/head", number)
	}
	return fmt.Sprintf("refs/pull/%d/head", number)
}

// A NewPull is a request to open.
type NewPull struct {
	Title, Body  string
	Branch, Base string
	Draft        bool
}

// Open opens a request to merge a branch the host has into another, and
// returns it.
func Open(ctx context.Context, client *http.Client, repo Repo, token string, n NewPull) (*Pull, error) {
	if repo.Kind == GitLab {
		title := n.Title
		if n.Draft {
			title = "Draft: " + title
		}
		var made struct {
			Number int    `json:"iid"`
			URL    string `json:"web_url"`
			Author struct {
				Username string `json:"username"`
			} `json:"author"`
		}
		err := call(ctx, client, http.MethodPost, repo.api()+"/projects/"+url.PathEscape(repo.Path())+"/merge_requests", token,
			map[string]any{"source_branch": n.Branch, "target_branch": n.Base, "title": title, "description": n.Body}, &made)
		if err != nil {
			return nil, err
		}
		return &Pull{made.Number, n.Title, made.Author.Username, n.Branch, n.Base, made.URL, n.Draft, false, "", ""}, nil
	}
	var made struct {
		Number int    `json:"number"`
		URL    string `json:"html_url"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	err := call(ctx, client, http.MethodPost, repo.api()+"/repos/"+repo.Path()+"/pulls", token,
		map[string]any{"title": n.Title, "body": n.Body, "head": n.Branch, "base": n.Base, "draft": n.Draft}, &made)
	if err != nil {
		return nil, err
	}
	return &Pull{made.Number, n.Title, made.User.Login, n.Branch, n.Base, made.URL, n.Draft, false, "", ""}, nil
}

// What GitLab starts the title of a draft with, in lower case.
var draftMarks = []string{"draft:", "[draft]", "(draft)", "wip:", "[wip]"}

// SetDraft makes a request a draft, or one ready to be looked at and
// merged. GitHub does it by another door than the rest, where a request
// goes by its ID; GitLab tells a draft by its title.
func SetDraft(ctx context.Context, client *http.Client, repo Repo, token string, d *PullDetail, draft bool) error {
	if repo.Kind == GitLab {
		title := strings.TrimSpace(d.Title)
		for again := true; again; {
			again = false
			for _, mark := range draftMarks {
				if strings.HasPrefix(strings.ToLower(title), mark) {
					title, again = strings.TrimSpace(title[len(mark):]), true
				}
			}
		}
		if draft {
			title = "Draft: " + title
		}
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d", repo.api(), url.PathEscape(repo.Path()), d.Number)
		return call(ctx, client, http.MethodPut, address, token, map[string]any{"title": title}, nil)
	}
	address, change := Origin(repo.Host)+"/api/graphql", "markPullRequestReadyForReview"
	if repo.Host == "github.com" {
		address = "https://api.github.com/graphql"
	}
	if draft {
		change = "convertPullRequestToDraft"
	}
	var said struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	err := call(ctx, client, http.MethodPost, address, token, map[string]any{
		"query":     "mutation($id: ID!) { " + change + "(input: {pullRequestId: $id}) { clientMutationId } }",
		"variables": map[string]any{"id": d.ID},
	}, &said)
	if err != nil {
		return err
	}
	if len(said.Errors) > 0 {
		// It answers that all went well, and says inside what did not.
		var why []string
		for _, e := range said.Errors {
			why = append(why, e.Message)
		}
		return &ErrNotAllowed{Why: strings.Join(why, "; ")}
	}
	return nil
}

// How a request is merged.
const (
	ByMerge  = "merge"  // a merge commit joins the two branches
	BySquash = "squash" // its commits become one on the base
	ByRebase = "rebase" // its commits are made again on the base
)

// Merge merges a request, in one of the ways the host has. GitLab makes
// the commits again on the base by itself where the project wants it so:
// ByRebase is ByMerge there. And where it squashes the request as it is
// merged, by what the project requires or the request is set to, it is
// told to whatever the way: told not to, it refuses one of a project that
// requires it, and squashes the others all the same.
func Merge(ctx context.Context, client *http.Client, repo Repo, token string, number int, how string) error {
	if repo.Kind == GitLab {
		address := fmt.Sprintf("%s/projects/%s/merge_requests/%d/merge", repo.api(), url.PathEscape(repo.Path()), number)
		squash := how == BySquash
		if !squash {
			var is struct {
				Squash bool `json:"squash_on_merge"`
			}
			if call(ctx, client, http.MethodGet, strings.TrimSuffix(address, "/merge"), token, nil, &is) == nil {
				squash = is.Squash
			}
		}
		return call(ctx, client, http.MethodPut, address, token, map[string]any{"squash": squash}, nil)
	}
	address := fmt.Sprintf("%s/repos/%s/pulls/%d/merge", repo.api(), repo.Path(), number)
	return call(ctx, client, http.MethodPut, address, token, map[string]any{"merge_method": how}, nil)
}

// Why returns what a host said when it refused what it was asked, and
// whether err is that.
func Why(err error) (string, bool) {
	var refused *ErrNotAllowed
	if errors.As(err, &refused) {
		return refused.Why, true
	}
	return "", false
}
