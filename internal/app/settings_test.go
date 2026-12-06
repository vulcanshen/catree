package app

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git/gittest"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

func TestGraphSettings(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	if a.Settings.DotNodes() || a.Settings.PlainLines() {
		t.Fatal("the graph is not of paw prints by default")
	}
	// Each of the four looks draws the window another way.
	seen := map[string]string{}
	look := func(name string) {
		t.Helper()
		tt.Frame()
		pix := string(tt.Image().Pix)
		if other, ok := seen[pix]; ok {
			t.Errorf("%s looks the same as %s", name, other)
		}
		seen[pix] = name
	}
	look("paws and trails")

	a.OpenSettings()
	tt.Frame()
	// The page of how things look stays the one shown.
	wantTexts(t, tt, locales.SettingsGeneral(), locales.SettingsAppearance(), locales.SettingsLanguage())
	click(t, tt, locales.SettingsAppearance())
	// The graph's part is the last of the page, further than shows with
	// the fonts of some systems: scrolled to, each time the page opens.
	toGraph := func() {
		tt.Scroll(700, 450, 0, 400)
		tt.Frame()
	}
	toGraph()
	wantTexts(t, tt, locales.SettingsNodes(), locales.SettingsLines())
	// Paw prints with lines between them.
	click(t, tt, locales.SettingsLinesLines())
	if a.Settings.DotNodes() || !a.Settings.PlainLines() || len(saved) != 1 || saved[0].GraphLine != settings.LineLine {
		t.Fatalf("settings %+v, saved %+v", a.Settings, saved)
	}
	click(t, tt, locales.SettingsDone())
	if a.settingsUI {
		t.Error("the dialog is still open")
	}
	look("paws and lines")

	// Cmd+, opens the dialog too.
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	toGraph()
	click(t, tt, locales.SettingsNodesDots())
	click(t, tt, locales.SettingsDone())
	look("dots and lines")

	a.OpenSettings()
	tt.Frame()
	toGraph()
	click(t, tt, locales.SettingsLinesTrail())
	click(t, tt, locales.SettingsDone())
	look("dots and trails")
	if !a.Settings.DotNodes() || a.Settings.PlainLines() || len(saved) != 3 {
		t.Errorf("settings %+v, saved %d times", a.Settings, len(saved))
	}
}

func TestSettingsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "catree", "settings.json")
	if s := settings.Load(file); !reflect.DeepEqual(s, settings.Settings{}) {
		t.Errorf("without a file: %+v", s)
	}
	want := settings.Settings{GraphNode: settings.NodeDot, GraphLine: settings.LineLine, Recent: []string{"/a", "/b"}}
	if err := settings.Save(file, want); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load(file); !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v", got)
	}
}

func TestThemeFollowsTheSystemOrTheSetting(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	if a.look.name != "Catppuccin Latte" {
		t.Fatalf("in a light desktop the theme is %q", a.look.name)
	}
	light := a.look.ui.Background
	tt.SetDark(true)
	tt.Frame()
	if a.look.name != "Catppuccin Mocha" || a.look.ui.Background == light || !a.look.ui.Dark {
		t.Fatalf("in a dark desktop the theme is %q", a.look.name)
	}

	// Chosen in the settings, it stays whatever the desktop is, and is kept.
	var saved []settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = append(saved, s) }
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAppearance())
	wantTexts(t, tt, locales.SettingsTheme(), locales.SettingsThemeSystem())
	click(t, tt, locales.SettingsThemeSystem()) // opens the choices
	click(t, tt, "Catppuccin Frappé")
	if a.Settings.Theme != "Catppuccin Frappé" || a.look.name != "Catppuccin Frappé" || len(saved) != 1 {
		t.Fatalf("setting %q, theme %q, saved %d times", a.Settings.Theme, a.look.name, len(saved))
	}
	click(t, tt, locales.SettingsDone())
	tt.SetDark(false)
	tt.Frame()
	if a.look.name != "Catppuccin Frappé" {
		t.Errorf("the theme followed the desktop to %q", a.look.name)
	}

	// Back to following it.
	a.OpenSettings()
	tt.Frame()
	click(t, tt, "Catppuccin Frappé")
	click(t, tt, locales.SettingsThemeSystem())
	if a.Settings.Theme != "" || a.look.name != "Catppuccin Latte" {
		t.Errorf("setting %q, theme %q", a.Settings.Theme, a.look.name)
	}

	// Following it, which dark theme shows while it is dark is chosen
	// among the dark ones, and which light one while it is light among
	// the light ones. A light system keeps its own.
	tt.Frame()
	wantTexts(t, tt, locales.SettingsThemeDark(), "Catppuccin Mocha", locales.SettingsThemeLight())
	click(t, tt, "Catppuccin Mocha")
	click(t, tt, "Catppuccin Macchiato")
	if a.Settings.ThemeDark != "Catppuccin Macchiato" || a.Settings.Theme != "" || a.look.name != "Catppuccin Latte" {
		t.Fatalf("for a dark system %q, the theme %q, shown %q", a.Settings.ThemeDark, a.Settings.Theme, a.look.name)
	}
	tt.SetDark(true)
	tt.Frame()
	if a.look.name != "Catppuccin Macchiato" {
		t.Errorf("the system dark, the theme is %q", a.look.name)
	}
	tt.SetDark(false)
	tt.Frame()
	if a.look.name != "Catppuccin Latte" {
		t.Errorf("the system light again, the theme is %q", a.look.name)
	}
	// A theme chosen, there is nothing to follow, and nothing to say of it.
	click(t, tt, locales.SettingsThemeSystem())
	click(t, tt, "Catppuccin Frappé")
	tt.Frame()
	if tt.HasText(locales.SettingsThemeDark()) {
		t.Error("a theme chosen, the one of a dark system is asked for")
	}
}

func TestADiffTakesTheTheme(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	click(t, tt, "Describe the project")
	click(t, tt, "notes.txt")
	if a.diff == nil || a.diff.Theme != a.look.editor {
		t.Fatal("the diff has not the theme")
	}
	a.Settings.Theme = "Catppuccin Macchiato"
	tt.Frame()
	if a.diff.Theme != a.look.editor || a.look.name != "Catppuccin Macchiato" {
		t.Error("the diff kept the theme it opened with")
	}
}

func TestLanguageAndText(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	var saved settings.Settings
	a.OnSettings = func(s settings.Settings) { saved = s }
	a.OpenSettings()
	tt.Frame()
	// The languages go by their own names, whatever the app shows.
	wantTexts(t, tt, locales.SettingsLanguage(), locales.SettingsLanguageSystem())
	click(t, tt, locales.SettingsAppearance())
	wantTexts(t, tt, locales.SettingsFont(), locales.SettingsCodeFont(), locales.SettingsFontSize())

	// A larger text is larger everywhere: in the widgets, and in what the
	// app sizes itself.
	a.Settings.FontSize = 18
	a.changed()
	tt.Frame()
	if saved.FontSize != 18 || a.look.ui.FontSize != 18 || textScale <= 1 {
		t.Errorf("saved %+v, theme %v, scale %v", saved, a.look.ui.FontSize, textScale)
	}
	a.Settings.FontSize, a.Settings.CodeFont = 0, "Menlo"
	a.changed()
	tt.Frame()
	if textScale != 1 || mono() != "Menlo" {
		t.Errorf("scale %v, code font %q", textScale, mono())
	}
	a.Settings.CodeFont = ""
	tt.Frame()
	if mono() != "monospace" {
		t.Errorf("code font %q", mono())
	}
}

// Who is asked for the pictures of authors is said with the accounts: the
// host, then Gravatar, unless the user says otherwise. One whose picture
// does not show is led to where to get one.
func TestThePicturesAreAskedForAsTheAccountsSay(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	a.Accounts = &Accounts{Token: func(string) string { return "" }}
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAccounts())
	tt.Scroll(700, 430, 0, 400) // under the accounts
	tt.Frame()
	wantTexts(t, tt, locales.SettingsAvatars(), locales.SettingsAvatarsAnywhere())
	click(t, tt, locales.SettingsAvatarsMake())
	if len(opened) != 1 || opened[0] != "https://gravatar.com" {
		t.Errorf("opened %q", opened)
	}
}

// The page of the accounts lists the hosts and says who is signed in on
// each. Signing in shows the code the host wants and opens its page;
// once the user said yes there, the account is theirs.
func TestTheAccountsOfTheHosts(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "git@code.example.org:team/engine.git")
	a, tt := open(t, s)
	tokens := map[string]string{"github.com": "kept"}
	var saved settings.Settings
	a.OnSettings = func(set settings.Settings) { saved = set }
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	// A sign-in waits for the user until the test lets it end.
	var shown func()
	answer := error(nil)
	a.Go = func(f func()) { f() }
	a.Accounts = &Accounts{
		ClientIDs: map[string]string{"github.com": "hub"},
		Token:     func(host string) string { return tokens[host] },
		SignIn: func(ctx context.Context, kind forge.Kind, host, clientID string, show func(code, address string)) error {
			show("WDJB-MJHT", "https://"+host+"/device?user_code=WDJB-MJHT")
			shown()
			if answer == nil && ctx.Err() == nil {
				tokens[host] = string(kind) + " token of " + clientID
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return answer
		},
		SignOut: func(host string) error {
			delete(tokens, host)
			return nil
		},
		Login: func(kind forge.Kind, host, token string) (string, error) { return "ada-on-" + string(kind), nil },
	}
	shown = func() {}
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAccounts())
	tt.Frame()
	wantTexts(t, tt, "github.com", "gitlab.com", locales.AccountSignedIn("ada-on-github"), locales.AccountNone(),
		locales.AccountSignOut(), locales.AccountNoClient("gitlab.com"))
	if tt.HasText("code.example.org") {
		t.Fatal("a host nobody said the kind of is listed")
	}

	// A host of one's own, once added with what it knows the app by, is
	// the repository's.
	a.Accounts.host, a.Accounts.client = "https://Code.Example.org/", " app-id "
	tt.Frame()
	click(t, tt, locales.AccountAddHost())
	tt.Frame()
	if saved.Hosts["code.example.org"] != "gitlab" || saved.Clients["code.example.org"] != "app-id" {
		t.Fatalf("saved %+v, %+v", saved.Hosts, saved.Clients)
	}
	a.Load()
	tt.Frame()
	if a.forge.Host != "code.example.org" || a.forge.Kind != forge.GitLab || a.forge.Path() != "team/engine" {
		t.Errorf("the repository is on %+v", a.forge)
	}
	row := a.account("code.example.org")

	// While the host waits for the user, the code shows, copied, and the
	// page is open.
	shown = func() {
		tt.Frame()
		tt.Frame()
		wantTexts(t, tt, "WDJB-MJHT", locales.AccountWaiting("code.example.org"), locales.AccountOpenAgain())
		if tt.Clipboard() != "WDJB-MJHT" || len(opened) != 1 || opened[0] != "https://code.example.org/device?user_code=WDJB-MJHT" {
			t.Errorf("copied %q, opened %q", tt.Clipboard(), opened)
		}
	}
	a.signIn("code.example.org")
	tt.Frame()
	if tokens["code.example.org"] != "gitlab token of app-id" || row.login != "ada-on-gitlab" || row.code != "" || row.busy {
		t.Fatalf("tokens %q, row %+v", tokens, row)
	}
	wantTexts(t, tt, locales.AccountSignedIn("ada-on-gitlab"))

	// Signed out, there is none again; a sign-in the user refuses says so,
	// and one given up says nothing.
	a.signOut("code.example.org")
	tt.Frame()
	if tokens["code.example.org"] != "" || row.login != "" || row.has {
		t.Errorf("signed out: tokens %q, row %+v", tokens, row)
	}
	shown, answer = func() {}, forge.ErrDenied
	a.signIn("code.example.org")
	tt.Frame()
	wantTexts(t, tt, locales.AccountDenied())
	shown, answer = func() { row.cancel() }, nil
	a.signIn("code.example.org")
	tt.Frame()
	if row.err != "" || row.has || row.busy || tokens["code.example.org"] != "" {
		t.Errorf("given up: row %+v, tokens %q", row, tokens)
	}
}

// A host of one's own that nobody registered the app on takes a token
// the user makes there: the page says how, and opens where.
func TestATokenForAHostOfOnesOwn(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	tokens := map[string]string{}
	var opened []string
	a.OpenURL = func(address string) { opened = append(opened, address) }
	a.Accounts = &Accounts{
		Token: func(host string) string { return tokens[host] },
		Save: func(kind forge.Kind, host, token string) error {
			tokens[host] = string(kind) + ":" + token
			return nil
		},
		SignOut: func(host string) error {
			delete(tokens, host)
			return nil
		},
		Login: func(kind forge.Kind, host, token string) (string, error) {
			if token == "gitlab:bad" {
				return "", forge.ErrRefused
			}
			return "grace", nil
		},
	}
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAccounts())
	// The two everybody uses never ask for a token.
	if tt.HasText(locales.AccountTokenOpen()) {
		t.Fatal("a token is asked for on github.com or gitlab.com")
	}
	a.Accounts.host = "git.example.org"
	tt.Frame()
	click(t, tt, locales.AccountAddHost())
	tt.Frame()
	if a.Settings.Hosts["git.example.org"] != "gitlab" || a.Settings.Clients["git.example.org"] != "" {
		t.Fatalf("settings %+v %+v", a.Settings.Hosts, a.Settings.Clients)
	}
	wantTexts(t, tt, locales.AccountTokenSteps("git.example.org", "api, read_repository, write_repository"))
	tt.Scroll(700, 430, 0, 150) // under the hosts all know
	tt.Frame()
	click(t, tt, locales.AccountTokenOpen())
	if len(opened) != 1 || opened[0] != "https://git.example.org/-/user_settings/personal_access_tokens?name=Catree&scopes=api,read_repository,write_repository" {
		t.Errorf("opened %q", opened)
	}
	row := a.account("git.example.org")
	// One the host refuses says so, and the way to make another stays.
	row.input = "bad"
	tt.Frame()
	// Further down the page than the dialog is high.
	tt.Scroll(700, 430, 0, 400)
	tt.Frame()
	click(t, tt, locales.AccountSave())
	tt.Frame()
	wantTexts(t, tt, locales.AccountRefused(), locales.AccountTokenOpen())
	row.input = " good "
	tt.Frame()
	click(t, tt, locales.AccountSave())
	tt.Frame()
	if tokens["git.example.org"] != "gitlab:good" || row.login != "grace" || row.input != "" {
		t.Fatalf("tokens %q, row %+v", tokens, row)
	}
	wantTexts(t, tt, locales.AccountSignedIn("grace"), locales.AccountSignOut())
	if tt.HasText(locales.AccountTokenOpen()) {
		t.Error("signed in, the way to make a token still shows")
	}

	// A host without https, by its number and port, is added as it is
	// typed, says what that means, and is the one of a remote by ssh.
	a.Accounts.host = "HTTP://10.0.0.5:8080/"
	tt.Frame()
	click(t, tt, locales.AccountAddHost())
	tt.Frame()
	if a.Settings.Hosts["http://10.0.0.5:8080"] != "gitlab" {
		t.Fatalf("settings %+v", a.Settings.Hosts)
	}
	wantTexts(t, tt, "http://10.0.0.5:8080", locales.AccountPlain())
	tt.Scroll(700, 430, 0, 100)
	tt.Frame()
	opened = nil
	click(t, tt, locales.AccountTokenOpen())
	if len(opened) != 1 || !strings.HasPrefix(opened[0], "http://10.0.0.5:8080/-/user_settings/personal_access_tokens?") {
		t.Errorf("opened %q", opened)
	}
	if got, ok := forge.Parse("git@10.0.0.5:team/engine.git", a.kinds()); !ok || got.Host != "http://10.0.0.5:8080" || got.Kind != forge.GitLab {
		t.Errorf("the remote is on %+v, %v", got, ok)
	}

	// Taken off the list, a host is signed out of too. Its row is above
	// what the page was scrolled to.
	tt.Scroll(700, 430, 0, -400)
	tt.Frame()
	click(t, tt, locales.AccountRemoveHost("git.example.org"))
	tt.Frame()
	if _, kept := tokens["git.example.org"]; kept || a.Settings.Hosts["git.example.org"] != "" {
		t.Errorf("removed: tokens %q, hosts %+v", tokens, a.Settings.Hosts)
	}
}

// A repository on a host the user is not signed in on says so in the
// sidebar, where a click leads to the accounts; signed in, it no longer
// does.
func TestTheSidebarLeadsToTheSignIn(t *testing.T) {
	s := gittest.Sample(t)
	s.Git("remote", "add", "origin", "https://github.com/ada/engine.git")
	a, tt := open(t, s)
	token := ""
	a.Accounts = &Accounts{
		ClientIDs: map[string]string{"github.com": "hub"},
		Token:     func(host string) string { return token },
		Login:     func(forge.Kind, string, string) (string, error) { return "ada", nil },
	}
	a.Load()
	tt.Frame()
	a.show(screenPulls)
	tt.Frame()
	click(t, tt, locales.SidebarSignIn("github.com"))
	tt.Frame()
	if !a.settingsUI || a.settingsTab != settingsAccounts {
		t.Fatalf("the settings: open %v, page %d", a.settingsUI, a.settingsTab)
	}
	wantTexts(t, tt, locales.AccountSignIn())
	token = "kept"
	a.check("github.com", a.account("github.com"))
	a.settingsUI = false
	tt.Frame()
	if tt.HasText(locales.SidebarSignIn("github.com")) {
		t.Error("signed in, the screen still says to sign in")
	}
}

// Among the themes to choose, those the user added come first, over
// those that come with the app.
func TestTheThemesOfTheUserComeFirst(t *testing.T) {
	a, tt := open(t, gittest.Sample(t))
	mine := *theme.Named(a.Themes, "Nord") // a copy of one, under a name of its own
	mine.Name, mine.File = "Zebra of mine", "zebra.json"
	a.Themes = append(slices.Clone(a.Themes), mine)
	a.OpenSettings()
	tt.Frame()
	click(t, tt, locales.SettingsAppearance())
	click(t, tt, locales.SettingsThemeSystem()) // opens the choices
	texts := tt.Texts()
	own, first := slices.Index(texts, "Zebra of mine"), slices.Index(texts, "Catppuccin Frappé")
	if own < 0 || first < 0 || own > first {
		t.Fatalf("the user's is at %d and the first of the app's at %d, among %q", own, first, texts)
	}
	click(t, tt, "Zebra of mine")
	if a.Settings.Theme != "Zebra of mine" {
		t.Errorf("chosen, the setting is %q", a.Settings.Theme)
	}
}

// Over the message of a commit, the user goes from writing it to how it
// will read and back: with nothing written there is nothing to read.
func TestTheMessageIsReadFromOverIt(t *testing.T) {
	a, tt := open(t, dirty(t))
	click(t, tt, "Uncommitted changes")
	tt.Frame()
	wantTip(t, tt, locales.PreviewTitle(), locales.OffNothingToRead())
	click(t, tt, locales.PreviewTitle())
	tt.Frame()
	if a.messageRead {
		t.Fatal("nothing written, and it is read")
	}
	a.message = "Say it\n\nWith a **bold** word"
	tt.Frame()
	click(t, tt, locales.PreviewTitle())
	tt.Frame()
	if !a.messageRead {
		t.Fatal("it is not read")
	}
	click(t, tt, locales.PreviewEdit())
	tt.Frame()
	if a.messageRead {
		t.Fatal("it is still read")
	}
}
