package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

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
	// SignOut forgets the token of a host.
	SignOut func(host string) error
	// Login returns the name of the account a token is of.
	Login func(kind forge.Kind, host, token string) (string, error)
	// Pulls returns the requests to merge of a repository that are open.
	Pulls func(repo forge.Repo) ([]forge.Pull, error)

	rows map[string]*account
	// The host being added, of what kind, and what it knows the app by.
	host, kind, client string
}

// An account is what the settings show of a host.
type account struct {
	asked bool
	has   bool // a token is kept for the host
	login string
	err   string
	busy  bool
	// A sign-in under way: the code the host wants, the page to give it
	// on, whether the page is still to open, and what gives up.
	code, address string
	open          bool
	cancel        context.CancelFunc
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
	if strings.Contains(host, "gitlab") {
		return forge.GitLab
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
			row.has, row.login, row.err, row.busy = token != "", login, "", false
			switch {
			case errors.Is(err, forge.ErrRefused):
				row.err = locales.AccountRefused()
			case err != nil:
				row.err = locales.AccountUnreachable(err.Error())
			}
		})
	})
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
			}
			row.busy = false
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
	for _, host := range a.hosts() {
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
				case row.has:
					if ui.Button(hc.Key("out"), locales.AccountSignOut()).Disabled(row.busy).Clicked() {
						a.later(func() { a.signOut(host) })
					}
				default:
					if ui.PrimaryButton(hc.Key("in"), locales.AccountSignIn()).Disabled(row.busy || a.clientID(host) == "").Clicked() {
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
			case row.err != "":
				ui.Text(hc, row.err).FontSize(fs(12)).TextColor(t.Danger)
			case !row.has && a.clientID(host) == "":
				ui.Text(hc, locales.AccountNoClient(host)).FontSize(fs(12)).TextColor(t.TextMuted)
			}
		})
	}
	// A host of one's own: its name does not say what it is, and it knows
	// the app only by what somebody registered there.
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("host"), &acc.host).Label(locales.AccountHost()).Placeholder(locales.AccountHostPlaceholder()).Grow(1).Shrink(1).Basis(0)
		kinds := []string{"GitLab", "GitHub Enterprise"}
		if acc.kind == "" {
			acc.kind = kinds[0]
		}
		ui.Select(c, &acc.kind, kinds).Label(locales.AccountKind()).Width(fs(150))
		ui.TextInput(c.Key("client"), &acc.client).Label(locales.AccountClient()).Placeholder(locales.AccountClient()).Font(mono()).Width(fs(150))
		host := strings.ToLower(strings.TrimSpace(acc.host))
		host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://"), "/")
		client := strings.TrimSpace(acc.client)
		bad := host == "" || client == "" || strings.ContainsAny(host, "/ ") || slices.Contains(a.hosts(), host)
		if ui.Button(c, locales.AccountAddHost()).Disabled(bad).Clicked() {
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
				a.Settings.Hosts[host], a.Settings.Clients[host] = string(kind), client
				acc.host, acc.client = "", ""
				a.changed()
			})
		}
	})
	ui.Text(c, locales.AccountOwnHint()).FontSize(fs(11)).TextColor(t.TextMuted)
}
