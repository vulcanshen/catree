package forge

import (
	"context"
	"net/http"
	"net/url"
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
}

// Pulls returns the requests of a repository that are open, the newest
// first, a hundred at most.
func Pulls(ctx context.Context, client *http.Client, repo Repo, token string) ([]Pull, error) {
	var pulls []Pull
	switch repo.Kind {
	case GitHub:
		var found []struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			URL    string `json:"html_url"`
			Draft  bool   `json:"draft"`
			User   struct {
				Login string `json:"login"`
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
		if err := request(ctx, client, repo.api()+"/repos/"+repo.Path()+"/pulls?state=open&per_page=100", token, &found); err != nil {
			return nil, err
		}
		for _, p := range found {
			fork := p.Head.Repo == nil || !strings.EqualFold(p.Head.Repo.FullName, repo.Path())
			pulls = append(pulls, Pull{p.Number, p.Title, p.User.Login, p.Head.Ref, p.Base.Ref, p.URL, p.Draft, fork})
		}
	case GitLab:
		var found []struct {
			Number int    `json:"iid"`
			Title  string `json:"title"`
			URL    string `json:"web_url"`
			Draft  bool   `json:"draft"`
			Author struct {
				Username string `json:"username"`
			} `json:"author"`
			Branch string `json:"source_branch"`
			Base   string `json:"target_branch"`
			From   int    `json:"source_project_id"`
			Into   int    `json:"target_project_id"`
		}
		address := repo.api() + "/projects/" + url.PathEscape(repo.Path()) + "/merge_requests?state=opened&per_page=100"
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, err
		}
		for _, p := range found {
			pulls = append(pulls, Pull{p.Number, p.Title, p.Author.Username, p.Branch, p.Base, p.URL, p.Draft, p.From != p.Into})
		}
	}
	return pulls, nil
}

// NewPull is the page of the host where a request to merge a branch is
// written and opened.
func (r Repo) NewPull(branch string) string {
	if r.Kind == GitLab {
		return r.Web() + "/-/merge_requests/new?merge_request%5Bsource_branch%5D=" + url.QueryEscape(branch)
	}
	return r.Web() + "/compare/" + url.PathEscape(branch) + "?expand=1"
}
