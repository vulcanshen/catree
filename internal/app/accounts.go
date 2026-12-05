package app

import (
	"context"
	"errors"
	"github.com/vulcanshen/catree/internal/settings"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// Accounts are the user's on the hosts of repositories, one a host,
// which the repositories of a window share. The window sets what talks
// to the system and to the hosts; all of it may be slow, and is called
// off the UI thread.
type Accounts struct {
	// ClientIDs are what the hosts everybody uses know the app by, by
	// host. A host of one's own has its in the settings.
	ClientIDs map[string]string
	// Token returns what a host lets the user in with, "" for none: the
	// app's own, from a sign-in here, and no other program's.
	Token func(host string) string
	// SignIn signs the user in on a host, where they say in their browser
	// that the app may act for them: it calls show with the code the host
	// wants and the page to give it on, waits for the user, and keeps the
	// token. Ending ctx gives up.
	SignIn func(ctx context.Context, kind forge.Kind, host, clientID string, show func(code, address string)) error
	// Save keeps a token the user made on a host of their own, where
	// nobody registered the app for them to sign in.
	Save func(kind forge.Kind, host, token string) error
	// SignOut forgets the token of a host.
	SignOut func(host string) error
	// Login returns the name of the account a token is of.
	Login func(kind forge.Kind, host, token string) (string, error)
	// Pulls returns the requests to merge of a repository that are open.
	// Read a page after another, those there are so far are given to
	// sofar before each further page.
	Pulls func(repo forge.Repo, sofar func([]forge.Pull)) ([]forge.Pull, error)
	// Past returns a page of those open no longer, merged or closed as
	// state says, and whether there are more after it.
	Past func(repo forge.Repo, state string, page int) ([]forge.Pull, bool, error)
	// Detail reads one of them, Open opens one, and Merge merges one, in
	// one of the ways of forge.
	Detail func(repo forge.Repo, number int) (*forge.PullDetail, error)
	Open   func(repo forge.Repo, n forge.NewPull) (*forge.Pull, error)
	Merge  func(repo forge.Repo, number int, how string) error
	// Comments returns what was written on a request, the oldest first,
	// and Say writes on it: a comment, or a review, one of forge.Say*.
	Comments func(repo forge.Repo, number int) ([]forge.Comment, error)
	Say      func(repo forge.Repo, number int, what, body string) error
	// LineComments returns what was written on the lines of what a
	// request changes, and SayOnLine writes there: at a place, or in
	// answer to a thread of them.
	LineComments func(repo forge.Repo, number int) ([]forge.LineComment, error)
	SayOnLine    func(repo forge.Repo, d *forge.PullDetail, at forge.Place, thread, body string) error
	// Resolve says a talk on the lines of a request is settled, or is
	// not after all.
	Resolve func(repo forge.Repo, number int, thread string, resolved bool) error
	// Apply makes the lines of a file of a request what somebody
	// suggested, in a commit on its branch.
	Apply func(repo forge.Repo, d *forge.PullDetail, path string, s forge.Suggestion, credit string) error
	// Review sends together what was written on the lines of a request
	// and kept until then.
	Review func(repo forge.Repo, d *forge.PullDetail, drafts []forge.Draft) error
	// Repos returns the repositories the account signed in on a host can
	// reach, none when nobody is signed in there. Those read so far are
	// given to sofar before each further page.
	Repos func(kind forge.Kind, host string, sofar func([]forge.Listed)) ([]forge.Listed, error)
	// SetDraft makes one a draft, or ready to be merged.
	SetDraft func(repo forge.Repo, d *forge.PullDetail, draft bool) error

	rows map[string]*account
	// The host being added, of what kind, and what it knows the app by.
	host, kind, client string
}

// An account is what the settings show of a host.
type account struct {
	asked bool
	known bool // whether there is a token has been read
	has   bool // a token is kept for the host
	login string
	err   string
	busy  bool
	away  bool // the host did not answer: what is kept may well be right
	// A sign-in under way: the code the host wants, the page to give it
	// on, whether the page is still to open, and what gives up.
	code, address string
	open          bool
	cancel        context.CancelFunc
	input         string // a token being pasted, for a host without sign-in
}

// kinds are the hosts of one's own and what they are, for forge.Parse.
func (a *App) kinds() map[string]forge.Kind {
	kinds := map[string]forge.Kind{}
	for host, kind := range a.Settings.Hosts {
		kinds[host] = forge.Kind(kind)
	}
	return kinds
}

// kindOf is the kind of a host the settings list.
func (a *App) kindOf(host string) forge.Kind {
	if kind := a.Settings.Hosts[host]; kind != "" {
		return forge.Kind(kind)
	}
	if host == a.forge.Host {
		return a.forge.Kind
	}
	if strings.Contains(host, "gitlab") || !strings.Contains(host, "github") {
		return forge.GitLab // what a host of one's own most often is
	}
	return forge.GitHub
}

// clientID is what a host knows the app by, "" when it does not.
func (a *App) clientID(host string) string {
	if id := a.Settings.Clients[host]; id != "" {
		return id
	}
	if a.Accounts == nil {
		return ""
	}
	return a.Accounts.ClientIDs[host]
}

// hosts are those the settings list: that of the repository first, the
// two everybody knows, then the user's own.
func (a *App) hosts() []string {
	hosts := []string{}
	add := func(host string) {
		if host != "" && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	add(a.forge.Host)
	add("github.com")
	add("gitlab.com")
	for _, host := range slices.Sorted(maps.Keys(a.Settings.Hosts)) {
		add(host)
	}
	return hosts
}

// account returns what is known of a host, asking for it the first time.
func (a *App) account(host string) *account {
	acc := a.Accounts
	if acc.rows == nil {
		acc.rows = map[string]*account{}
	}
	row := acc.rows[host]
	if row == nil {
		row = &account{}
		acc.rows[host] = row
	}
	if !row.asked && acc.Token != nil {
		row.asked = true
		a.check(host, row)
	}
	return row
}

// check reads the token of a host and asks the host whose it is.
func (a *App) check(host string, row *account) {
	acc, kind := a.Accounts, a.kindOf(host)
	a.Go(func() {
		token := acc.Token(host)
		login, err := "", error(nil)
		if token != "" && acc.Login != nil {
			login, err = acc.Login(kind, host, token)
		}
		a.Post(func() {
			// Signed in or out since it was last read, not read for the
			// first time: the pictures there are were asked for as now.
			if row.known && row.has != (token != "") && a.Pictures != nil {
				a.Pictures.forget()
			}
			row.has, row.login, row.err, row.busy, row.away = token != "", login, "", false, false
			if !row.known || host == a.forge.Host {
				// The sidebar says to sign in, or no longer does.
				row.known = true
				a.setRefs(a.refs)
			}
			switch {
			case errors.Is(err, forge.ErrRefused):
				row.err = locales.AccountRefused()
			case err != nil:
				row.err, row.away = locales.AccountUnreachable(err.Error()), true
				a.failed(applog.Forge, err, host+": "+row.err)
			}
		})
	})
}

// signedOut reports whether the repository is on a host the user could
// sign in on, and has not.
func (a *App) signedOut() bool {
	acc := a.Accounts
	if a.forge.Host == "" || acc == nil || acc.Token == nil {
		return false
	}
	// Not while there is no way to: the app is not known there yet.
	if a.clientID(a.forge.Host) == "" && !a.pastes(a.forge.Host) {
		return false
	}
	row := acc.rows[a.forge.Host]
	return row != nil && row.known && !row.has
}

// signIn signs the user in on a host: the page of the host opens in
// their browser with the code, which shows here too until they said yes.
func (a *App) signIn(host string) {
	acc, row := a.Accounts, a.account(host)
	id := a.clientID(host)
	if acc.SignIn == nil || row.busy || id == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	row.busy, row.err, row.cancel = true, "", cancel
	kind := a.kindOf(host)
	a.Go(func() {
		err := acc.SignIn(ctx, kind, host, id, func(code, address string) {
			a.Post(func() { row.code, row.address, row.open = code, address, true })
		})
		a.Post(func() {
			cancel()
			row.code, row.address, row.open, row.cancel = "", "", false, nil
			switch {
			case err == nil:
				a.check(host, row)
				// What nobody could read before may be read now.
				a.pullsAt = a.pullsAt.Add(-pullsFor)
				a.loadPulls()
				return
			case errors.Is(err, context.Canceled):
			case errors.Is(err, forge.ErrDenied):
				row.err = locales.AccountDenied()
			case errors.Is(err, forge.ErrExpired):
				row.err = locales.AccountExpired()
			case errors.Is(err, forge.ErrNoDevice):
				row.err = locales.AccountNoDevice(host)
			default:
				row.err = locales.AccountUnreachable(err.Error())
				a.failed(applog.Forge, err, host+": "+row.err)
			}
			row.busy = false
		})
	})
}

// pastes reports whether the user gives a host a token they made there:
// a host of one's own, listed or told by the remote of the repository,
// that knows no application of the app's to sign in with. The two
// everybody uses never take one.
func (a *App) pastes(host string) bool {
	return host != "github.com" && host != "gitlab.com" && a.clientID(host) == ""
}

// newToken is the page of a host where the user makes a token, with its
// name and what the app needs of it already chosen, and scopes are those
// as the host spells them.
func newToken(kind forge.Kind, host string) (address, scopes string) {
	if kind == forge.GitLab {
		return forge.Origin(host) + "/-/user_settings/personal_access_tokens?name=Catree&scopes=api,read_repository,write_repository",
			"api, read_repository, write_repository"
	}
	return forge.Origin(host) + "/settings/tokens/new?description=Catree&scopes=repo,read:user", "repo, read:user"
}

// saveToken keeps the token pasted for a host, then asks whose it is.
func (a *App) saveToken(host string) {
	acc, row := a.Accounts, a.account(host)
	token := strings.TrimSpace(row.input)
	if acc.Save == nil || row.busy || token == "" {
		return
	}
	row.busy = true
	kind := a.kindOf(host)
	a.Go(func() {
		err := acc.Save(kind, host, token)
		a.Post(func() {
			if err != nil {
				row.busy, row.err = false, err.Error()
				return
			}
			row.input = ""
			a.check(host, row)
			a.pullsAt = a.pullsAt.Add(-pullsFor)
			a.loadPulls()
		})
	})
}

// signOut forgets the token of a host.
func (a *App) signOut(host string) {
	acc, row := a.Accounts, a.account(host)
	if acc.SignOut == nil || row.busy {
		return
	}
	row.busy = true
	a.Go(func() {
		err := acc.SignOut(host)
		a.Post(func() {
			if err != nil {
				row.busy, row.err = false, err.Error()
				return
			}
			a.check(host, row)
		})
	})
}

// accountSettings are the hosts and the user's account on each.
func (a *App) accountSettings(c *ui.Context) {
	t := c.Theme()
	acc := a.Accounts
	if acc == nil {
		return
	}
	ui.Text(c, locales.AccountsAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	card := func(host string) {
		hc := c.Key(host)
		row := a.account(host)
		if row.open {
			// Once: the code is ready to paste, should the page want it.
			row.open = false
			c.WriteClipboard(row.code)
			a.browse(row.address)
		}
		ui.Column(hc).FillWidth().Gap(8).Padding(10).Radius(8).Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
			ui.Row(hc).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				name := "GitHub"
				if a.kindOf(host) == forge.GitLab {
					name = "GitLab"
				}
				ui.Column(hc).Gap(1).Grow(1).Shrink(1).Basis(0).Children(func() {
					ui.Row(hc).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(hc, host).Bold().SingleLine().Shrink(1)
						ui.Text(hc, name).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
					})
					switch {
					case row.code != "":
					case !row.known:
						// Not said to be signed out before it is known.
						ui.Text(hc, locales.AccountHasToken()).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine()
					case row.login != "":
						ui.Text(hc, locales.AccountSignedIn(row.login)).FontSize(fs(12)).TextColor(t.Success).SingleLine()
					case row.has && row.err == "":
						ui.Text(hc, locales.AccountHasToken()).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine()
					case row.err == "":
						ui.Text(hc, locales.AccountNone()).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine()
					}
				})
				switch {
				case row.code != "":
					if ui.Button(hc.Key("cancel"), locales.DialogCancel()).Clicked() && row.cancel != nil {
						row.cancel()
					}
				case !row.known:
				case row.has:
					if unless(hc, ui.Button(hc.Key("out"), locales.AccountSignOut()), why(row.busy, locales.OffBusy())).Clicked() {
						a.later(func() { a.signOut(host) })
					}
				case a.pastes(host):
				default:
					if unless(hc, ui.PrimaryButton(hc.Key("in"), locales.AccountSignIn()), either(why(a.clientID(host) == "", locales.OffNoApp()), why(row.busy, locales.OffBusy()))).Clicked() {
						a.later(func() { a.signIn(host) })
					}
				}
				if _, own := a.Settings.Hosts[host]; own && row.code == "" {
					if closeButton(hc, locales.AccountRemoveHost(host), t.TextMuted) {
						a.later(func() {
							delete(a.Settings.Hosts, host)
							delete(a.Settings.Clients, host)
							a.changed()
							if row.has {
								a.signOut(host)
							}
						})
					}
				}
			})
			if forge.Plain(host) {
				ui.Text(hc, locales.AccountPlain()).FontSize(fs(12)).TextColor(t.Warning)
			}
			switch {
			case row.code != "":
				// Waiting for the user, in their browser.
				ui.Row(hc).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(hc, row.code).Font(mono()).FontSize(fs(20)).Bold().Selectable().Shrink(0).
						Padding(4, 10).Radius(6).Background(theme.Mix(t.Background, t.Accent, 0.18))
					ui.Text(hc, locales.AccountWaiting(host)).FontSize(fs(12)).TextColor(t.TextMuted).Grow(1).Shrink(1).Basis(0)
				})
				address := row.address
				link := ui.Text(hc, locales.AccountOpenAgain()).FontSize(fs(12)).TextColor(t.Accent).Role(ui.RoleButton).
					Cursor(ui.CursorPointer).AlignSelf(ui.Start)
				if link.Hovered() {
					link.Underline()
				}
				if link.Clicked() {
					a.browse(address)
				}
			case !row.known:
			case row.err != "" && (!a.pastes(host) || row.away):
				// A host that did not answer needs no other token.
				ui.Text(hc, row.err).FontSize(fs(12)).TextColor(t.Danger)
			case a.pastes(host) && (!row.has || row.err != ""):
				// How to make a token, step by step, then where it goes.
				if row.err != "" {
					ui.Text(hc, row.err).FontSize(fs(12)).TextColor(t.Danger)
				}
				address, scopes := newToken(a.kindOf(host), host)
				ui.Text(hc, locales.AccountTokenSteps(host, scopes)).FontSize(fs(12)).TextColor(t.TextMuted)
				// The step to take stands out: the page first, then, once a
				// token is pasted, the saving of it.
				pasted := strings.TrimSpace(row.input) != ""
				button := ui.PrimaryButton
				if pasted {
					button = ui.Button
				}
				if button(hc.Key("make"), locales.AccountTokenOpen()).AlignSelf(ui.Start).Clicked() {
					a.browse(address)
				}
				ui.Row(hc).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(hc, &row.input).Password().Label(locales.AccountToken(host)).Placeholder(locales.AccountTokenPlaceholder()).
						Font(mono()).Grow(1).Shrink(1).Basis(0)
					save := ui.Button
					if pasted {
						save = ui.PrimaryButton
					}
					if unless(hc, save(hc.Key("save"), locales.AccountSave()), either(why(!pasted, locales.OffNoToken()), why(row.busy, locales.OffBusy()))).Clicked() {
						a.later(func() { a.saveToken(host) })
					}
				})
			case !row.has && a.clientID(host) == "":
				ui.Text(hc, locales.AccountNoClient(host)).FontSize(fs(12)).TextColor(t.TextMuted)
			}
		})
	}
	heading := func(title string) {
		group(c)
		ui.Text(c, title).FontSize(fs(13)).Bold()
	}
	// Those everybody knows first, then the hosts of one's own, with
	// what adds another.
	public := func(host string) bool { return host == "github.com" || host == "gitlab.com" }
	for _, host := range a.hosts() {
		if public(host) {
			card(host)
		}
	}
	// A host of one's own: its name does not say what it is, and it knows
	// the app only by what somebody registered there.
	heading(locales.AccountOwnTitle())
	for _, host := range a.hosts() {
		if !public(host) {
			card(host)
		}
	}
	ui.Text(c, locales.AccountOwnHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	ui.TextInput(c.Key("host"), &acc.host).Label(locales.AccountHost()).Placeholder(locales.AccountHostPlaceholder()).FillWidth()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		kinds := []string{"GitLab", "GitHub Enterprise"}
		if acc.kind == "" {
			acc.kind = kinds[0]
		}
		ui.Select(c, &acc.kind, kinds).Label(locales.AccountKind()).Width(fs(170))
		ui.TextInput(c.Key("client"), &acc.client).Label(locales.AccountClient()).Placeholder(locales.AccountClientOptional()).Grow(1).Shrink(1).Basis(0)
		// Where its pages are: a name or a number, with its port if it
		// has one, and http:// before it when it does not answer https.
		host := strings.ToLower(strings.TrimSpace(acc.host))
		host = strings.TrimSuffix(strings.TrimPrefix(host, "https://"), "/")
		client := strings.TrimSpace(acc.client)
		name := strings.TrimPrefix(host, "http://")
		bad := either(why(name == "", locales.OffNoHost()), why(strings.ContainsAny(name, "/ "), locales.OffBadHost()),
			why(slices.Contains(a.hosts(), host), locales.OffHostListed()))
		if unless(c, ui.Button(c, locales.AccountAddHost()), bad).Clicked() {
			kind := forge.GitLab
			if acc.kind != kinds[0] {
				kind = forge.GitHub
			}
			a.later(func() {
				if a.Settings.Hosts == nil {
					a.Settings.Hosts = map[string]string{}
				}
				if a.Settings.Clients == nil {
					a.Settings.Clients = map[string]string{}
				}
				a.Settings.Hosts[host] = string(kind)
				if client != "" {
					a.Settings.Clients[host] = client
				}
				acc.host, acc.client = "", ""
				a.changed()
			})
		}
	})
	// Who is asked for the pictures of authors, and what they then learn.
	heading(locales.SettingsAvatars())
	func() {
		modes := []string{"", settings.AvatarsHost, settings.AvatarsOff}
		options := []string{locales.SettingsAvatarsAnywhere(), locales.SettingsAvatarsHost(), locales.SettingsAvatarsOff()}
		chosen := options[max(0, slices.Index(modes, a.Settings.Avatars))]
		ui.Text(c, locales.SettingsAvatarsHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		if ui.Select(c, &chosen, options).Label(locales.SettingsAvatars()).Width(fs(300)).Changed() {
			a.Settings.Avatars = modes[slices.Index(options, chosen)]
			a.changed()
		}
		// Where one whose picture does not show gets one that does.
		link := ui.Text(c, locales.SettingsAvatarsMake()).FontSize(fs(11)).TextColor(t.Accent).Role(ui.RoleButton).
			Cursor(ui.CursorPointer).AlignSelf(ui.Start)
		if link.Hovered() {
			link.Underline()
		}
		if link.Clicked() {
			a.browse("https://gravatar.com")
		}
	}()
	group(c)
	// Whose the names of the hosts are, where the app names them most.
	ui.Text(c, locales.AccountMarks()).FontSize(fs(10)).TextColor(t.TextMuted)
}
