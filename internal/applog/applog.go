// Package applog keeps what failed in the app, for the user to read and
// to send to whoever can find why: a line a failure, in a file beside
// the settings. Nothing but failures is kept, and nothing leaves the
// computer unless the user exports the file and sends it.
package applog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Max is how many failures are kept: past it, the oldest are dropped.
const Max = 1000

// maxDetail is how much of what was said about a failure is kept.
const maxDetail = 4000

// The kinds of failure.
const (
	AI     = "ai"     // a model did not answer
	Git    = "git"    // a command of git failed
	Fetch  = "fetch"  // a fetch failed
	Push   = "push"   // a push failed
	Forge  = "forge"  // a host of repositories refused, or did not answer
	Update = "update" // the latest version could not be asked for
	Config = "config" // the settings could not be saved
)

// An Entry is a failure.
type Entry struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	// Summary is the failure in a line, in the language the app was
	// shown in; Detail is what was said of it, as it was said.
	Summary string `json:"summary"`
	Detail  string `json:"detail,omitempty"`
	// Repo is the repository it was in, "" for none.
	Repo string `json:"repo,omitempty"`
	// Command is the command of git that failed, and Code what it ended
	// with, or the status a host answered with.
	Command string `json:"command,omitempty"`
	Code    int    `json:"code,omitempty"`
	// Took is how long it took to fail, in milliseconds.
	Took int64 `json:"took,omitempty"`
	// Of a model: who was asked, for which model, and why it failed as
	// the app understood it.
	Vendor string `json:"vendor,omitempty"`
	Model  string `json:"model,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// A Log is the failures kept, the oldest first. Its methods are safe
// from any goroutine; a nil Log keeps nothing.
type Log struct {
	// Secrets, when set, returns what the user keeps secret in the app,
	// the keys and the tokens: none of it is ever written, wherever it
	// shows up in what is said of a failure.
	Secrets func() []string
	// Now is the time, for the tests.
	Now func() time.Time

	mu      sync.Mutex
	path    string
	entries []Entry
}

// Open reads the log kept in a file, which need not exist; with "" the
// log is kept in memory alone.
func Open(path string) *Log {
	l := &Log{path: path}
	if path == "" {
		return l
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return l
	}
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var e Entry
		// A line that cannot be read is one a crash cut short: left out.
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Kind != "" {
			l.entries = append(l.entries, e)
		}
	}
	if len(l.entries) > Max {
		l.entries = l.entries[len(l.entries)-Max:]
		l.write()
	}
	return l
}

// Add keeps a failure, with the secrets taken out of its words.
func (l *Log) Add(e Entry) {
	if l == nil {
		return
	}
	if e.Time.IsZero() {
		if l.Now != nil {
			e.Time = l.Now()
		} else {
			e.Time = time.Now()
		}
	}
	e.Summary, e.Detail, e.Command = l.Redact(e.Summary), l.Redact(e.Detail), l.Redact(e.Command)
	if len(e.Detail) > maxDetail {
		e.Detail = strings.ToValidUTF8(e.Detail[:maxDetail], "") + "…"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	if len(l.entries) > Max {
		l.entries = append([]Entry(nil), l.entries[len(l.entries)-Max:]...)
		l.write()
		return
	}
	if l.path == "" {
		return
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(l.path), 0o755)
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

// write writes the whole file again; the lock is held.
func (l *Log) write() {
	if l.path == "" {
		return
	}
	var all bytes.Buffer
	for _, e := range l.entries {
		if line, err := json.Marshal(e); err == nil {
			all.Write(line)
			all.WriteByte('\n')
		}
	}
	os.MkdirAll(filepath.Dir(l.path), 0o755)
	os.WriteFile(l.path, all.Bytes(), 0o600)
}

// Entries returns the failures kept, the oldest first.
func (l *Log) Entries() []Entry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry(nil), l.entries...)
}

// Len is how many failures are kept.
func (l *Log) Len() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// Clear forgets every failure, and empties the file.
func (l *Log) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
	if l.path != "" {
		os.WriteFile(l.path, nil, 0o600)
	}
}

// Export writes the failures as text to read, the oldest first, under
// the lines that say what the app and the computer are.
func (l *Log) Export(w io.Writer, about []string) error {
	var b strings.Builder
	for _, line := range about {
		b.WriteString(line + "\n")
	}
	entries := l.Entries()
	fmt.Fprintf(&b, "%d entries\n", len(entries))
	for _, e := range entries {
		fmt.Fprintf(&b, "\n%s  %s  %s\n", e.Time.Format(time.RFC3339), e.Kind, e.Summary)
		var facts []string
		for _, f := range []struct{ name, value string }{
			{"vendor", e.Vendor}, {"model", e.Model}, {"reason", e.Reason},
		} {
			if f.value != "" {
				facts = append(facts, f.name+": "+f.value)
			}
		}
		if e.Code != 0 {
			facts = append(facts, fmt.Sprintf("code: %d", e.Code))
		}
		if e.Took != 0 {
			facts = append(facts, fmt.Sprintf("took: %d ms", e.Took))
		}
		if len(facts) > 0 {
			b.WriteString("  " + strings.Join(facts, "  ") + "\n")
		}
		if e.Repo != "" {
			b.WriteString("  repo: " + e.Repo + "\n")
		}
		if e.Command != "" {
			b.WriteString("  command: " + e.Command + "\n")
		}
		for _, line := range strings.Split(strings.TrimRight(e.Detail, "\n"), "\n") {
			if e.Detail != "" {
				b.WriteString("  | " + line + "\n")
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// hidden is written in the place of a secret.
const hidden = "***"

// What a secret looks like, where the app cannot know it is one: each
// with what is kept of it, as $1 before and $2 after.
var secrets = []struct {
	like *regexp.Regexp
	keep string
}{
	// The user and password of an address: https://user:password@host.
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s@]+@`), "${1}" + hidden + "@"},
	// What a request is signed with.
	{regexp.MustCompile(`(?i)(authorization["']?\s*[:=]\s*["']?)[^\r\n"']+`), "${1}" + hidden},
	{regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`), "${1}" + hidden},
	{regexp.MustCompile(`(?i)((?:x-api-key|x-goog-api-key|api[-_]?key|access[-_]?token|password|secret)["']?\s*[:=]\s*["']?)[^\s"'&,;]{6,}`), "${1}" + hidden},
	{regexp.MustCompile(`(?i)([?&](?:key|api_key|apikey|token|access_token|private_token)=)[^&\s"']+`), "${1}" + hidden},
	// The keys of those asked for text, and the tokens of the hosts.
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), hidden},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{20,}`), hidden},
	{regexp.MustCompile(`\bxai-[A-Za-z0-9_-]{16,}`), hidden},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), hidden},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), hidden},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{16,}`), hidden},
}

// Redact returns a text without what looks like a secret in it.
func Redact(s string) string {
	if s == "" {
		return s
	}
	for _, secret := range secrets {
		s = secret.like.ReplaceAllString(s, secret.keep)
	}
	return s
}

// Redact returns a text without the secrets the user keeps in the app,
// nor what looks like one.
func (l *Log) Redact(s string) string {
	if s == "" {
		return s
	}
	if l != nil && l.Secrets != nil {
		for _, secret := range l.Secrets() {
			// Too short to be one, and found in every other word.
			if len(secret) >= 6 {
				s = strings.ReplaceAll(s, secret, hidden)
			}
		}
	}
	return Redact(s)
}
