package git

import (
	"strconv"
	"strings"
)

// LFSPointer reads what Git LFS keeps in the repository in place of a
// file it keeps elsewhere: a few lines that say where, and how large the
// file is. It returns that size, and whether the text is such a pointer.
func LFSPointer(text string) (size int64, ok bool) {
	if !strings.HasPrefix(text, "version https://git-lfs.github.com/spec/") || len(text) > 1024 {
		return 0, false
	}
	for _, line := range strings.Split(text, "\n") {
		if n, is := strings.CutPrefix(line, "size "); is {
			size, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			return size, err == nil
		}
	}
	return 0, false
}

// LFS tells which of the paths Git LFS keeps, as the attributes of the
// repository say now.
func (r *Repo) LFS(paths []string) map[string]bool {
	kept := map[string]bool{}
	if len(paths) == 0 {
		return kept
	}
	out, err := r.run(append([]string{"check-attr", "-z", "filter", "--"}, paths...)...)
	if err != nil {
		return kept
	}
	// The path, the attribute and what it is, each ended by a zero.
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(parts); i += 3 {
		if parts[i+2] == "lfs" {
			kept[parts[i]] = true
		}
	}
	return kept
}
