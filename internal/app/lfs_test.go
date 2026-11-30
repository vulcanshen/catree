package app

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/locales"
)

// pointer is what Git LFS keeps in the repository for a file of a size.
func pointer(size string) string {
	return "version https://git-lfs.github.com/spec/v1\noid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\nsize " + size + "\n"
}

// A file Git LFS keeps is marked in the lists, and its diff says how
// large it was and is: the repository has only pointers to compare.
// Other files are as they were.
func TestFilesOfLFSAreMarkedAndSized(t *testing.T) {
	if size, ok := git.LFSPointer(pointer("84977953")); !ok || size != 84977953 {
		t.Fatalf("the pointer: %d, %v", size, ok)
	}
	if _, ok := git.LFSPointer("version 2\nsize 3\n"); ok {
		t.Fatal("a text that is no pointer")
	}
	if got := sized(84977953); got != "81.0 MB" {
		t.Errorf("sized: %q", got)
	}
	s := gittest.Sample(t)
	// As a repository that uses it has them, without it installed: the
	// attributes say which files, and the files are their pointers.
	s.Write(".gitattributes", "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	s.Write("model.bin", pointer("84977953"))
	s.Git("add", "-A")
	s.Git("-c", "filter.lfs.clean=cat", "-c", "filter.lfs.smudge=cat", "-c", "filter.lfs.required=false", "commit", "-q", "-m", "Add the model")
	s.Write("model.bin", pointer("89128960"))
	s.Write("NOTES.txt", "one\n")
	s.Git("add", "-A")
	s.Git("-c", "filter.lfs.clean=cat", "-c", "filter.lfs.smudge=cat", "-c", "filter.lfs.required=false", "commit", "-q", "-m", "Train it more")
	a, tt := open(t, s)
	click(t, tt, "Train it more")
	for range 4 {
		tt.Frame()
	}
	// One mark, on the one file of the two.
	if !a.lfs.is["model.bin"] || a.lfs.is["NOTES.txt"] {
		t.Fatalf("kept by LFS: %v", a.lfs.is)
	}
	marks := 0
	for _, text := range tt.Texts() {
		if text == "LFS" {
			marks++
		}
	}
	if marks != 1 {
		t.Errorf("%d marks", marks)
	}
	click(t, tt, "model.bin")
	for range 4 {
		tt.Frame()
	}
	wantTexts(t, tt, locales.DiffLfsChanged("81.0 MB", "85.0 MB"), locales.DiffLfsHint())
	if tt.HasText("oid sha256") {
		t.Error("the pointer shows")
	}
	click(t, tt, "NOTES.txt")
	for range 4 {
		tt.Frame()
	}
	if a.diffLFS != nil || a.diff == nil || strings.Contains(strings.Join(tt.Texts(), " "), locales.DiffLfsHint()) {
		t.Error("a file of text is shown as one of LFS")
	}
}
