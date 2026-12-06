package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/locales"
)

// ownConfig gives the test a configuration of the user's made for it:
// what the app writes there is never written in their own.
func ownConfig(t *testing.T, text string) string {
	t.Helper()
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return global
}

// Who a commit will be by shows over the button that makes it, with
// where that is said. Another, among those kept, is chosen there for the
// repository alone; the user's own configuration is written only from
// the preferences, and only once it is confirmed.
func TestWhoCommitsAreByIsShownAndChosen(t *testing.T) {
	global := ownConfig(t, "[user]\n\tname = Ada\n\temail = ada@example.com\n")
	s := dirty(t)
	a, tt := open(t, s)
	a.Settings.Identities = []settings.Identity{{Name: "Ada Lovelace", Email: "ada@work.example"}}
	click(t, tt, "Uncommitted changes")
	tt.Frame()
	wantTexts(t, tt, "Ada <ada@example.com>", locales.IdentityFromGlobal())

	// For this repository, in its settings, where the line leads:
	// written in its own configuration.
	if err := tt.Click(locales.IdentityLabel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.repoSettingsUI || a.repoSettingsTab != repoIdentity {
		t.Fatal("the line does not lead to the settings of the repository")
	}
	wantTexts(t, tt, locales.RepoIdentityAbout(), locales.RepoIdentityDefault(), locales.RepoIdentityUsed(), "ada@work.example")
	click(t, tt, locales.RepoIdentityChoose())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, "Ada Lovelace <ada@work.example>", locales.IdentityFromRepo())
	if got := s.Git("config", "--local", "user.email"); got != "ada@work.example" {
		t.Fatalf("the repository says %q", got)
	}
	if text, _ := os.ReadFile(global); strings.Contains(string(text), "work") {
		t.Fatalf("the user's own was written:\n%s", text)
	}
	// And back to what the user's own says: the one button left.
	click(t, tt, locales.RepoIdentityChoose())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, "Ada <ada@example.com>", locales.IdentityFromGlobal())
	if got := s.Git("config", "--local", "--default", "none", "user.email"); got != "none" {
		t.Fatalf("the repository still says %q", got)
	}

	// The user's own: from the preferences, asked first.
	click(t, tt, locales.IdentityManage())
	tt.Frame()
	tt.Frame()
	wantTexts(t, tt, locales.IdentityAbout(), locales.IdentityIsGlobal(), "ada@work.example")
	click(t, tt, locales.IdentityMakeGlobal())
	tt.Frame()
	wantTexts(t, tt, locales.IdentityAskMessage("Ada Lovelace <ada@work.example>", "Ada <ada@example.com>"))
	click(t, tt, locales.DialogCancel())
	tt.Frame()
	tt.Frame()
	if text, _ := os.ReadFile(global); strings.Contains(string(text), "work") {
		t.Fatalf("written without being confirmed:\n%s", text)
	}
	click(t, tt, locales.IdentityMakeGlobal())
	tt.Frame()
	click(t, tt, locales.IdentityAskConfirm())
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if text, _ := os.ReadFile(global); !strings.Contains(string(text), "ada@work.example") {
		t.Fatalf("confirmed, and not written:\n%s", text)
	}
	if a.ids.global.Email != "ada@work.example" || a.ids.own {
		t.Errorf("known as %+v", a.ids)
	}
}

// With nobody set anywhere, it is said where the commit would be made,
// before git refuses it.
func TestNobodyToCommitAsIsSaid(t *testing.T) {
	ownConfig(t, "")
	s := dirty(t)
	_, tt := open(t, s)
	click(t, tt, "Uncommitted changes")
	tt.Frame()
	wantTexts(t, tt, locales.IdentityNone())
}

// The button that keeps an identity keeps none while nothing is written,
// or no address: pressed then, it does nothing. It kept an identity
// without a name in 0.1.0-beta.10, which a repository then offered to use.
func TestAnIdentityWithoutANameIsNotKept(t *testing.T) {
	ownConfig(t, "")
	a, tt := open(t, dirty(t))
	a.OpenSettings()
	a.settingsTab = settingsIdentity
	tt.Frame()
	click(t, tt, locales.IdentityAddButton())
	if len(a.Settings.Identities) != 0 {
		t.Fatalf("with nothing written, it kept %+v", a.Settings.Identities)
	}
	click(t, tt, locales.IdentityName())
	tt.Type("Ada")
	click(t, tt, locales.IdentityEmail())
	tt.Type("ada@example.com")
	tt.Frame()
	// Pressed twice: once kept, the fields are empty again.
	click(t, tt, locales.IdentityAddButton())
	click(t, tt, locales.IdentityAddButton())
	if len(a.Settings.Identities) != 1 || a.Settings.Identities[0].Name != "Ada" {
		t.Errorf("it kept %+v", a.Settings.Identities)
	}
}

// Without a repository open, the preferences say who the user's own
// configuration has commits by, and write it there once it is confirmed:
// up to 0.1.0-beta.10 they showed nobody, and the button did nothing.
func TestTheUsersOwnIdentityIsReadAndWrittenWithoutARepository(t *testing.T) {
	global := ownConfig(t, "[user]\n\tname = Ada\n\temail = ada@example.com\n")
	s, tt := shell(t)
	s.Settings.Identities = []settings.Identity{{Name: "Ada Lovelace", Email: "ada@work.example"}}
	click(t, tt, locales.SettingsButton())
	click(t, tt, locales.SettingsIdentity())
	tt.Frame()
	wantTexts(t, tt, "Ada <ada@example.com>", locales.IdentityIsGlobal(), "ada@work.example")
	click(t, tt, locales.IdentityMakeGlobal())
	tt.Frame()
	wantTexts(t, tt, locales.IdentityAskMessage("Ada Lovelace <ada@work.example>", "Ada <ada@example.com>"))
	click(t, tt, locales.IdentityAskConfirm())
	tt.Frame()
	tt.Frame()
	if text, _ := os.ReadFile(global); !strings.Contains(string(text), "ada@work.example") {
		t.Fatalf("confirmed, and not written:\n%s", text)
	}
	wantTexts(t, tt, "Ada Lovelace <ada@work.example>")
}
