package app

import (
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/forge"
)

// What a request changes is shown to a model with the number of each
// line it can write on, and what it answers is kept on those lines
// alone.
func TestWhatAModelIsShownOfARequest(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/was.go b/now.go",
		"similarity index 80%",
		"rename from was.go",
		"rename to now.go",
		"--- a/was.go",
		"+++ b/now.go",
		"@@ -10,4 +10,5 @@ func f() {",
		" a",
		"-b",
		"+B",
		"+--- not a file",
		" c",
		"diff --git a/gone.go b/gone.go",
		"deleted file mode 100644",
		"--- a/gone.go",
		"+++ /dev/null",
		"@@ -1,2 +0,0 @@",
		"-x",
		"-y",
		"diff --git a/new.go b/new.go",
		"new file mode 100644",
		"--- /dev/null",
		"+++ b/new.go",
		"@@ -0,0 +1 @@",
		"+package n",
		"\\ No newline at end of file",
		"",
	}, "\n")
	shown, files := numbered(diff)
	want := "\nFile: now.go\n...\n   10   a\n      - b\n   11 + B\n   12 + --- not a file\n   13   c\n\nFile removed: gone.go\n\nFile: new.go\n...\n    1 + package n\n"
	if shown != want {
		t.Errorf("shown:\n%s\nwant:\n%s", shown, want)
	}
	if len(files) != 2 || files["now.go"].old != "was.go" || files["new.go"].old != "" || len(files["now.go"].lines) != 4 || files["now.go"].lines[13] != 12 {
		t.Errorf("files: %+v, %+v", files["now.go"], files["new.go"])
	}

	notes, ok := reviewed("Here:\n```json\n" + `[{"file":"now.go","line":11,"comment":" Shout less. "},{"file":"now.go","line":11,"comment":"Again."},` +
		`{"file":"now.go","line":13,"comment":"Why c?"},{"file":"now.go","line":40,"comment":"Not shown."},{"file":"gone.go","line":1,"comment":"Gone."},{"file":"new.go","line":1,"comment":""}]` + "\n```")
	if !ok || len(notes) != 6 {
		t.Fatalf("read %v: %+v", ok, notes)
	}
	kept := keptFromAI(notes, files)
	if len(kept) != 2 || !kept[0].ai || kept[0].body != "Shout less." ||
		kept[0].at != (forge.Place{Path: "now.go", OldPath: "was.go", Line: 11}) ||
		kept[1].at != (forge.Place{Path: "now.go", OldPath: "was.go", Line: 13, OldLine: 12}) {
		t.Errorf("kept: %+v", kept)
	}
	for _, text := range []string{"I found nothing.", "[oops", `{"file":"a"}`} {
		if _, ok := reviewed(text); ok {
			t.Errorf("%q is read as a list", text)
		}
	}
	if notes, ok := reviewed("[]"); !ok || len(notes) != 0 {
		t.Errorf("nothing to say: %v, %+v", ok, notes)
	}

	_, user, cut := reviewQuestion(shown, "Rename it", "Japanese", " - Do not shout\n")
	for _, part := range []string{"<rules>\n- Do not shout\n</rules>", "   11 + B", "Write the comments in Japanese", "titled: Rename it", "never guess"} {
		if !strings.Contains(user, part) {
			t.Errorf("the question has no %q:\n%s", part, user)
		}
	}
	if _, _, long := reviewQuestion(strings.Repeat("    1 + a line\n", aiMostDiff/14+10), "", "", "r"); cut || !long {
		t.Errorf("cut %v, %v", cut, long)
	}
}
