package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// What is kept is read again by the next run, the oldest first.
func TestFailuresAreKeptFromARunToTheNext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "log.jsonl")
	l := Open(path)
	at := time.Date(2026, 12, 5, 10, 42, 7, 0, time.FixedZone("", 8*3600))
	l.Now = func() time.Time { return at }
	l.Add(Entry{Kind: Git, Summary: "git push failed", Detail: "fatal: no", Repo: "/r", Command: "git push origin main", Code: 128, Took: 31})
	l.Add(Entry{Kind: AI, Summary: "Gemini: out of quota", Vendor: "gemini", Model: "m", Reason: "quota", Code: 429})

	again := Open(path)
	got := again.Entries()
	if len(got) != 2 || got[0].Kind != Git || got[1].Vendor != "gemini" || got[0].Code != 128 || !got[0].Time.Equal(at) {
		t.Fatalf("read again: %+v", got)
	}
	// For the user alone to read, where a file says who may: Windows
	// keeps that elsewhere, and says of every file that all may.
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v, %v", info, err)
	}

	again.Clear()
	if again.Len() != 0 || Open(path).Len() != 0 {
		t.Error("cleared, there are failures left")
	}
}

// No more than Max are kept: the oldest go, in the file as in memory.
func TestTheOldestFailuresAreDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	l := Open(path)
	for i := range Max + 5 {
		l.Add(Entry{Kind: Git, Summary: fmt.Sprint(i)})
	}
	for _, log := range []*Log{l, Open(path)} {
		got := log.Entries()
		if len(got) != Max || got[0].Summary != "5" || got[Max-1].Summary != fmt.Sprint(Max+4) {
			t.Fatalf("%d kept, from %q to %q", len(got), got[0].Summary, got[len(got)-1].Summary)
		}
	}
}

// A line cut short by a crash is left out, and the rest is read.
func TestALineThatCannotBeReadIsLeftOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	os.WriteFile(path, []byte(`{"time":"2026-12-05T10:00:00Z","kind":"git","summary":"one"}`+"\n"+`{"time":"2026-12-05T10:0`+"\n"), 0o600)
	l := Open(path)
	if got := l.Entries(); len(got) != 1 || got[0].Summary != "one" {
		t.Fatalf("read: %+v", got)
	}
	l.Add(Entry{Kind: Git, Summary: "two"})
	if got := Open(path).Entries(); len(got) != 2 || got[1].Summary != "two" {
		t.Fatalf("read after one more: %+v", got)
	}
}

// No secret is written: neither one the app knows, wherever it is, nor
// what looks like one.
func TestNoSecretIsWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	l := Open(path)
	l.Secrets = func() []string { return []string{"a-key-of-no-known-shape", "", "abc"} }
	secret := []string{
		"a-key-of-no-known-shape",
		"sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWxYz0123456789",
		"sk-proj-AbCdEfGhIjKlMnOpQrStUvWx",
		"AIzaSyA1234567890abcdefghijklmnopqrstuv",
		"xai-AbCdEfGhIjKlMnOpQrSt",
		"ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789",
		"github_pat_11ABCDEFG0abcdefghij_klmnopqrstuvwxyz",
		"glpat-AbCdEfGhIjKlMnOpQrSt",
		"hunter2secret",
		"dG9rZW46c2VjcmV0",
		"queryToken123",
	}
	l.Add(Entry{
		Kind:    Fetch,
		Summary: "could not read from https://someone:hunter2secret@example.com/a/b.git with a-key-of-no-known-shape",
		Detail: strings.Join([]string{
			"fatal: unable to access 'https://someone:hunter2secret@example.com/a/b.git/': 403",
			"Authorization: Basic dG9rZW46c2VjcmV0",
			`{"error": "bad key sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"}`,
			"x-api-key: sk-proj-AbCdEfGhIjKlMnOpQrStUvWx",
			"GET https://generativelanguage.googleapis.com/v1/models?key=AIzaSyA1234567890abcdefghijklmnopqrstuv&alt=json",
			"GET https://gitlab.example.com/api/v4/user?private_token=queryToken123",
			"Bearer xai-AbCdEfGhIjKlMnOpQrSt and ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789",
			"github_pat_11ABCDEFG0abcdefghij_klmnopqrstuvwxyz glpat-AbCdEfGhIjKlMnOpQrSt",
		}, "\n"),
		Command: "git clone https://someone:hunter2secret@example.com/a/b.git",
	})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	l.Export(&out, nil)
	for _, text := range []string{string(data), out.String()} {
		for _, s := range secret {
			if strings.Contains(text, s) {
				t.Errorf("%q is written:\n%s", s, text)
			}
		}
		// What tells where it failed is left.
		for _, kept := range []string{"example.com/a/b.git", "403", "generativelanguage.googleapis.com", "alt=json", "git clone"} {
			if !strings.Contains(text, kept) {
				t.Errorf("%q is gone:\n%s", kept, text)
			}
		}
	}
}

// The address of a remote read over SSH has no secret, and is left.
func TestWhatIsNoSecretIsLeft(t *testing.T) {
	for _, s := range []string{
		"git@github.com:vulcanshen/catree.git",
		"fatal: 'origin' does not appear to be a git repository",
		"API key not valid. Please pass a valid API key.",
		"error: failed to push some refs to 'https://github.com/a/b.git'",
	} {
		if got := Redact(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

// What is exported says first what the app and the computer are, then
// each failure with what is known of it.
func TestTheLogIsExportedAsText(t *testing.T) {
	l := Open("")
	at := time.Date(2026, 12, 5, 10, 42, 7, 0, time.UTC)
	l.Add(Entry{Time: at, Kind: Push, Summary: "git push failed", Detail: "fatal: one\nfatal: two", Repo: "/r", Command: "git push origin main", Code: 128, Took: 31})
	var out strings.Builder
	if err := l.Export(&out, []string{"Catree 1.0", "macOS, arm64"}); err != nil {
		t.Fatal(err)
	}
	want := "Catree 1.0\nmacOS, arm64\n1 entries\n\n2026-12-05T10:42:07Z  push  git push failed\n  code: 128  took: 31 ms\n  repo: /r\n  command: git push origin main\n  | fatal: one\n  | fatal: two\n"
	if out.String() != want {
		t.Errorf("exported:\n%s\nwant:\n%s", out.String(), want)
	}
}

// A long answer is cut: the file does not grow with what a host says.
func TestWhatWasSaidIsCutWhenLong(t *testing.T) {
	l := Open("")
	l.Add(Entry{Kind: Forge, Summary: "x", Detail: strings.Repeat("é", maxDetail)})
	if got := l.Entries()[0].Detail; len(got) > maxDetail+4 || !strings.HasSuffix(got, "…") {
		t.Errorf("kept %d bytes", len(got))
	}
	var none *Log
	none.Add(Entry{Kind: Git})
	none.Clear()
	if none.Len() != 0 || none.Entries() != nil {
		t.Error("a log that is none keeps something")
	}
}
