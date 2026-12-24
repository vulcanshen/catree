package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/applog"
	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/theme"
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
	// The repositories of the accounts signed in, by host as they are
	// read, to pick the address from; how many hosts are still asked;
	// and what is typed to find one among them.
	hosted  map[string][]forge.Listed
	hosts   []string
	reading int
	find    string
}

// A hosted is a repository of an account, and the host it is on.
type hosted struct {
	host string
	forge.Listed
}

// How many repositories of the accounts show at once: more are found by
// typing some of their name.
const hostedShown = 60

// A credHost is a host git may be let in at, and the kind the user said
// it is of, "" for none said.
type credHost struct{ host, kind string }

// keepCredHosts keeps the hosts git may be let in at as they are now: the
// two all know, those of one's own and those of the repositories open.
// It is called on the UI thread, which alone changes them, as the window
// is built and as a repository is opened: creds reads what it kept, off
// the UI thread.
func (s *Shell) keepCredHosts() {
	names := []string{"github.com", "gitlab.com"}
	names = append(names, slices.Sorted(maps.Keys(s.Settings.Hosts))...)
	for _, tab := range s.tabs {
		if host := tab.forge.Host; host != "" && !slices.Contains(names, host) {
			names = append(names, host)
		}
	}
	hosts := make([]credHost, len(names))
	for i, host := range names {
		hosts[i] = credHost{host, s.Settings.Hosts[host]}
	}
	s.credMu.Lock()
	s.credHosts = hosts
	s.credMu.Unlock()
}

// creds are what lets git in at the hosts the user is signed in on, over
// http and https: the app's own sign-ins, so that nothing else has to be
// set up for git. It may be slow, and is called off the UI thread.
func (s *Shell) creds() []git.Cred {
	if s.Accounts.Token == nil {
		return nil
	}
	s.credMu.Lock()
	hosts := s.credHosts
	s.credMu.Unlock()
	var creds []git.Cred
	for _, h := range hosts {
		host := h.host
		token := s.Accounts.Token(host)
		if token == "" {
			continue
		}
		// The names the hosts want with a token for a password.
		user := "oauth2"
		if kind := h.kind; kind == string(forge.GitHub) || kind == "" && strings.Contains(host, "github") {
			user = "x-access-token"
		}
		creds = append(creds, git.Cred{Origin: forge.Origin(host), User: user, Password: token})
	}
	return creds
}

// AskClone opens the dialog that clones a repository.
func (s *Shell) AskClone() {
	// One under way, its dialog closed, is shown again: opened anew, it
	// could no longer be stopped, and what it ended with was said of
	// the next.
	if s.cloning.busy {
		s.cloning.open = true
		return
	}
	parent := s.Settings.CloneDir
	if parent == "" {
		parent, _ = os.UserHomeDir()
	}
	s.cloning = cloning{open: true, parent: parent}
	s.loadHosted()
}

// loadHosted asks the hosts the user is signed in on for the repositories
// of their accounts, a host after another: they show as they come.
func (s *Shell) loadHosted() {
	list := s.Accounts.Repos
	if list == nil {
		return
	}
	hosts := []string{"github.com", "gitlab.com"}
	for _, host := range slices.Sorted(maps.Keys(s.Settings.Hosts)) {
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	kinds := map[string]forge.Kind{}
	for _, host := range hosts {
		kind := forge.Kind(s.Settings.Hosts[host])
		if kind == "" {
			kind = forge.GitHub
			if strings.Contains(host, "gitlab") {
				kind = forge.GitLab
			}
		}
		kinds[host] = kind
	}
	d := &s.cloning
	d.hosted, d.hosts, d.reading = map[string][]forge.Listed{}, hosts, len(hosts)
	// The dialog asked for may be closed, and another opened, before a
	// host answers: its answer is for the one that asked.
	of := d.hosted
	s.Go(func() {
		for _, host := range hosts {
			show := func(repos []forge.Listed) {
				s.Post(func() {
					if d := &s.cloning; d.hosted != nil && sameMap(d.hosted, of) {
						d.hosted[host] = repos
					}
				})
			}
			repos, err := list(kinds[host], host, show)
			s.Post(func() {
				d := &s.cloning
				if d.hosted == nil || !sameMap(d.hosted, of) {
					return
				}
				d.reading--
				if err == nil {
					d.hosted[host] = repos
				}
			})
		}
	})
}

// sameMap reports whether two maps are the one map.
func sameMap(a, b map[string][]forge.Listed) bool {
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// hostedFound are the repositories of the accounts that have what is
// typed, in their name or in what is said of them: all, with nothing
// typed.
func (d *cloning) hostedFound() []hosted {
	words := strings.ToLower(strings.TrimSpace(d.find))
	var found []hosted
	for _, host := range d.hosts {
		for _, r := range d.hosted[host] {
			if words == "" || has(words, r.Path, r.About) {
				found = append(found, hosted{host, r})
			}
		}
	}
	return found
}

// hostedView is the list of them in the dialog: a click takes the address
// of one.
func (s *Shell) hostedView(c *ui.Context) {
	d := &s.cloning
	t := c.Theme()
	any := false
	for _, repos := range d.hosted {
		any = any || len(repos) > 0
	}
	if !any && d.reading == 0 {
		return // nobody signed in, or nothing theirs: the address is typed
	}
	setting(c, locales.CloneYours(), func() {
		if !any {
			ui.Row(c).Gap(8).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
				turning(c, t.TextMuted)
				ui.Text(c, locales.CloneAsking()).TextColor(t.TextMuted)
			})
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.TextInput(c.Key("find-hosted"), &d.find).Label(locales.CloneFind()).Placeholder(locales.CloneFind()).
				Disabled(d.busy).Grow(1).Shrink(1).Basis(0)
			if d.reading > 0 {
				turning(c, t.TextMuted) // more of them are on their way
			}
		})
		repos := d.hostedFound()
		words := strings.ToLower(strings.TrimSpace(d.find))
		ui.Scroll(c.Key("hosted")).Height(fs(190)).FillWidth().Radius(6).Background(theme.Mix(t.Background, t.Text, 0.04)).Children(func() {
			ui.Column(c).Padding(4).Gap(1).FillWidth().Children(func() {
				if len(repos) == 0 {
					ui.Text(c, locales.CloneNoneFound()).TextColor(t.TextMuted).Padding(6, 8)
				}
				for i, r := range repos {
					if i == hostedShown {
						ui.Text(c, locales.CloneMoreFound(strconv.Itoa(len(repos)-hostedShown))).FontSize(fs(11)).TextColor(t.TextMuted).Padding(6, 8)
						break
					}
					line := ui.Row(c.Key(r.host+"/"+r.Path)).Gap(8).Padding(4, 8).Radius(4).AlignItems(ui.Center).FillWidth().
						Label(r.Path).Cursor(ui.CursorPointer)
					switch {
					case r.Clone == strings.TrimSpace(d.address):
						line.Background(theme.Mix(t.Background, t.Accent, 0.3))
					case line.Hovered():
						line.Background(theme.Mix(t.Background, t.Text, 0.1))
					}
					if line.Clicked() && !d.busy {
						d.address = r.Clone
					}
					line.Children(func() {
						found(c, r.Path, words, false, 0).Shrink(1).SingleLine()
						if r.Private {
							ui.Text(c, locales.ClonePrivate()).FontSize(fs(10)).TextColor(t.TextMuted).Shrink(0)
						}
						ui.Spacer(c)
						ui.Text(c, r.host).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
					})
				}
			})
		})
	})
}

// repoName is the name of the repository an address is of: what its
// directory is called unless the user says otherwise.
func repoName(address string) string {
	// A directory of this computer may be the address, and on Windows its
	// parts are parted by backslashes.
	address = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(address), `/\`), ".git")
	if i := strings.LastIndexAny(address, `/:\`); i >= 0 {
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
			case errors.Is(err, git.ErrLeft):
				d.err = locales.CloneLeft(tilde(dir))
			case errors.Is(err, git.ErrExists):
				d.err = locales.CloneExists(tilde(dir))
			default:
				d.err = err.Error()
			}
			if err != nil {
				s.failed(applog.Git, err, "git clone: "+d.err)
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
			s.hostedView(c)
			setting(c, locales.CloneInto(), func() {
				ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("parent"), &d.parent).Label(locales.CloneInto()).Disabled(d.busy).Grow(1).Shrink(1).Basis(0)
					if unless(c, ui.Button(c, locales.CloneBrowse()), either(why(d.busy, locales.OffBusy()), why(s.PickFolder == nil, locales.OffUnavailable()))).Clicked() {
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
					busyButton(c, "cloning", locales.CloneCloning())
				} else if unless(c, ui.PrimaryButton(c, locales.CloneStart()), why(!ready, locales.OffCloneNeeds())).Clicked() {
					s.later(s.clone)
				}
			})
		})
	})
}
