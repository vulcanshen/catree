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
}

// As many pages of requests as are read: a hundred requests a page.
const pullPages = 30

// Pulls returns the requests of a repository that are open, the newest
// first: all of them, a page of a hundred after another. Those read so
// far are given to sofar, when there is one, before a further page is
// asked for: a repository with many need not keep anyone waiting.
func Pulls(ctx context.Context, client *http.Client, repo Repo, token string, sofar func([]Pull)) ([]Pull, error) {
	var pulls []Pull
	for page := 1; page <= pullPages; page++ {
		more, n, err := pullsPage(ctx, client, repo, token, page)
		if err != nil {
			return nil, err
		}
		pulls = append(pulls, more...)
		if n < 100 {
			break
		}
		if sofar != nil {
			sofar(slices.Clone(pulls))
		}
	}
	return pulls, nil
}

// pullsPage reads a page of them, and tells how many the host gave.
func pullsPage(ctx context.Context, client *http.Client, repo Repo, token string, page int) (pulls []Pull, n int, err error) {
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
		}
		address := fmt.Sprintf("%s/repos/%s/pulls?state=open&per_page=100&page=%d", repo.api(), repo.Path(), page)
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, 0, err
		}
		for _, p := range found {
			fork := p.Head.Repo == nil || !strings.EqualFold(p.Head.Repo.FullName, repo.Path())
			pulls = append(pulls, Pull{p.Number, p.Title, p.User.Login, p.Head.Ref, p.Base.Ref, p.URL, p.Draft, fork, p.User.Avatar})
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
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, 0, err
		}
		for _, p := range found {
			pulls = append(pulls, Pull{p.Number, p.Title, p.Author.Username, p.Branch, p.Base, p.URL, p.Draft, p.From != p.Into, p.Author.Avatar})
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
