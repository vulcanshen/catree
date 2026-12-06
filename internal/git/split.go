package git

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/vulcanshen/catree/internal/git/bundled"
)

// A Piece is a part of what is not committed that can be committed
// apart from the rest: one hunk of a file, or the file whole where git
// tells its change without hunks, as of a binary one.
type Piece struct {
	Path string
	// Head is what git says of the file before its hunks, and Hunk the
	// hunk, from its @@ line: empty where the file is one piece.
	Head, Hunk string
}

// Pieces returns what is not committed, staged or not, files git does
// not track yet too, as the pieces it can be committed in. The index is
// left as it is: the files are added to one made for it.
func (r *Repo) Pieces() ([]Piece, error) {
	dir, err := os.MkdirTemp("", "catree-index")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	with := func(args ...string) ([]byte, error) {
		cmd := r.command(args...)
		cmd.Env = append(bundled.Environ(), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))
		return output(cmd, args[0])
	}
	if _, err := with("read-tree", "HEAD"); err != nil {
		return nil, err
	}
	if _, err := with("add", "-A"); err != nil {
		return nil, err
	}
	// The paths as they are read below, and as a patch has them, whatever
	// the user has git put before them.
	out, err := with("diff", "--cached", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/", "--no-renames", "--binary", "HEAD")
	if err != nil {
		return nil, err
	}
	var pieces []Piece
	for i, file := range strings.Split("\n"+string(out), "\ndiff --git ") {
		if i == 0 {
			continue
		}
		file = "diff --git " + file + "\n"
		line, _, _ := strings.Cut(file, "\n")
		// "a/path b/path": the same path twice, with no renames.
		both := strings.TrimPrefix(line, "diff --git a/")
		path := both[:max(0, (len(both)-3)/2)]
		at := strings.Index(file, "\n@@ ")
		if at < 0 {
			pieces = append(pieces, Piece{Path: path, Head: file})
			continue
		}
		head := file[:at+1]
		for k, hunk := range strings.Split(file[at:], "\n@@ ") {
			if k > 0 {
				pieces = append(pieces, Piece{Path: path, Head: head, Hunk: "@@ " + strings.TrimSuffix(hunk, "\n") + "\n"})
			}
		}
	}
	return pieces, nil
}

// StagePieces makes the index the commit named base with the pieces
// over it, and nothing else: what a commit of them alone is made of.
// They are in the order Pieces gave them. The work tree is not touched.
func (r *Repo) StagePieces(base string, pieces []Piece) error {
	var patch strings.Builder
	last := ""
	for _, p := range pieces {
		if p.Head != last {
			patch.WriteString(p.Head)
			last = p.Head
		}
		patch.WriteString(p.Hunk)
	}
	if _, err := r.run("read-tree", base); err != nil {
		return err
	}
	cmd := r.command("apply", "--cached", "--whitespace=nowarn", "-")
	cmd.Stdin = strings.NewReader(patch.String())
	_, err := output(cmd, "apply")
	return err
}
