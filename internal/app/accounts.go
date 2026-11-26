package app

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// Where a token comes from.
const (
	TokenSaved = "saved" // typed here, and kept by the system
	TokenGH    = "gh"    // GitHub's command line program
	TokenGLab  = "glab"  // GitLab's
)

// Accounts are the user's on the hosts of repositories, one a host,
// which the repositories of a window share. The window sets what talks
// to the system and to the hosts; all of it may be slow, and is called
// off the UI thread.
type Accounts struct {
	// Token returns what a host lets the user in with, and where it comes
	// from, "" for none.
	Token func(host string) (token, source string)
	// Save keeps a token for a host, with the system's passwords, or
	// forgets the one kept when token is "".
	Save func(host, token string) error
	// Login returns the name of the account a token is of.
	Login func(kind forge.Kind, host, token string) (string, error)
	// Pulls returns the requests to merge of a repository that are open.
	Pulls func(repo forge.Repo) ([]forge.Pull, error)

	rows map[string]*account
	// The host being added, and of what kind.
	host string
	kind string
}

// An account is what the settings show of a host.
type account struct {
	asked  bool
	source string // where the token comes from, "" for none
	login  string
	err    string
	input  string // the token being typed
	saving bool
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
		token, source := acc.Token(host)
		login, err := "", error(nil)
		if token != "" && acc.Login != nil {
			login, err = acc.Login(kind, host, token)
		}
		a.Post(func() {
			row.source, row.login, row.err, row.saving = source, login, "", false
			switch {
			case errors.Is(err, forge.ErrRefused):
				row.err = locales.AccountRefused()
			case err != nil:
				row.err = locales.AccountUnreachable(err.Error())
			}
		})
	})
}

// saveToken keeps the token typed for a host, or forgets the one kept
// when there is none, then looks again at whose it is.
func (a *App) saveToken(host, token string) {
	acc, row := a.Accounts, a.account(host)
	if acc.Save == nil || row.saving {
		return
	}
	row.saving = true
	a.Go(func() {
		err := acc.Save(host, strings.TrimSpace(token))
		a.Post(func() {
			if err != nil {
				row.saving, row.err = false, err.Error()
				return
			}
			row.input = ""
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
		ui.Column(hc).FillWidth().Gap(6).Padding(10).Radius(8).Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
			ui.Row(hc).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				name := "GitHub"
				if a.kindOf(host) == forge.GitLab {
					name = "GitLab"
				}
				ui.Text(hc, host).Bold().SingleLine().Shrink(1)
				ui.Text(hc, name).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
				ui.Spacer(hc)
				switch {
				case row.err != "":
					ui.Text(hc, row.err).FontSize(fs(12)).TextColor(t.Danger).Shrink(1).MaxLines(2)
				case row.login != "":
					ui.Text(hc, a.signedIn(row)).FontSize(fs(12)).TextColor(t.Success).Shrink(1).SingleLine()
				case row.source != "":
					ui.Text(hc, locales.AccountHasToken()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
				default:
					ui.Text(hc, locales.AccountNone()).FontSize(fs(12)).TextColor(t.TextMuted).Shrink(1).SingleLine()
				}
				if _, own := a.Settings.Hosts[host]; own {
					if closeButton(hc, locales.AccountRemoveHost(host), t.TextMuted) {
						a.later(func() {
							delete(a.Settings.Hosts, host)
							a.changed()
							if row.source == TokenSaved {
								a.saveToken(host, "")
							}
						})
					}
				}
			})
			ui.Row(hc).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(hc, &row.input).Password().Label(locales.AccountToken(host)).Placeholder(locales.AccountTokenPlaceholder()).
					Font(mono()).Grow(1).Shrink(1).Basis(0)
				if ui.Button(hc.Key("save"), locales.AccountSave()).Disabled(strings.TrimSpace(row.input) == "" || row.saving).Clicked() {
					a.later(func() { a.saveToken(host, row.input) })
				}
				if row.source == TokenSaved {
					if ui.Button(hc.Key("forget"), locales.AccountForget()).Disabled(row.saving).Clicked() {
						a.later(func() { a.saveToken(host, "") })
					}
				}
			})
		})
	}
	// A host of one's own, whose name does not say what it is.
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &acc.host).Label(locales.AccountHost()).Placeholder(locales.AccountHostPlaceholder()).Grow(1).Shrink(1).Basis(0)
		kinds := []string{"GitLab", "GitHub Enterprise"}
		if acc.kind == "" {
			acc.kind = kinds[0]
		}
		ui.Select(c, &acc.kind, kinds).Label(locales.AccountKind()).Width(fs(170))
		host := strings.ToLower(strings.TrimSpace(acc.host))
		host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://"), "/")
		if ui.Button(c, locales.AccountAddHost()).Disabled(host == "" || strings.ContainsAny(host, "/ ") || slices.Contains(a.hosts(), host)).Clicked() {
			kind := forge.GitLab
			if acc.kind != kinds[0] {
				kind = forge.GitHub
			}
			a.later(func() {
				if a.Settings.Hosts == nil {
					a.Settings.Hosts = map[string]string{}
				}
				a.Settings.Hosts[host] = string(kind)
				acc.host = ""
				a.changed()
			})
		}
	})
}

// signedIn says whose the token is, and where it comes from when not
// from here.
func (a *App) signedIn(row *account) string {
	switch row.source {
	case TokenGH:
		return locales.AccountSignedInVia(row.login, "gh")
	case TokenGLab:
		return locales.AccountSignedInVia(row.login, "glab")
	}
	return locales.AccountSignedIn(row.login)
}
