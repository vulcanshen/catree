package graph

import (
	"regexp"
	"strings"
)

// A Namer says which branch each commit of a graph is on, as the graph
// colors them: git keeps no such thing, so it is worked out.
//
// A branch's commits are those its tip reaches through first parents,
// until a commit that a branch of more weight reaches too: main keeps the
// commits it shares with the branches that left it. What a merge brought
// in, whose branch may be long deleted, takes the name the merge's message
// gives, as "Merge branch 'fix-login'". The rest have no name, and a key of
// their own.
//
// Commits are given in the order of the graph, children before parents.
type Namer struct {
	claims map[string]string // the branch of commits not yet given
}

// Tip says that a branch points at a commit. A remote's branch, given
// with remote true, is the branch of its name without the remote:
// origin/main is main.
func (n *Namer) Tip(hash, branch string, remote bool) {
	if remote {
		if _, name, ok := strings.Cut(branch, "/"); ok {
			branch = name
		}
	}
	n.claim(hash, branch)
}

// claim gives a commit to a branch, unless one of more weight has it.
func (n *Namer) claim(hash, key string) {
	if n.claims == nil {
		n.claims = map[string]string{}
	}
	if cur, ok := n.claims[hash]; !ok || weight(key) < weight(cur) {
		n.claims[hash] = key
	}
}

// Of returns the branch a commit not yet given is on, "" for none known.
func (n *Namer) Of(hash string) string { return n.claims[hash] }

// Next returns the key of the branch of the next commit, and for each of
// its parents the key of the path to it: the commit's own to its first
// parent, and to the others, those of the branches it merges.
func (n *Namer) Next(hash string, parents []string, subject string) (key string, paths []string) {
	key, ok := n.claims[hash]
	if !ok {
		key = Unnamed(hash)
	}
	delete(n.claims, hash)
	for i, p := range parents {
		if i == 0 {
			n.claim(p, key)
			paths = append(paths, key)
			continue
		}
		merged, ok := n.claims[p]
		if !ok {
			merged = Unnamed(p)
			if name := MergedBranch(subject); name != "" && i == 1 {
				merged = name
			}
			n.claim(p, merged)
		}
		paths = append(paths, merged)
	}
	return key, paths
}

// Unnamed returns the key of commits on no branch known, from the newest
// of them.
func Unnamed(hash string) string { return "~" + hash[:min(len(hash), 12)] }

// IsUnnamed reports whether a key is of no branch known.
func IsUnnamed(key string) bool { return strings.HasPrefix(key, "~") }

// weight orders branches: the lighter keeps the commits two share.
func weight(key string) int {
	switch {
	case key == "main" || key == "master" || key == "trunk":
		return 0
	case key == "develop" || key == "dev" || key == "development":
		return 1
	case IsUnnamed(key):
		return 3
	}
	return 2
}

var mergeSubjects = []*regexp.Regexp{
	regexp.MustCompile(`^Merge (?:remote-tracking )?branch '([^']+)'`),
	regexp.MustCompile(`^Merge pull request #\d+ from [^/\s]+/(\S+)`),
	regexp.MustCompile(`^Merge branch "([^"]+)"`),
}

// MergedBranch returns the branch a merge's subject says it merged, as
// git, GitHub and GitLab write them, "" when it says none.
func MergedBranch(subject string) string {
	for _, re := range mergeSubjects {
		if m := re.FindStringSubmatch(subject); m != nil {
			name := m[1]
			if strings.HasPrefix(subject, "Merge remote-tracking") {
				if _, rest, ok := strings.Cut(name, "/"); ok {
					name = rest
				}
			}
			return name
		}
	}
	return ""
}
