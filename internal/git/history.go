package git

import (
	"strconv"
	"strings"
	"time"
)

// A FileRev is a commit that changed a file, and the file as it was
// named then.
type FileRev struct {
	Commit
	FileChange
}

// FileLog lists the commits that changed a file, newest first, through
// its renames: those of the commit rev and before, of HEAD for "".
func (r *Repo) FileLog(rev, path string) ([]FileRev, error) {
	args := []string{"log", "--follow", "--name-status", "--format=%x00" + logFormat}
	if rev != "" {
		args = append(args, rev)
	}
	out, err := r.run(append(args, "--", ":(literal)"+path)...)
	if err != nil {
		return nil, err
	}
	var revs []FileRev
	for _, chunk := range strings.Split(string(out), "\x00")[1:] {
		lines := strings.Split(chunk, "\n")
		c, ok := parseCommit(lines[0])
		if !ok {
			continue
		}
		rev := FileRev{Commit: c, FileChange: FileChange{Status: 'M', Path: path}}
		for _, line := range lines[1:] {
			// M, a tab and the path; R100, the old path and the new.
			if f := strings.Split(line, "\t"); len(f) >= 2 && f[0] != "" {
				rev.FileChange = FileChange{Status: f[0][0], Path: f[len(f)-1]}
				if len(f) == 3 {
					rev.OldPath = f[1]
				}
			}
		}
		// Before a rename the file had its old name.
		if rev.OldPath != "" {
			path = rev.OldPath
		} else {
			path = rev.Path
		}
		revs = append(revs, rev)
	}
	return revs, nil
}

// Has reports whether a commit has a file.
func (r *Repo) Has(rev, path string) bool {
	_, err := r.run("cat-file", "-e", rev+":"+path)
	return err == nil
}

// A BlameLine is a line of a file and the commit that wrote it last.
type BlameLine struct {
	Hash    string // "" for a line not committed yet
	Author  string
	Email   string
	When    time.Time
	Subject string
	Text    string
	// Path is the name the file had at the commit, and Prev and PrevPath
	// the commit the line was read from before and the name it had there:
	// what the commit changed the file from. Prev is "" for a line of the
	// commit that added the file, or not committed yet.
	Path, Prev, PrevPath string
}

// How a blame reads who wrote a line. NoSpace: a commit that changed
// only the spaces of a line did not write it. Moved: lines moved or
// copied, in the file or from another in the same commit, are of who
// wrote them where they were.
type BlameOptions struct {
	NoSpace, Moved bool
}

// Blame reads who wrote each line of a file as it is at a commit, or in
// the work tree for "".
func (r *Repo) Blame(rev, path string, how BlameOptions) ([]BlameLine, error) {
	args := []string{"blame", "--porcelain"}
	if how.NoSpace {
		args = append(args, "-w")
	}
	if how.Moved {
		args = append(args, "-M", "-C")
	}
	if rev != "" {
		args = append(args, rev)
	}
	out, err := r.run(append(args, "--", path)...)
	if err != nil {
		return nil, err
	}
	// Each line has a header, its commit and its place, then what git
	// knows of the commit, the first time it shows, then a tab and the
	// line itself.
	known := map[string]*BlameLine{}
	var lines []BlameLine
	var of *BlameLine
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if text, ok := strings.CutPrefix(line, "\t"); ok {
			if of != nil {
				l := *of
				l.Text = text
				lines = append(lines, l)
			}
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		// A commit is named by 40 letters, or by 64 where the repository
		// names them by SHA-256.
		header := (len(key) == 40 || len(key) == 64) && strings.Trim(key, "0123456789abcdef") == ""
		if of == nil && !header {
			continue
		}
		switch key {
		case "author":
			of.Author = value
		case "author-mail":
			of.Email = strings.Trim(value, "<>")
		case "author-time":
			at, _ := strconv.ParseInt(value, 10, 64)
			of.When = time.Unix(at, 0)
		case "summary":
			of.Subject = value
		case "filename":
			of.Path = value
		case "previous":
			of.Prev, of.PrevPath, _ = strings.Cut(value, " ")
		default:
			if header {
				if of = known[key]; of == nil {
					of = &BlameLine{Hash: key}
					if strings.Trim(key, "0") == "" {
						of.Hash = ""
					}
					known[key] = of
				}
			}
		}
	}
	return lines, nil
}
