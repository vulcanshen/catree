package app

import (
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
		ui.Text(c, locales.AboutTagline()).Margin(8, 0, 0, 0)
		ui.Column(c).AlignItems(ui.Center).Gap(8).Margin(14, 0, 0, 0).Children(func() {
			a.aboutLink(c, locales.AboutSource(), aboutRepo)
			a.aboutLink(c, locales.AboutReport(), aboutIssues)
			a.aboutLink(c, locales.AboutDiscuss(), aboutTalk)
		})
		ui.Divider(c).Margin(14, 0, 8, 0)
		ui.Text(c, locales.AboutFree()).TextColor(t.TextMuted)
		a.aboutLink(c, locales.AboutSupport(), aboutSupport)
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
