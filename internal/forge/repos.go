package forge

import (
	"context"
	"fmt"
	"net/http"
	"slices"
)

// A Listed is a repository a host says the account can reach: its own,
// and those of the groups it is in.
type Listed struct {
	Path    string // owner/name, as the host writes it
	Clone   string // the address git clones it from, over https
	About   string
	Private bool
}

// As many pages of repositories as are read: a hundred a page.
const repoPages = 10

// Repos returns the repositories of the account a token is of, on a host
// of a kind, those pushed to last first. Those read so far are given to
// sofar, when there is one, before a further page is asked for.
func Repos(ctx context.Context, client *http.Client, kind Kind, host, token string, sofar func([]Listed)) ([]Listed, error) {
	var repos []Listed
	var said http.Header
	ctx = heads(ctx, &said)
	for page := 1; page <= repoPages; page++ {
		more, err := reposPage(ctx, client, kind, host, token, page)
		if err != nil {
			return nil, err
		}
		repos = append(repos, more...)
		if len(more) == 0 || !follows(said, len(more)) {
			break
		}
		if sofar != nil {
			sofar(slices.Clone(repos))
		}
	}
	return repos, nil
}

func reposPage(ctx context.Context, client *http.Client, kind Kind, host, token string, page int) ([]Listed, error) {
	var repos []Listed
	if kind == GitLab {
		var found []struct {
			Path       string `json:"path_with_namespace"`
			Clone      string `json:"http_url_to_repo"`
			About      string `json:"description"`
			Visibility string `json:"visibility"`
		}
		address := fmt.Sprintf("%s/projects?membership=true&order_by=last_activity_at&per_page=100&page=%d", api(kind, host), page)
		if err := request(ctx, client, address, token, &found); err != nil {
			return nil, err
		}
		for _, r := range found {
			repos = append(repos, Listed{r.Path, r.Clone, r.About, r.Visibility != "public"})
		}
		return repos, nil
	}
	var found []struct {
		Path    string `json:"full_name"`
		Clone   string `json:"clone_url"`
		About   string `json:"description"`
		Private bool   `json:"private"`
	}
	address := fmt.Sprintf("%s/user/repos?sort=pushed&per_page=100&page=%d", api(kind, host), page)
	if err := request(ctx, client, address, token, &found); err != nil {
		return nil, err
	}
	for _, r := range found {
		repos = append(repos, Listed{r.Path, r.Clone, r.About, r.Private})
	}
	return repos, nil
}
