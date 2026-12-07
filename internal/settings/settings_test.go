package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// Settings kept while Catppuccin's themes were the only ones name them
// without it: they are read as the themes are named now.
func TestThemesNamedAsBeforeAreReadAsNamedNow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"theme": "Mocha", "themeLight": "Latte", "themeDark": "Frappé"}`), 0o644)
	s := Load(file)
	if s.Theme != "Catppuccin Mocha" || s.ThemeLight != "Catppuccin Latte" || s.ThemeDark != "Catppuccin Frappé" {
		t.Errorf("read %q, %q, %q", s.Theme, s.ThemeLight, s.ThemeDark)
	}
	os.WriteFile(file, []byte(`{"theme": "Nord", "themeDark": "Mine"}`), 0o644)
	if s := Load(file); s.Theme != "Nord" || s.ThemeLight != "" || s.ThemeDark != "Mine" {
		t.Errorf("read %q, %q, %q", s.Theme, s.ThemeLight, s.ThemeDark)
	}
}

// An identity kept without a name or an email is none, and is not read:
// the app kept such a one up to 0.1.0-beta.10.
func TestAnIdentityWithoutANameIsNotRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"identities": [{"name": "Ada", "email": "ada@example.com"}, {"name": "", "email": ""}]}`), 0o644)
	if s := Load(file); len(s.Identities) != 1 || s.Identities[0].Name != "Ada" {
		t.Errorf("read %+v", s.Identities)
	}
}

// The file is written whole beside itself and then put in its place, not
// written over where it is: stopped halfway, a writing over leaves half a
// file. Another name of the file as it was still holds what it held.
func TestSavingPutsAFileWholeInThePlaceOfTheOld(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sub", "settings.json")
	if err := Save(file, Settings{Theme: "Nord"}); err != nil {
		t.Fatal(err)
	}
	was := filepath.Join(dir, "was.json")
	if err := os.Link(file, was); err != nil {
		t.Skip("no second name for a file here: ", err)
	}
	if err := Save(file, Settings{Theme: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if s := Load(file); s.Theme != "Mine" {
		t.Errorf("read %q after the second save", s.Theme)
	}
	if s := Load(was); s.Theme != "Nord" {
		t.Errorf("the file as it was reads %q: it was written over", s.Theme)
	}
	if left, _ := os.ReadDir(filepath.Dir(file)); len(left) != 1 {
		t.Errorf("beside the settings are left %v", left)
	}
}

// A file that cannot be read gives the defaults, which the app then
// saves: what it held is kept beside it first, not lost to them.
func TestAFileThatCannotBeReadIsKeptAside(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	cut := `{"theme": "Nord", "identities": [{"name": "Ada", "em`
	os.WriteFile(file, []byte(cut), 0o644)
	if err := Save(file, Load(file)); err != nil {
		t.Fatal(err)
	}
	if kept, err := os.ReadFile(file + Unreadable); err != nil || string(kept) != cut {
		t.Errorf("kept aside %q, %v", kept, err)
	}

	// One that reads leaves nothing aside.
	other := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(other, []byte(`{"theme": "Nord"}`), 0o644)
	Load(other)
	if _, err := os.Stat(other + Unreadable); err == nil {
		t.Error("a file that reads was kept aside")
	}
}

// A file that is a link to another is saved where it leads, the link
// left as it is, and a file keeps who may read it.
func TestSavingFollowsALinkAndKeepsWhoMayRead(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "settings.json")
	if err := os.WriteFile(real, []byte(`{"theme": "Nord"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no links here: ", err)
	}
	if err := Save(link, Settings{Theme: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is no longer one: %v, %v", info.Mode(), err)
	}
	if s := Load(real); s.Theme != "Mine" {
		t.Errorf("where the link leads reads %q", s.Theme)
	}
	if info, err := os.Stat(real); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("who may read it: %v, %v", info.Mode().Perm(), err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Errorf("left beside them: %v", left)
	}
}

// What was kept aside of a file that could not be read stays as it was
// kept first: read again while it cannot be, as at each start, another
// is not written over it.
func TestWhatWasKeptAsideFirstStays(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"theme": "Nord", "em`), 0o644)
	Load(file)
	os.WriteFile(file, []byte(`{"the`), 0o644)
	Load(file)
	if kept, err := os.ReadFile(file + Unreadable); err != nil || string(kept) != `{"theme": "Nord", "em` {
		t.Errorf("kept aside %q, %v", kept, err)
	}
}
