package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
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
	// Windows has for a file only whether it may be written.
	if info, err := os.Stat(real); err != nil || info.Mode().Perm() != 0o600 && runtime.GOOS != "windows" {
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
	os.Remove(file + Unreadable)
}

// Where no file can be made beside the settings, they are written over
// as they were before.
func TestSavingWhereNoFileCanBeMadeBeside(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	file := filepath.Join(dir, "settings.json")
	if err := Save(file, Settings{Theme: "Nord"}); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if f, err := os.CreateTemp(dir, "x"); err == nil {
		f.Close()
		t.Skip("a file can be made here all the same")
	}
	if err := Save(file, Settings{Theme: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if s := Load(file); s.Theme != "Mine" {
		t.Errorf("read %q", s.Theme)
	}
}

// Another file that cannot be read, later, is kept aside too: beside the
// first, not over it and not left to be lost.
func TestAnotherThatCannotBeReadIsKeptAsideToo(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	os.WriteFile(file, []byte(`{"theme": "Nord", "em`), 0o644)
	Load(file)
	os.WriteFile(file, []byte(`{"theme": "Mine", "id`), 0o644)
	Load(file)
	Load(file) // the same again is kept once
	var kept []string
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		if e.Name() != "settings.json" {
			data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			kept = append(kept, string(data))
		}
	}
	slices.Sort(kept)
	if want := []string{`{"theme": "Mine", "id`, `{"theme": "Nord", "em`}; !slices.Equal(kept, want) {
		t.Errorf("kept aside %q", kept)
	}
}

// A file left by a saving that was stopped before it took the place of
// the settings is removed by a later one.
func TestWhatASavingStoppedLeftIsRemoved(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	left := filepath.Join(dir, "settings.json.123.tmp")
	os.WriteFile(left, []byte("{"), 0o644)
	long := time.Now().Add(-time.Hour)
	os.Chtimes(left, long, long)
	if err := Save(file, Settings{Theme: "Nord"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := os.ReadDir(dir); len(all) != 1 {
		t.Errorf("left %v", all)
	}
}

// The files a saving that was stopped left are looked for beside the
// settings alone: marks in the name of where they are, which stand for
// other letters where files are looked for by name, lead nowhere else.
func TestWhatASavingLeftIsLookedForBesideTheSettingsAlone(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "a", "settings.json.123.tmp")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte("another's"), 0o644)
	long := time.Now().Add(-time.Hour)
	os.Chtimes(other, long, long)
	if err := Save(filepath.Join(dir, "[ab]", "settings.json"), Settings{Theme: "Nord"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("a file of another directory was removed")
	}
}

// Settings that may not be written are not saved over: a file that may
// be is not put in the place of one that may not.
func TestSettingsThatMayNotBeWrittenAreNotSavedOver(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(file, []byte(`{"theme": "Nord"}`), 0o444)
	if f, err := os.OpenFile(file, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("it may be written here all the same")
	}
	if err := Save(file, Settings{Theme: "Mine"}); err == nil {
		t.Error("saved")
	}
	if s := Load(file); s.Theme != "Nord" {
		t.Errorf("read %q", s.Theme)
	}
}

// A link that leads to no file yet is saved through: the file is made
// where it leads, and the link is one still.
func TestSavingThroughALinkToNoFileYet(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "settings.json")
	if err := os.Symlink("real.json", link); err != nil {
		t.Skip("no links here: ", err)
	}
	if err := Save(link, Settings{Theme: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is no longer one: %v", err)
	}
	if s := Load(real); s.Theme != "Mine" {
		t.Errorf("where the link leads reads %q", s.Theme)
	}
}
