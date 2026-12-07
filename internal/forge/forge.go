// Package forge talks to where repositories are hosted: GitHub and GitLab.
package forge

import (
	"maps"
	"net/url"
	"slices"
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
	Kind Kind
	// Host is where the pages of the host are: github.com, a host of
	// one's own, with its port when it has one, and with http:// before
	// it when it does not answer https (see Origin).
	Host  string
	Owner string // the user or the organization; on GitLab, the groups too
	Name  string
}

// Path is the repository under its host: owner/name.
func (r Repo) Path() string { return r.Owner + "/" + r.Name }

// Web is the address of the repository's pages.
func (r Repo) Web() string { return Origin(r.Host) + "/" + r.Path() }

// plain is what a host that does not answer https begins with.
const plain = "http://"

// Origin is the address of a host's pages, without a path: https, unless
// the host is one of those written with http:// before them.
func Origin(host string) string {
	if strings.HasPrefix(host, plain) {
		return host
	}
	return "https://" + host
}

// Plain reports whether a host is asked without https: what goes to it,
// tokens too, anybody on the way can read.
func Plain(host string) bool { return strings.HasPrefix(host, plain) }

// bare is the name or the number of a host alone: without http:// and
// without a port. A number of the longer kind, whose colons begin no
// port, is without the brackets it has before one.
func bare(host string) string {
	host = strings.TrimPrefix(host, plain)
	if end := strings.Index(host, "]"); end > 0 && host[0] == '[' {
		return host[1:end]
	}
	if i := strings.LastIndex(host, ":"); i > 0 && strings.Count(host, ":") == 1 {
		host = host[:i]
	}
	return host
}

// Parse reads the URL of a remote: https://host/owner/name.git, the same
// with http or a port, the ssh://git@host/owner/name of the same, or
// git@host:owner/name.git. Of what kind the host is, it tells by its
// name, github or gitlab in it, unless kinds knows the host: by where its
// pages are, as Repo.Host. A remote reached by ssh does not say that: it
// is the host of kinds with the same name or number, whatever its port,
// when there is one. It reports false for what is no repository of a host
// it knows the kind of, as a directory.
func Parse(remote string, kinds map[string]Kind) (Repo, bool) {
	remote = strings.TrimSpace(remote)
	var host, path string
	web := false // the remote is where the pages are
	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil || u.Scheme == "file" {
			return Repo{}, false
		}
		switch u.Scheme {
		case "https":
			host, web = u.Host, true
		case "http":
			host, web = plain+u.Host, true
		default:
			host = u.Hostname()
		}
		path = u.Path
	case strings.Contains(remote, "@") && strings.Contains(remote, ":"):
		// The short form of ssh: user@host:path.
		rest := remote[strings.Index(remote, "@")+1:]
		if end := strings.Index(rest, "]:"); end > 0 && rest[0] == '[' {
			// A number of the longer kind, whose colons begin no path.
			host, path = rest[:end+1], rest[end+2:]
		} else {
			host, path, _ = strings.Cut(rest, ":")
		}
	default:
		return Repo{}, false
	}
	host = strings.ToLower(host)
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	i := strings.LastIndex(path, "/")
	if host == "" || i <= 0 || i == len(path)-1 {
		return Repo{}, false
	}
	if kinds[host] == "" {
		// Where the pages of a host are is what the user said, not what
		// git is told: ssh has a port of its own, so its remotes go by the
		// name alone, and the others by the name and the port, be it http
		// or https. Of two with the same name, which ssh cannot tell
		// apart, it is the same one every time: the first as they sort.
		for _, known := range slices.Sorted(maps.Keys(kinds)) {
			same := bare(known) == bare(host)
			if web {
				same = strings.TrimPrefix(known, plain) == strings.TrimPrefix(host, plain)
			}
			if same {
				host = known
				break
			}
		}
	}
	r := Repo{Host: host, Owner: path[:i], Name: path[i+1:]}
	switch {
	case kinds[host] != "":
		r.Kind = kinds[host]
	case strings.Contains(bare(host), "github"):
		r.Kind = GitHub
	case strings.Contains(bare(host), "gitlab"):
		r.Kind = GitLab
	default:
		return Repo{}, false
	}
	if r.Kind == GitHub && strings.Contains(r.Owner, "/") {
		return Repo{}, false
	}
	return r, true
}

func (r Repo) api() string { return api(r.Kind, r.Host) }
