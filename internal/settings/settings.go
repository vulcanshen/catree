// Package settings is what the user chose for the app, kept in a file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vulcanshen/catree/internal/theme"
)

// How the commits of the graph are drawn, and the paths between them.
// Any of the first goes with any of the second.
const (
	NodePaw = "paw" // a cat's paw print, larger and of two colors for a merge
	NodeDot = "dot"

	LineTrail = "trail" // a trail of small paw prints
	LineLine  = "line"
)

// Settings are the user's choices. The zero value is the defaults.
type Settings struct {
	// Identities are those the user keeps to choose among for who commits
	// are by. Git keeps who they are by; these are only to choose from.
	Identities []Identity `json:"identities,omitempty"`
	// BlameNoSpace: who changed only the spaces of a line is not who
	// wrote it. BlameMoved: lines moved or copied are of who wrote them
	// where they were.
	BlameNoSpace bool `json:"blameNoSpace,omitempty"`
	BlameMoved   bool `json:"blameMoved,omitempty"`
	// SuggestionCredit: a commit that makes lines what somebody suggested
	// on GitHub names them as having made it too.
	SuggestionCredit bool `json:"suggestionCredit,omitempty"`
	// GraphNode is how a commit is drawn: NodePaw when empty.
	GraphNode string `json:"graphNode,omitempty"`
	// GraphLine is how the paths between commits are drawn: LineTrail
	// when empty.
	GraphLine string `json:"graphLine,omitempty"`
	// Theme names the theme: when empty, or the name of none, the light
	// or the dark one that comes with the app, as the system is.
	Theme string `json:"theme,omitempty"`
	// ThemeLight and ThemeDark name the themes that show when the theme
	// follows the system, while it is light and while it is dark: when
	// empty, or not a theme of that kind, the one that comes with the app.
	ThemeLight string `json:"themeLight,omitempty"`
	ThemeDark  string `json:"themeDark,omitempty"`
	// Updates is whether the app asks by itself, once a day, which version
	// is the latest: it does when empty, and never for UpdatesOff. UpdateAt
	// is when it last asked, in seconds since 1970, and UpdateLatest and
	// UpdatePage what it was told: the version, and the page of it.
	Updates      string `json:"updates,omitempty"`
	UpdateAt     int64  `json:"updateAt,omitempty"`
	UpdateLatest string `json:"updateLatest,omitempty"`
	UpdatePage   string `json:"updatePage,omitempty"`
	// Language is the language the app shows, as "en" or "zh-Hant": the
	// system's when empty.
	Language string `json:"language,omitempty"`
	// Font is the family of the text, and CodeFont that of code, hashes
	// and diffs: the system's when empty.
	Font     string `json:"font,omitempty"`
	CodeFont string `json:"codeFont,omitempty"`
	// FontSize is the size of the text: the system's when 0.
	FontSize float32 `json:"fontSize,omitempty"`
	// Tabs are the repositories open, by directory, and ActiveTab the
	// one shown: they open again the next time. Recent are those opened
	// before, the last first.
	Tabs      []string `json:"tabs,omitempty"`
	ActiveTab int      `json:"activeTab,omitempty"`
	Recent    []string `json:"recent,omitempty"`
	// FetchMinutes is how often the remotes of the repositories open are
	// fetched in the background: every 5 minutes when 0, never when
	// negative.
	FetchMinutes int `json:"fetchMinutes,omitempty"`
	// TerminalFont is the family of the terminal's text, CodeFont when
	// empty, and TerminalFontSize its size, that of the text when 0.
	TerminalFont     string  `json:"terminalFont,omitempty"`
	TerminalFontSize float32 `json:"terminalFontSize,omitempty"`
	// TerminalShell is the program the terminal runs, with its
	// arguments: the user's login shell when empty.
	TerminalShell string `json:"terminalShell,omitempty"`
	// Avatars is who is asked for the pictures of the authors of
	// commits: the host of the repository, then Gravatar, when empty; the
	// host alone for AvatarsHost, nobody for AvatarsOff.
	Avatars string `json:"avatars,omitempty"`
	// Hosts are the hosts of one's own the user added, and of what kind
	// each is: "github" or "gitlab". Those whose names say it need not
	// be there.
	Hosts map[string]string `json:"hosts,omitempty"`
	// Clients are what those hosts know the app by: the ID of the
	// application somebody registered there for it, by host.
	Clients map[string]string `json:"clients,omitempty"`
	// CloneDir is the directory the last repository cloned was put in,
	// where the next one goes unless the user says otherwise.
	CloneDir string `json:"cloneDir,omitempty"`
	// AIOff is that no model is asked for anything, whoever is set to
	// be: what asks one shows off, and says so.
	AIOff bool `json:"aiOff,omitempty"`
	// AIServices are who is asked for text, in the order they are tried
	// in: the next when one does not answer. The keys are not here: they
	// are the system's to keep.
	AIServices []AIService `json:"aiServices,omitempty"`
	// AIVendor, AIModel and AIBase are the one asked as the app kept it
	// when it asked one only: read as the first of AIServices while
	// there is none, and no longer written once there is.
	AIVendor string `json:"aiVendor,omitempty"`
	AIModel  string `json:"aiModel,omitempty"`
	AIBase   string `json:"aiBase,omitempty"`
	// AILanguage is the language a model is told to write in: as the
	// commits before are written when empty, the language of the app for
	// AILanguageApp, and otherwise the language of that tag.
	AILanguage string `json:"aiLanguage,omitempty"`
	// Repos are what the user set for one repository and no other, by
	// its directory.
	Repos map[string]Repo `json:"repos,omitempty"`
}

// MaxAIServices is how many may be set to be asked: their keys are one
// secret of the system together, which holds no more than so much.
const MaxAIServices = 5

// AITimeoutDefault is how many seconds a model may say nothing before it
// is given up, unless the user set otherwise: those that think before
// they write say nothing for a while.
const AITimeoutDefault = 60

// An AIService is somebody asked for text: one of the vendors of the
// package ai, the model of theirs, and the address of one that has none
// of its own, or runs here. Its key is the system's to keep, under ID.
type AIService struct {
	ID     string `json:"id"`
	Vendor string `json:"vendor,omitempty"`
	Model  string `json:"model,omitempty"`
	Base   string `json:"base,omitempty"`
	// Verified is that the model answered when it was tried: one that
	// did not is not asked.
	Verified bool `json:"verified,omitempty"`
	// Timeout is how many seconds it may say nothing before it is given
	// up, and the next asked: AITimeoutDefault when zero. Each has its
	// own, for one model thinks longer than another before it writes.
	Timeout int `json:"timeout,omitempty"`
}

// Silence is how many seconds it may say nothing.
func (s AIService) Silence() int {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return AITimeoutDefault
}

// AIAsked returns who is set to be asked, in order: the one the app kept
// when it asked one only, while there is no other. Its key is kept
// under the ID of its vendor, as it was.
func (s Settings) AIAsked() []AIService {
	if len(s.AIServices) > 0 || s.AIVendor == "" {
		return s.AIServices
	}
	return []AIService{{ID: s.AIVendor, Vendor: s.AIVendor, Model: s.AIModel, Base: s.AIBase, Verified: s.AIModel != ""}}
}

// An Identity is a name and an address commits can be made by.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// AILanguageApp: a model writes in the language the app shows.
const AILanguageApp = "app"

// A Repo is what the user set for one repository. The zero value is the
// defaults.
type Repo struct {
	// AILanguage is the language a model writes in for it, as "en" or
	// "zh-Hant": the one set for every repository when empty.
	AILanguage string `json:"aiLanguage,omitempty"`
	// CommitFormat is how its commit messages are to be written, in the
	// user's words: what a model that writes one is told to follow.
	CommitFormat string `json:"commitFormat,omitempty"`
	// PullTemplate is how the descriptions of its requests to merge are
	// to be written, in the user's words.
	PullTemplate string `json:"pullTemplate,omitempty"`
	// ReviewRules are what its requests to merge are read against, in
	// the user's words: without them no model reads one.
	ReviewRules string `json:"reviewRules,omitempty"`
}

// Who is asked for the pictures of authors, beside the default: the host
// of the repository, then Gravatar.
const (
	AvatarsHost = "host"
	// UpdatesOff is the Updates of an app that never asks by itself which
	// version is the latest.
	UpdatesOff = "off"
	AvatarsOff = "off"
)

// FetchEvery is the time between two fetches in the background, 0 for
// none.
func (s Settings) FetchEvery() time.Duration {
	switch {
	case s.FetchMinutes < 0:
		return 0
	case s.FetchMinutes == 0:
		return 5 * time.Minute
	}
	return time.Duration(s.FetchMinutes) * time.Minute
}

// DotNodes reports whether commits are drawn as dots rather than as paw
// prints.
func (s Settings) DotNodes() bool { return s.GraphNode == NodeDot }

// PlainLines reports whether the paths between commits are drawn as lines
// rather than as trails of paw prints.
func (s Settings) PlainLines() bool { return s.GraphLine == LineLine }

// Unreadable is what the name of a settings file ends with beside it,
// where one that could not be read is kept.
const Unreadable = ".unreadable"

// Load reads the settings of a file: the defaults when there is none, or
// when it cannot be read. One that cannot be read is kept beside itself
// as it is: the app saves over it what it read of it, which may be
// nothing.
func Load(path string) Settings {
	var s Settings
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &s) != nil && len(data) > 0 {
			aside(path, data)
		}
		s.Theme, s.ThemeLight, s.ThemeDark = theme.Renamed(s.Theme), theme.Renamed(s.ThemeLight), theme.Renamed(s.ThemeDark)
		// An identity without a name or an email is none: the button that
		// adds one kept such a one when pressed with nothing written, up
		// to 0.1.0-beta.10.
		s.Identities = slices.DeleteFunc(s.Identities, func(id Identity) bool { return id.Name == "" || id.Email == "" })
		if len(s.Identities) == 0 {
			s.Identities = nil
		}
	}
	return s
}

// Save writes the settings to a file, making its directory. They are
// written whole to a file beside it, which then takes its place: stopped
// halfway, as by the app being ended or the disk being full, a writing
// over the file itself would leave half of one, read as the defaults.
func Save(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "\t")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// A link is written where it leads, and stays one. One that leads to
	// no file yet, or round, is written through as it is.
	if to, err := filepath.EvalSymlinks(path); err == nil {
		path = to
	} else if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return os.WriteFile(path, data, 0o644)
	}
	info, err := os.Stat(path)
	was := err == nil
	if was {
		// One that may not be written is not saved over: a file that
		// may be would take its place.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		f.Close()
	}
	sweep(path)
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			// No file may be made beside it: it is written over, as it
			// was before. Not where none can be for want of room, where
			// it would be lost to the same.
			return os.WriteFile(path, data, 0o644)
		}
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if was {
		f.Chmod(info.Mode().Perm()) // who may read it stays, where the system keeps that
	}
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		// Whole, and not put in its place, as when another program holds
		// the file open on Windows: written over, as it was before.
		os.Remove(tmp)
		return os.WriteFile(path, data, 0o644)
	}
	return nil
}

// sweep removes what a saving that was stopped left beside a file, long
// enough ago not to be one under way.
func sweep(path string) {
	dir, base := filepath.Dir(path), filepath.Base(path)
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		name := e.Name()
		if !strings.HasPrefix(name, base+".") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > time.Minute {
			os.Remove(filepath.Join(dir, name))
		}
	}
}

// aside keeps beside the settings a file of them that could not be read:
// the first under the name that ends with Unreadable, and another, later,
// under one that tells it apart, the same one kept once.
func aside(path string, data []byte) {
	name := path + Unreadable
	if kept, err := os.ReadFile(name); err == nil {
		if bytes.Equal(kept, data) {
			return
		}
		name = fmt.Sprintf("%s.%08x%s", path, crc32.ChecksumIEEE(data), Unreadable)
	}
	if os.WriteFile(name, data, 0o600) != nil {
		os.Remove(name) // half of one would be taken for it
	}
}
