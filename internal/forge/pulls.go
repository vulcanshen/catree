package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// A Pull is a request to merge a branch into another: a pull request of
// GitHub, a merge request of GitLab.
type Pull struct {
	Number int // as the host counts them in the repository
	Title  string
	Author string // the name of the account
	Branch string // the one to merge
	Base   string // the one to merge it into
	URL    string // its page
	Draft  bool
	// Fork says the branch is of another repository, a copy of this one:
	// it is not the branch of that name here.
	Fork bool
	// Avatar is where the host has the picture of its author, "" for none.
	Avatar string
	// State is "" for one that is open, else Merged or Closed.
	State string
}

// What a request that is open no longer is.
const (
	Merged = "merged"
	Closed = "closed" // without being merged
)

// As many pages of requests as are read: a hundred requests a page.
const pullPages = 30

// Pulls returns the requests of a repository that are open, the newest
// first: all of them, a page of a hundred after another. Those read so
// far are given to sofar, when there is one, before a further page is
// asked for: a repository with many need not keep anyone waiting.
func Pulls(ctx context.Context, client *http.Client, repo Repo, token string, sofar func([]Pull)) ([]Pull, error) {
	var pulls []Pull
	var said http.Header
	ctx = heads(ctx, &said)
	for page := 1; page <= pullPages; page++ {
		more, n, err := pullsPage(ctx, client, repo, token, "", page)
		if err != nil {
			return nil, err
		}
		pulls = append(pulls, more...)
		if n == 0 || !follows(said, n) {
			break
		}
		if sofar != nil {
			sofar(slices.Clone(pulls))
		}
	}
	return pulls, nil
}

// Past returns a page of the requests of a repository that are open no
// longer, those merged or those closed without it as state says, the last
// changed first, and whether the host has more after it. GitHub tells the
// two apart only once read: a page of it may hold few of those asked for,
// or none, with more after.
func Past(ctx context.Context, client *http.Client, repo Repo, token, state string, page int) (pulls []Pull, more bool, err error) {
	var said http.Header
	pulls, n, err := pullsPage(heads(ctx, &said), client, repo, token, state, page)
	return pulls, n > 0 && follows(said, n), err
}

// pullsPage reads a page of them, and tells how many the host gave: those
// open for the state "", else those merged or those closed.
func pullsPage(ctx context.Context, client *http.Client, repo Repo, token, state string, page int) (pulls []Pull, n int, err error) {
	switch repo.Kind {
	case GitHub:
		var found []struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			URL    string `json:"html_url"`
			Draft  bool   `json:"draft"`
			User   struct {
				Login  string `json:"login"`
				Avatar string `json:"avatar_url"`
			} `json:"user"`
			Head struct {
				Ref  string `json:"ref"`
				Repo *struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
			Merged *string `json:"merged_at"`
		}
		address := fmt.Sprintf("%s/repos/%s/pulls?state=open&per_page=100&page=%d", repo.api(), repo.Path(), page)
		if state != "" {
			// Merged or not, GitHub has them closed.
			address = fmt.Sprintf("%s/repos/%s/pulls?state=closed&sort=updated&direction=desc&per_page=100&page=%d", repo.api(), repo.Path(), page)
		}
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, 0, err
		}
		for _, p := range found {
			if state != "" && (p.Merged != nil) != (state == Merged) {
				continue
			}
			fork := p.Head.Repo == nil || !strings.EqualFold(p.Head.Repo.FullName, repo.Path())
			pulls = append(pulls, Pull{p.Number, p.Title, p.User.Login, p.Head.Ref, p.Base.Ref, p.URL, p.Draft, fork, p.User.Avatar, state})
		}
		n = len(found)
	case GitLab:
		var found []struct {
			Number int    `json:"iid"`
			Title  string `json:"title"`
			URL    string `json:"web_url"`
			Draft  bool   `json:"draft"`
			Author struct {
				Username string `json:"username"`
				Avatar   string `json:"avatar_url"`
			} `json:"author"`
			Branch string `json:"source_branch"`
			Base   string `json:"target_branch"`
			From   int    `json:"source_project_id"`
			Into   int    `json:"target_project_id"`
		}
		address := fmt.Sprintf("%s/projects/%s/merge_requests?state=opened&per_page=100&page=%d", repo.api(), url.PathEscape(repo.Path()), page)
		if state != "" {
			address = fmt.Sprintf("%s/projects/%s/merge_requests?state=%s&order_by=updated_at&sort=desc&per_page=100&page=%d", repo.api(), url.PathEscape(repo.Path()), state, page)
		}
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, 0, err
		}
		for _, p := range found {
			pulls = append(pulls, Pull{p.Number, p.Title, p.Author.Username, p.Branch, p.Base, p.URL, p.Draft, p.From != p.Into, p.Author.Avatar, state})
		}
		n = len(found)
	}
	return pulls, n, nil
}

// NewPull is the page of the host where a request to merge a branch is
// written and opened.
func (r Repo) NewPull(branch string) string {
	if r.Kind == GitLab {
		return r.Web() + "/-/merge_requests/new?merge_request%5Bsource_branch%5D=" + url.QueryEscape(branch)
	}
	return r.Web() + "/compare/" + url.PathEscape(branch) + "?expand=1"
}
