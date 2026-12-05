package locales

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// read returns the strings of a language, without what describes them.
func read(t *testing.T, file string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for key, value := range all {
		if s, ok := value.(string); ok && !strings.HasPrefix(key, "@") {
			out[key] = s
		}
	}
	return out
}

// bare is a name as a sentence writes it: without the dots of a button
// that asks more.
func bare(s string) string { return strings.TrimSpace(strings.TrimRight(s, "….")) }

// A name of the interface that a sentence gives in 「」 is one the interface
// has: a button, a tab or a title that reads so, each step of a path
// written with ›. What a sentence quotes of the user's own, a {subject},
// is no name.
func TestTheNamesASentenceQuotesAreOnesTheInterfaceHas(t *testing.T) {
	zh := read(t, "zh-Hant.json")
	has := map[string]bool{}
	for _, s := range zh {
		has[bare(s)] = true
	}
	quoted := regexp.MustCompile(`「([^」]+)」`)
	for key, s := range zh {
		for _, m := range quoted.FindAllStringSubmatch(s, -1) {
			if strings.Contains(m[1], "{") {
				continue
			}
			for name := range strings.SplitSeq(m[1], "›") {
				if !has[bare(name)] {
					t.Errorf("%s names 「%s」, which nothing of the interface is called: %s", key, bare(name), s)
				}
			}
		}
	}
}

// Settings are those of one repository, and Preferences those of the app:
// a sentence that sends its reader to Settings says of which repository,
// or is of the settings of a repository itself. A hint that sent to
// Settings for what is in Preferences went out in 0.1.0-beta.9.
func TestSettingsAreThoseOfARepository(t *testing.T) {
	for file, words := range map[string][2]string{
		"en.json":      {"Settings", "repositor"},
		"zh-Hant.json": {"「設定」", "repo"},
	} {
		for key, s := range read(t, file) {
			if strings.HasPrefix(key, "repoSettings") || !strings.Contains(s, words[0]) {
				continue
			}
			if !strings.Contains(s, words[1]) {
				t.Errorf("%s of %s sends to %s without a repository: %s", key, file, words[0], s)
			}
		}
	}
}
