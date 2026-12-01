package app

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/locales"
)

// Where the app is found, and where its developer is thanked.
const (
	aboutRepo    = "https://github.com/vulcanshen/catree"
	aboutIssues  = aboutRepo + "/issues/new"
	aboutTalk    = aboutRepo + "/discussions"
	aboutSupport = "https://ko-fi.com/vulcanshen"
)

// The buttons Ko-fi gives those it pays to show where they are thanked:
// the beige one for a dark ground, the dark one for a light one. They are
// Ko-fi's, and the only mark of another in the app: TRADEMARKS.md says why.
var (
	//go:embed kofi/kofi-beige.png
	kofiBeige []byte
	//go:embed kofi/kofi-dark.png
	kofiDark []byte

	kofi       sync.Once
	kofiOnDark *ui.Bitmap
	kofiOnPale *ui.Bitmap
)

// kofiButton is the button of Ko-fi for a theme, nil if it cannot be read.
func kofiButton(dark bool) *ui.Bitmap {
	kofi.Do(func() {
		kofiOnDark, _ = ui.DecodeBitmap(kofiBeige)
		kofiOnPale, _ = ui.DecodeBitmap(kofiDark)
	})
	if dark {
		return kofiOnDark
	}
	return kofiOnPale
}

// aboutSettings is the page that says what the app is: its paw print, its
// name and version, a line of what it does, and where it is found.
func (a *App) aboutSettings(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(10, 0, 0, 0).Children(func() {
		ui.Box(c).Size(fs(64), fs(64)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawPaw(p, r.X+r.W/2, r.Y+r.H/2, r.H, 0, t.Accent)
		})
		ui.Text(c, "Catree").FontSize(fs(22)).Bold()
		version := locales.AboutVersion(a.Version)
		if a.FromSource {
			version = locales.AboutFromSource(a.Version)
		}
		ui.Text(c, version).FontSize(fs(12)).TextColor(t.TextMuted).Selectable()
		a.aboutUpdates(c)
		ui.Text(c, locales.AboutTagline()).Margin(8, 0, 0, 0)
		ui.Column(c).AlignItems(ui.Center).Gap(8).Margin(14, 0, 0, 0).Children(func() {
			a.aboutLink(c, locales.AboutSource(), aboutRepo)
			a.aboutLink(c, locales.AboutReport(), aboutIssues)
			a.aboutLink(c, locales.AboutDiscuss(), aboutTalk)
		})
		ui.Divider(c).Margin(14, 0, 8, 0)
		ui.Text(c, locales.AboutFree()).TextColor(t.TextMuted)
		// The button of Ko-fi, as wide as it reads well: 980 by 198 as drawn.
		// Without it, the words alone.
		if bmp := kofiButton(t.Dark); bmp != nil {
			w := fs(170)
			b := ui.Box(c.Key(aboutSupport)).Size(w, w*198/980).Margin(4, 0, 0, 0).Role(ui.RoleLink).Label(locales.AboutSupport()).Cursor(ui.CursorPointer)
			if !b.Hovered() {
				b.Opacity(0.88)
			}
			b.Children(func() { ui.Image(c, bmp).Size(w, w*198/980) })
			if b.Clicked() {
				a.browse(aboutSupport)
			}
		} else {
			a.aboutLink(c, locales.AboutSupport(), aboutSupport)
		}
		ui.Text(c, locales.AboutLicense()).FontSize(fs(11)).TextColor(t.TextMuted).Margin(14, 0, 0, 0)
	})
}

// aboutLink is a line that opens a page in the browser: in the accent,
// underlined under the pointer.
func (a *App) aboutLink(c *ui.Context, name, address string) {
	link := ui.Text(c.Key(address), name).TextColor(c.Theme().Accent).Role(ui.RoleLink).Label(name).Cursor(ui.CursorPointer)
	if link.Hovered() {
		link.Underline()
	}
	if link.Clicked() {
		a.browse(address)
	}
}
