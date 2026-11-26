package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/locales"
)

// A cloning is the dialog that copies a repository from an address into
// a directory of this computer, and what it is doing.
type cloning struct {
	open    bool
	address string
	parent  string // the directory the repository's own is made in
	name    string // the repository's directory
	named   bool   // the user typed the name: it no longer follows the address
	busy    bool
	said    string // how far git is
	err     string
	signIn  bool // the host wants the user signed in: the way there shows
	cancel  context.CancelFunc
}

// creds are what lets git in at the hosts the user is signed in on, over
// http and https: the app's own sign-ins, so that nothing else has to be
// set up for git. It may be slow, and is called off the UI thread.
func (s *Shell) creds() []git.Cred {
	if s.Accounts.Token == nil {
		return nil
	}
	hosts := []string{"github.com", "gitlab.com"}
	hosts = append(hosts, slices.Sorted(maps.Keys(s.Settings.Hosts))...)
	for _, tab := range s.tabs {
		if host := tab.forge.Host; host != "" && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	var creds []git.Cred
	for _, host := range hosts {
		token := s.Accounts.Token(host)
		if token == "" {
			continue
		}
		// The names the hosts want with a token for a password.
		user := "oauth2"
		if kind := s.Settings.Hosts[host]; kind == string(forge.GitHub) || kind == "" && strings.Contains(host, "github") {
			user = "x-access-token"
		}
		creds = append(creds, git.Cred{Origin: forge.Origin(host), User: user, Password: token})
	}
	return creds
}

// AskClone opens the dialog that clones a repository.
func (s *Shell) AskClone() {
	parent := s.Settings.CloneDir
	if parent == "" {
		parent, _ = os.UserHomeDir()
	}
	s.cloning = cloning{open: true, parent: parent}
}

// repoName is the name of the repository an address is of: what its
// directory is called unless the user says otherwise.
func repoName(address string) string {
	address = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(address), "/"), ".git")
	if i := strings.LastIndexAny(address, "/:"); i >= 0 {
		address = address[i+1:]
	}
	return address
}

// clone copies the repository, then opens it in a tab.
func (s *Shell) clone() {
	d := &s.cloning
	address, parent, name := strings.TrimSpace(d.address), strings.TrimSpace(d.parent), strings.TrimSpace(d.name)
	if d.busy || address == "" || parent == "" || name == "" {
		return
	}
	dir := filepath.Join(parent, name)
	ctx, cancel := context.WithCancel(context.Background())
	d.busy, d.err, d.signIn, d.said, d.cancel = true, "", false, "", cancel
	s.Go(func() {
		err := git.Clone(ctx, address, dir, s.creds(), func(line string) {
			s.Post(func() { s.cloning.said = line })
		})
		s.Post(func() {
			cancel()
			d := &s.cloning
			d.busy, d.said, d.cancel = false, "", nil
			switch {
			case err == nil:
				d.open = false
				s.Settings.CloneDir = parent
				s.open(dir)
				s.keep()
			case errors.Is(err, context.Canceled):
			case errors.Is(err, git.ErrAuth):
				d.err, d.signIn = locales.CloneNeedsSignIn(), true
			case errors.Is(err, git.ErrNoRepo):
				d.err = locales.CloneNotFound()
			case errors.Is(err, git.ErrExists):
				d.err = locales.CloneExists(tilde(dir))
			default:
				d.err = err.Error()
			}
		})
	})
}

// cloneView is the dialog: where from, where to, and how far it is.
func (s *Shell) cloneView(c *ui.Context, themed *App) {
	d := &s.cloning
	ui.Modal(c, &d.open, func() {
		t := c.Theme()
		if !d.named {
			d.name = repoName(d.address)
		}
		dir := filepath.Join(strings.TrimSpace(d.parent), strings.TrimSpace(d.name))
		ready := strings.TrimSpace(d.address) != "" && strings.TrimSpace(d.parent) != "" && strings.TrimSpace(d.name) != ""
		ui.Column(c).Gap(14).Width(fs(560)).Label(locales.CloneTitle()).Children(func() {
			ui.Text(c, locales.CloneTitle()).FontSize(fs(15)).Bold()
			setting(c, locales.CloneAddress(), func() {
				ui.TextInput(c.Key("address"), &d.address).Label(locales.CloneAddress()).Placeholder("https://github.com/owner/repository.git").
					AutoFocus().Disabled(d.busy).FillWidth()
			})
			setting(c, locales.CloneInto(), func() {
				ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("parent"), &d.parent).Label(locales.CloneInto()).Disabled(d.busy).Grow(1).Shrink(1).Basis(0)
					if ui.Button(c, locales.CloneBrowse()).Disabled(d.busy || s.PickFolder == nil).Clicked() {
						if picked := s.PickFolder(); picked != "" {
							d.parent = picked
						}
					}
				})
			})
			setting(c, locales.CloneName(), func() {
				if ui.TextInput(c.Key("name"), &d.name).Label(locales.CloneName()).Disabled(d.busy).FillWidth().Changed() {
					d.named = strings.TrimSpace(d.name) != ""
				}
				if ready {
					ui.Text(c, locales.CloneMakes(tilde(dir))).FontSize(fs(11)).TextColor(t.TextMuted)
				}
			})
			switch {
			case d.err != "":
				ui.Text(c, d.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
				if d.signIn {
					if ui.Button(c, locales.CloneOpenAccounts()).AlignSelf(ui.Start).Clicked() {
						d.open = false
						themed.settingsUI, themed.settingsTab = true, settingsAccounts
					}
				}
			case d.busy:
				said := d.said
				if said == "" {
					said = locales.CloneStarting()
				}
				ui.Text(c, said).Font(mono()).FontSize(fs(12)).TextColor(t.TextMuted).SingleLine().FillWidth()
			}
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				if ui.Button(c, locales.DialogCancel()).Clicked() {
					if d.cancel != nil {
						d.cancel() // the clone ends, and the dialog stays to say so
					} else {
						d.open = false
					}
				}
				if d.busy {
					ui.PrimaryButton(c.Key("cloning"), "").Label(locales.CloneCloning()).Disabled(true).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c).FontSize(fs(13)).TextColor(t.AccentText)
							ui.Text(c, locales.CloneCloning()).SingleLine()
						})
					})
				} else if ui.PrimaryButton(c, locales.CloneStart()).Disabled(!ready).Clicked() {
					s.later(s.clone)
				}
			})
		})
	})
}
