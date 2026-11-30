package git_test

import (
	"slices"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
)

func open(t *testing.T, dir string) *git.Repo {
	t.Helper()
	r, err := git.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func logOf(t *testing.T, r *git.Repo) []git.Commit {
	t.Helper()
	var all []git.Commit
	if err := r.Log(func(cs []git.Commit) bool { all = append(all, cs...); return true }); err != nil {
		t.Fatal(err)
	}
	return all
}

func TestLog(t *testing.T) {
	r := open(t, gittest.Sample(t).Dir)
	cs := logOf(t, r)
	var subjects []string
	for _, c := range cs {
		subjects = append(subjects, c.Subject)
	}
	// Children come before their parents; the two sides of the merge in
	// either order.
	if len(cs) != 5 || subjects[0] != "Merge feature" || subjects[3] != "Describe the project" || subjects[4] != "Start" {
		t.Fatalf("subjects %q", subjects)
	}
	if len(cs[0].Parents) != 2 || cs[0].Author != "Ada" || cs[0].Email != "ada@example.com" || cs[0].When.Year() != 2026 {
		t.Errorf("merge commit %+v", cs[0])
	}
}

func TestLogLeavesStashesOut(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("README.md", "# Changed\n")
	s.Git("stash", "push", "-q", "-m", "wip")
	if cs := logOf(t, open(t, s.Dir)); len(cs) != 5 {
		t.Errorf("%d commits, want the 5 of the branches", len(cs))
	}
}

func TestLogOfEmptyRepo(t *testing.T) {
	r := open(t, gittest.New(t).Dir)
	if cs := logOf(t, r); len(cs) != 0 {
		t.Errorf("commits %v", cs)
	}
}

func TestRefs(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("tag", "-a", "-m", "annotated", "v2")
	s.Write("README.md", "# Changed\n")
	s.Git("stash", "push", "-q", "-m", "wip")
	r := open(t, s.Dir)
	refs, err := r.Refs()
	if err != nil {
		t.Fatal(err)
	}
	head := s.Git("rev-parse", "HEAD")
	want := []git.Ref{
		{Kind: git.Branch, Name: "feature", Hash: s.Git("rev-parse", "feature")},
		{Kind: git.Branch, Name: "main", Hash: head, Head: true},
		{Kind: git.Tag, Name: "v1", Hash: s.Git("rev-parse", "v1")},
		{Kind: git.Tag, Name: "v2", Hash: head}, // the commit, not the tag object
		{Kind: git.Stash, Name: "stash@{0}", Hash: s.Git("rev-parse", "stash@{0}"), Note: "On main: wip"},
	}
	if !slices.Equal(refs, want) {
		t.Errorf("refs\n%+v\nwant\n%+v", refs, want)
	}
}

func TestDetail(t *testing.T) {
	s := gittest.Sample(t)
	r := open(t, s.Dir)

	d, err := r.Detail(s.Git("rev-parse", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Subject != "Describe the project" || d.Body != "A longer explanation,\nover two lines." {
		t.Errorf("message %q, %q", d.Subject, d.Body)
	}
	if want := []git.FileChange{{Status: 'A', Path: "notes.txt"}}; !slices.Equal(d.Files, want) {
		t.Errorf("files %+v", d.Files)
	}

	// A rename, and a merge against its first parent.
	d, err = r.Detail(s.Git("rev-parse", "main~1"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []git.FileChange{{Status: 'R', Path: "NOTES.txt", OldPath: "notes.txt"}}; !slices.Equal(d.Files, want) {
		t.Errorf("files of the rename %+v", d.Files)
	}
	d, err = r.Detail(s.Git("rev-parse", "main"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []git.FileChange{{Status: 'A', Path: "parser.go"}}; !slices.Equal(d.Files, want) {
		t.Errorf("files of the merge %+v", d.Files)
	}
	// The root commit shows what it added.
	d, err = r.Detail(s.Git("rev-parse", "v1~1"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []git.FileChange{{Status: 'A', Path: "README.md"}}; !slices.Equal(d.Files, want) {
		t.Errorf("files of the root %+v", d.Files)
	}
}

func TestFile(t *testing.T) {
	s := gittest.Sample(t)
	s.Write("blob.bin", "a\x00b")
	s.Git("add", "-A")
	s.Git("commit", "-q", "-m", "Add a binary")
	r := open(t, s.Dir)
	text, binary, err := r.File("v1", "notes.txt")
	if err != nil || binary || text != "one\ntwo\nthree\n" {
		t.Errorf("notes.txt: %q, binary %v, %v", text, binary, err)
	}
	if _, binary, err := r.File("HEAD", "blob.bin"); err != nil || !binary {
		t.Errorf("blob.bin: binary %v, %v", binary, err)
	}
	if _, _, err := r.File("v1", "missing"); err == nil {
		t.Error("no error for a missing file")
	}
}

// The remotes of a repository are told with their addresses.
func TestRemotes(t *testing.T) {
	s := gittest.Sample(t)
	if got := open(t, s.Dir).Remotes(); len(got) != 0 {
		t.Errorf("without one: %+v", got)
	}
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	s.Git("remote", "add", "mirror.of", "git@gitlab.com:ada/engine.git")
	got := open(t, s.Dir).Remotes()
	want := []git.RemoteAt{{"mirror.of", "git@gitlab.com:ada/engine.git"}, {"origin", "https://github.com/ada/engine.git"}}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}
