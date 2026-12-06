package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/git"
	"github.com/vulcanshen/catree/internal/settings"
	"github.com/vulcanshen/catree/internal/theme"
	"github.com/vulcanshen/catree/locales"
)

// identities is what the app knows of who commits are by, and what is
// being written of it in the preferences. They are git's to keep: the
// app reads them, and writes them where the user says.
type identities struct {
	now    git.Identity // of a commit made in the repository now
	own    bool         // the repository says so itself
	global git.Identity // as the user's own configuration says

	name, email string // one being added to those kept
	err         string
	// The one asked to be made the user's own, until it is confirmed.
	ask     git.Identity
	askOpen bool
}

// apart tells whether the repository has commits made by somebody other
// than the user's own configuration says.
func (ids *identities) apart() bool { return ids.own && ids.now != ids.global }

// from is, after who commits are by, where that is said: a label in the
// color of what is chosen when it is the repository that says another.
func (ids *identities) from(c *ui.Context) {
	t := c.Theme()
	if !ids.apart() {
		ui.Text(c, locales.IdentityFromGlobal()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
		return
	}
	ui.Row(c).Padding(1, 6).Radius(4).Shrink(0).Background(theme.Mix(t.Background, t.Accent, 0.18)).Children(func() {
		ui.Text(c, locales.IdentityFromRepo()).FontSize(fs(11)).TextColor(t.Accent).SingleLine()
	})
}

// who writes somebody as git does: the name, and the address in angles.
func who(id git.Identity) string {
	switch {
	case id.Name != "" && id.Email != "":
		return id.Name + " <" + id.Email + ">"
	case id.Email != "":
		return "<" + id.Email + ">"
	}
	return id.Name
}

// readIdentity asks git who commits are by. It runs off the UI thread.
func (a *App) readIdentity() (now git.Identity, own bool, global git.Identity) {
	if a.repo == nil {
		// Without a repository there is the user's own alone.
		return now, false, git.Anywhere().GlobalIdentity()
	}
	now, own = a.repo.Identity()
	return now, own, a.repo.GlobalIdentity()
}

// identityChanged reads them again after one was written, and says what
// went wrong when it was not.
func (a *App) identityChanged(do func() error) {
	a.Go(func() {
		err := do()
		now, own, global := a.readIdentity()
		a.Post(func() {
			a.ids.now, a.ids.own, a.ids.global = now, own, global
			a.ids.err = ""
			if err != nil {
				a.ids.err = a.explain(err)
				a.notice = a.ids.err
			}
		})
	})
}

// setRepoIdentity makes the repository shown say who its commits are
// by; with nobody, it leaves that to the user's own configuration.
func (a *App) setRepoIdentity(id git.Identity) {
	repo := a.repo
	a.identityChanged(func() error { return repo.SetIdentity(id) })
}

// identityLine is, over the button that commits, who the commit will be
// by, and whether the repository says so or the user's configuration:
// seen before it is made, and changed from there.
func (a *App) identityLine(c *ui.Context) {
	t, ids := c.Theme(), &a.ids
	line := ui.Row(c.Key("identity")).Role(ui.RoleButton).Label(locales.IdentityLabel()).Tooltip(locales.IdentityTooltip()).
		Gap(6).AlignItems(ui.Center).FillWidth().Padding(3, 6).Radius(6).Cursor(ui.CursorPointer)
	if line.Hovered() {
		line.Background(theme.Mix(t.Background, t.Text, 0.08))
	}
	line.Children(func() {
		if !ids.now.Set() {
			ui.Icon(c, iconIdentity).FontSize(fs(13)).TextColor(t.Warning)
			ui.Text(c, locales.IdentityNone()).FontSize(fs(12)).TextColor(t.Warning).Grow(1).Shrink(1).MaxLines(1)
			return
		}
		// In the color of what is chosen when it is not who the user's
		// own configuration says: the one time it is worth a look.
		color := t.TextMuted
		if ids.apart() {
			color = t.Accent
		}
		ui.Icon(c, iconIdentity).FontSize(fs(13)).TextColor(color)
		ui.Text(c, who(ids.now)).FontSize(fs(12)).TextColor(color).Grow(1).Shrink(1).MaxLines(1)
		ids.from(c)
	})
	if line.Clicked() {
		a.later(func() { a.repoSettingsUI, a.repoSettingsTab = true, repoIdentity })
	}
}

// repoIdentitySettings is the page of the settings of a repository for
// who its commits are by: as the user's own configuration says, or one
// of those kept in the preferences, written in its own.
func (a *App) repoIdentitySettings(c *ui.Context) {
	t, ids := c.Theme(), &a.ids
	ui.Text(c, locales.RepoIdentityAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	setting(c, locales.RepoIdentityNow(), func() {
		ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Gap(8).Children(func() {
			if !ids.now.Set() {
				ui.Text(c, locales.IdentityGlobalNone()).TextColor(t.Warning)
				return
			}
			name := ui.Text(c, who(ids.now)).Selectable().Shrink(1)
			if ids.apart() {
				name.TextColor(t.Accent)
			}
			ids.from(c)
		})
	})
	group(c)
	setting(c, locales.RepoIdentityUse(), func() {
		// One to choose: who, what it is called, and whether it is the one.
		one := func(key, name, about string, is bool, to git.Identity) {
			rc := c.Key(key)
			ui.Row(rc).Gap(8).AlignItems(ui.Center).FillWidth().Padding(6, 10).Radius(8).Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
				ui.Column(rc).Gap(1).Grow(1).Shrink(1).Basis(0).Children(func() {
					ui.Text(rc, name).Bold().MaxLines(1)
					ui.Text(rc, about).FontSize(fs(12)).TextColor(t.TextMuted).MaxLines(1)
				})
				if is {
					ui.Text(rc, locales.RepoIdentityUsed()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
				} else if ui.Button(rc, locales.RepoIdentityChoose()).Shrink(0).Clicked() {
					a.later(func() { a.setRepoIdentity(to) })
				}
			})
		}
		global := locales.IdentityGlobalNone()
		if ids.global.Set() {
			global = who(ids.global)
		}
		one("default", locales.RepoIdentityDefault(), global, !ids.own, git.Identity{})
		for _, kept := range a.Settings.Identities {
			id := git.Identity{Name: kept.Name, Email: kept.Email}
			if id == ids.global {
				continue // the same as the first, which follows it
			}
			one(who(id), kept.Name, kept.Email, ids.own && ids.now == id, id)
		}
		ui.Text(c, locales.RepoIdentityHint()).FontSize(fs(11)).TextColor(t.TextMuted)
		if ui.Button(c, locales.IdentityManage()).AlignSelf(ui.Start).Clicked() {
			a.later(func() { a.repoSettingsUI, a.settingsUI, a.settingsTab = false, true, settingsIdentity })
		}
	})
	if ids.err != "" {
		ui.Text(c, ids.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
	}
}

// identitySettings is the page of the preferences for who commits are
// by: the one of the user's own configuration, and those kept to choose
// among, for a repository or for that.
func (a *App) identitySettings(c *ui.Context) {
	t, ids := c.Theme(), &a.ids
	ui.Text(c, locales.IdentityAbout()).FontSize(fs(12)).TextColor(t.TextMuted)
	setting(c, locales.IdentityGlobal(), func() {
		ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
			if ids.global.Set() {
				ui.Text(c, who(ids.global)).Selectable()
			} else {
				ui.Text(c, locales.IdentityGlobalNone()).TextColor(t.Warning)
			}
		})
		ui.Text(c, locales.IdentityGlobalHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
	group(c)
	setting(c, locales.IdentityKept(), func() {
		// The user's own is among them, kept or not: it is one to choose.
		rows := slices.Clone(a.Settings.Identities)
		global := settings.Identity{Name: ids.global.Name, Email: ids.global.Email}
		kept := slices.Contains(rows, global)
		if ids.global.Set() && !kept {
			rows = append([]settings.Identity{global}, rows...)
		}
		if len(rows) == 0 {
			ui.Row(c).MinHeight(fs(28)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.IdentityKeptNone()).TextColor(t.TextMuted)
			})
		}
		for i, row := range rows {
			id := git.Identity{Name: row.Name, Email: row.Email}
			rc := c.Key(who(id))
			ui.Row(rc).Gap(8).AlignItems(ui.Center).FillWidth().Padding(6, 10).Radius(8).Background(theme.Mix(t.Background, t.Text, 0.06)).Children(func() {
				ui.Column(rc).Gap(1).Grow(1).Shrink(1).Basis(0).Children(func() {
					ui.Text(rc, row.Name).Bold().MaxLines(1)
					ui.Text(rc, row.Email).FontSize(fs(12)).TextColor(t.TextMuted).MaxLines(1)
				})
				if id == ids.global {
					ui.Text(rc, locales.IdentityIsGlobal()).FontSize(fs(11)).TextColor(t.TextMuted).Shrink(0)
				} else if ui.Button(rc, locales.IdentityMakeGlobal()).Tooltip(locales.IdentityMakeGlobalTooltip()).Shrink(0).Clicked() {
					ids.ask, ids.askOpen = id, true
				}
				// One that is only the user's own is not kept by the app,
				// and so not the app's to take away.
				if at := i - len(rows) + len(a.Settings.Identities); at >= 0 {
					if ui.Button(rc.Key("remove"), locales.IdentityRemove()).Tooltip(locales.IdentityRemoveTooltip()).Shrink(0).Clicked() {
						a.Settings.Identities = slices.Delete(slices.Clone(a.Settings.Identities), at, at+1)
						a.changed()
					}
				}
			})
		}
	})
	setting(c, locales.IdentityAdd(), func() {
		ui.TextInput(c.Key("name"), &ids.name).Label(locales.IdentityName()).Placeholder(locales.IdentityName()).FillWidth()
		ui.TextInput(c.Key("email"), &ids.email).Label(locales.IdentityEmail()).Placeholder(locales.IdentityEmail()).FillWidth()
		name, email := strings.TrimSpace(ids.name), strings.TrimSpace(ids.email)
		one := settings.Identity{Name: name, Email: email}
		off := either(why(name == "" || email == "", locales.OffIdentityEmpty()), why(!strings.Contains(email, "@"), locales.OffIdentityEmail()),
			why(slices.Contains(a.Settings.Identities, one), locales.OffIdentityKept()))
		if unless(c, ui.Button(c, locales.IdentityAddButton()).AlignSelf(ui.Start), off).Clicked() {
			a.Settings.Identities = append(slices.Clone(a.Settings.Identities), one)
			ids.name, ids.email = "", ""
			a.changed()
		}
		ui.Text(c, locales.IdentityAddHint()).FontSize(fs(11)).TextColor(t.TextMuted)
	})
	if ids.err != "" {
		ui.Text(c, ids.err).FontSize(fs(12)).TextColor(t.Danger).Selectable()
	}
}

// identityAskView asks before the user's own configuration is written:
// it is that of every repository, whatever makes the commits.
func (a *App) identityAskView(c *ui.Context) {
	ids := &a.ids
	was := locales.IdentityGlobalNone()
	if ids.global.Set() {
		was = who(ids.global)
	}
	answer := ui.AlertDialog(c, &ids.askOpen, locales.IdentityAskTitle(), locales.IdentityAskMessage(who(ids.ask), was),
		locales.DialogCancel(), locales.IdentityAskConfirm())
	if answer == 1 {
		id, repo := ids.ask, a.repo
		if repo == nil {
			repo = git.Anywhere() // the preferences without a repository
		}
		a.later(func() { a.identityChanged(func() error { return repo.SetGlobalIdentity(id) }) })
	}
}
