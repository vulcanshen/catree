// Package forge talks to where repositories are hosted: GitHub and GitLab.
package forge

import (
	"net/url"
	"strings"
)

// A Kind is a kind of host.
type Kind string

const (
	GitHub Kind = "github"
	GitLab Kind = "gitlab"
)

// A Repo is a repository on a host, as the URL of a remote names it.
type Repo struct {
	Kind  Kind
	Host  string // github.com, or a host of one's own
	Owner string // the user or the organization; on GitLab, the groups too
	Name  string
}

// Path is the repository under its host: owner/name.
func (r Repo) Path() string { return r.Owner + "/" + r.Name }

// Web is the address of the repository's pages.
func (r Repo) Web() string { return "https://" + r.Host + "/" + r.Path() }

// Parse reads the URL of a remote: https://host/owner/name.git, the
// ssh://git@host/owner/name of the same, or git@host:owner/name.git. Of
// what kind the host is, it tells by its name, github or gitlab in it,
// unless kinds knows the host. It reports false for what is no repository
// of a host it knows the kind of, as a directory.
func Parse(remote string, kinds map[string]Kind) (Repo, bool) {
	remote = strings.TrimSpace(remote)
	var host, path string
	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil || u.Scheme == "file" {
			return Repo{}, false
		}
		host, path = u.Hostname(), u.Path
	case strings.Contains(remote, "@") && strings.Contains(remote, ":"):
		// The short form of ssh: user@host:path.
		rest := remote[strings.Index(remote, "@")+1:]
		host, path, _ = strings.Cut(rest, ":")
	default:
		return Repo{}, false
	}
	host = strings.ToLower(host)
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	i := strings.LastIndex(path, "/")
	if host == "" || i <= 0 || i == len(path)-1 {
		return Repo{}, false
	}
	r := Repo{Host: host, Owner: path[:i], Name: path[i+1:]}
	switch {
	case kinds[host] != "":
		r.Kind = kinds[host]
	case strings.Contains(host, "github"):
		r.Kind = GitHub
	case strings.Contains(host, "gitlab"):
		r.Kind = GitLab
	default:
		return Repo{}, false
	}
	if r.Kind == GitHub && strings.Contains(r.Owner, "/") {
		return Repo{}, false
	}
	return r, true
}

// api is where the host answers programs.
func (r Repo) api() string {
	switch {
	case r.Kind == GitLab:
		return "https://" + r.Host + "/api/v4"
	case r.Host == "github.com":
		return "https://api.github.com"
	}
	return "https://" + r.Host + "/api/v3" // GitHub Enterprise
}
