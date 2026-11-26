package graph

import (
	"slices"
	"testing"
)

func TestMergedBranch(t *testing.T) {
	for subject, want := range map[string]string{
		"Merge branch 'hotfix'":                               "hotfix",
		"Merge branch 'fix/login' into main":                  "fix/login",
		"Merge branch 'topic' of github.com:ada/repo":         "topic",
		"Merge remote-tracking branch 'origin/feature/x'":     "feature/x",
		"Merge pull request #42 from ada/fix-the-parser":      "fix-the-parser",
		"Merge pull request #7 from ada/feature/with/slashes": "feature/with/slashes",
		"Merge tag 'v1.0'":                                    "",
		"Fix the merge of branch 'x'":                         "",
		"":                                                    "",
	} {
		if got := MergedBranch(subject); got != want {
			t.Errorf("%q: %q, want %q", subject, got, want)
		}
	}
}

func TestNamer(t *testing.T) {
	// main:    m3 - m2(merges gone) - m1 - root
	// feature: f2 - f1 - m1          (still has its branch)
	// gone:    g1 - root             (merged by m2, its branch deleted)
	// loose:   x1 - m1               (no branch, no merge)
	var n Namer
	n.Tip("m3", "main", false)
	n.Tip("m3", "origin/main", true) // the same branch
	n.Tip("f2", "feature", false)

	type commit struct {
		hash    string
		parents []string
		subject string
	}
	var keys, paths []string
	for _, c := range []commit{
		{"m3", []string{"m2"}, "Third"},
		{"f2", []string{"f1"}, "Feature again"},
		{"f1", []string{"m1"}, "Feature"},
		{"x1", []string{"m1"}, "Loose"},
		{"m2", []string{"m1", "g1"}, "Merge branch 'gone'"},
		{"g1", []string{"root"}, "Gone"},
		{"m1", []string{"root"}, "First"},
		{"root", nil, "Root"},
	} {
		key, p := n.Next(c.hash, c.parents, c.subject)
		keys = append(keys, c.hash+"="+key)
		paths = append(paths, p...)
	}
	// m1 and root are main's, though feature, the loose commit and the
	// merged branch reach them too.
	want := []string{
		"m3=main", "f2=feature", "f1=feature", "x1=~x1", "m2=main", "g1=gone", "m1=main", "root=main",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("keys\n%q\nwant\n%q", keys, want)
	}
	// The path to a first parent is the commit's own branch's, and to a
	// merged one, the merged branch's.
	if want := []string{"main", "feature", "feature", "~x1", "main", "gone", "gone", "main"}; !slices.Equal(paths, want) {
		t.Errorf("paths\n%q\nwant\n%q", paths, want)
	}
}

func TestNamerWithoutAMessage(t *testing.T) {
	var n Namer
	n.Tip("m", "main", false)
	_, paths := n.Next("m", []string{"a", "b", "c"}, "Octopus")
	if want := []string{"main", "~b", "~c"}; !slices.Equal(paths, want) {
		t.Errorf("paths %q, want %q", paths, want)
	}
}
