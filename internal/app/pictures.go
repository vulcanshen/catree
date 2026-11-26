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

	got   map[string]*ui.Bitmap
	asked map[string]bool
	mode  string // the setting they were asked under
}

// picture returns the picture of an author, nil while there is none: it
// is asked for, off the UI thread, the first time.
func (a *App) picture(email, commit string) *ui.Bitmap {
	p, mode := a.Pictures, a.Settings.Avatars
	if p == nil || p.Lookup == nil || mode == settings.AvatarsOff {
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
	repo, anywhere := a.forge, mode == settings.AvatarsAnywhere
	a.Go(func() {
		data, err := p.Lookup(repo, key, commit, anywhere)
		if err != nil {
			return
		}
		a.Post(func() {
			if bmp, err := ui.DecodeBitmapScaled(data, 192); err == nil && p.mode == mode {
				p.got[key] = bmp
			}
		})
	})
	return p.got[key]
}

// forget drops the answers there are: signed in, or out, the hosts may
// answer otherwise.
func (p *Pictures) forget() { p.got, p.asked = nil, nil }
