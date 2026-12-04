package app

import "github.com/egoist/mygo/ui"

// The text of the settings: how much larger than the theme's own every
// size the app gives is, and the family of code. The app has one window,
// which sets them as it builds each frame.
var (
	textScale  float32 = 1
	codeFamily         = "monospace"
)

// fs is a size of text, or what goes with one, as the settings scale it.
func fs(size float32) float32 { return size * textScale }

// mono is the family of code, hashes and diffs.
func mono() string { return codeFamily }

// The languages the app comes in, by their own names.
var languages = []struct{ tag, name string }{{"en", "English"}, {"zh-Hant", "繁體中文（台灣）"}}

// The sizes of text offered.
var fontSizes = []float32{11, 12, 13, 14, 15, 16, 18, 20}

// families lists the fonts of the system, once: all of them, and those
// with characters of one width, for code.
func (a *App) families() (all, code []string) {
	if a.fonts == nil {
		a.fonts = []string{}
		for _, f := range ui.FontFamilies() {
			a.fonts = append(a.fonts, f.Name)
			if f.Monospaced {
				a.codeFonts = append(a.codeFonts, f.Name)
			}
		}
	}
	return a.fonts, a.codeFonts
}

// changed keeps the settings once one is changed.
func (a *App) changed() {
	if a.OnSettings != nil {
		a.OnSettings(a.Settings)
	}
}

// zoom makes the text the next larger of the sizes offered, or the next
// smaller, from the size it has: the system's when none is set. At the
// largest or the smallest it stays.
func (a *App) zoom(c *ui.Context, larger bool) {
	now := a.Settings.FontSize
	if now == 0 && a.look.ui != nil {
		now = a.look.ui.FontSize
	}
	if now == 0 {
		now = c.Theme().FontSize
	}
	var to float32
	for _, size := range fontSizes {
		if larger && size > now {
			to = size
			break
		}
		if !larger && size < now {
			to = size
		}
	}
	if to == 0 {
		return
	}
	a.Settings.FontSize = to
	a.changed()
}
