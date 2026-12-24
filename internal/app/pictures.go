package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/settings"
)

// Pictures are those of the authors of commits, which the repositories
// of a window share: each asked for once, by the author's address.
type Pictures struct {
	// Lookup finds the picture of an author, an image file, with a commit
	// of theirs to ask the host of the repository with; anywhere says
	// whether others than the host may be asked.
	Lookup func(repo forge.Repo, email, commit string, anywhere bool) ([]byte, error)
	// At reads the picture of an account of the host, which the host
	// said where it has; key is what it is kept under.
	At func(repo forge.Repo, key, address string, anywhere bool) ([]byte, error)

	got   map[string]*ui.Bitmap
	asked map[string]bool
	mode  string // the setting they were asked under
}

// picture returns the picture of an author, nil while there is none: it
// is asked for, off the UI thread, the first time.
func (a *App) picture(email, commit string) *ui.Bitmap {
	p := a.Pictures
	if p == nil || p.Lookup == nil {
		return nil
	}
	return a.pictureBy(email, func(repo forge.Repo, key string, anywhere bool) ([]byte, error) {
		return p.Lookup(repo, key, commit, anywhere)
	})
}

// pictureOf returns the picture of who asks for a request: where the
// host said it has it.
func (a *App) pictureOf(pull forge.Pull) *ui.Bitmap {
	p := a.Pictures
	if p == nil || p.At == nil || pull.Avatar == "" {
		return nil
	}
	return a.pictureBy(a.accountKey(pull.Author), func(repo forge.Repo, key string, anywhere bool) ([]byte, error) {
		return p.At(repo, key, pull.Avatar, anywhere)
	})
}

// accountKey names an account of the host as no address of an author
// reads.
func (a *App) accountKey(login string) string { return "@" + login + "@" + a.forge.Host }

// pictureBy returns the picture kept under a key, asking for it the
// first time.
func (a *App) pictureBy(email string, ask func(repo forge.Repo, key string, anywhere bool) ([]byte, error)) *ui.Bitmap {
	p, mode := a.Pictures, a.Settings.Avatars
	if mode == settings.AvatarsOff {
		return nil
	}
	if p.got == nil || p.mode != mode {
		// Another setting, other answers: those there are stay only if
		// somebody is still asked.
		p.got, p.asked, p.mode = map[string]*ui.Bitmap{}, map[string]bool{}, mode
	}
	key := strings.ToLower(strings.TrimSpace(email))
	if bmp := p.got[key]; bmp != nil || p.asked[key] {
		return bmp
	}
	p.asked[key] = true
	repo, anywhere := a.forge, mode != settings.AvatarsHost
	a.Go(func() {
		data, err := ask(repo, key, anywhere)
		if err != nil {
			return
		}
		a.Post(func() {
			// Forgotten meanwhile, what was asked before is no answer any more.
			if bmp, err := ui.DecodeBitmapScaled(data, 192); err == nil && p.mode == mode && p.got != nil {
				p.got[key] = bmp
			}
		})
	})
	return p.got[key]
}

// forget drops the answers there are: signed in, or out, the hosts may
// answer otherwise.
func (p *Pictures) forget() { p.got, p.asked = nil, nil }
