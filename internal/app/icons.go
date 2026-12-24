package app

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/theme"
)

// The toolbar's icons: outlines in a square of 24, which take the color
// of the text around them. Several are Lucide's (ISC, lucide.dev) or drawn
// after them, and the rest are drawn for the app in the same manner.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" ` +
		`stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// hostName is what the host a remote is on is called: of the kind the
// app knows it as, else by what its address says; "" for one it does not
// know. Its name, and never its logo: the hosts keep those to themselves.
func hostName(kind forge.Kind, address string) string {
	address = strings.ToLower(address)
	switch {
	case kind == forge.GitHub:
		return "GitHub"
	case kind == forge.GitLab:
		return "GitLab"
	case strings.Contains(address, "bitbucket"):
		return "Bitbucket"
	case strings.Contains(address, "gitee"):
		return "Gitee"
	}
	return ""
}

var (
	// An arrow turning back, and one turning forward.
	iconUndo = icon(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>`)
	iconRedo = icon(`<path d="m15 14 5-5-5-5"/><path d="M20 9H10a6 6 0 0 0 0 12h3"/>`)
	// Two arrows turning after each other; one down to a line, one up to
	// a line.
	iconFetch = icon(`<path d="M20 11a8 8 0 0 0-14.5-3.5L4 9"/><path d="M4 4v5h5"/>` +
		`<path d="M4 13a8 8 0 0 0 14.5 3.5L20 15"/><path d="M20 20v-5h-5"/>`)
	iconPull = icon(`<path d="M12 4v12"/><path d="m7 11 5 5 5-5"/><path d="M5 20h14"/>`)
	iconPush = icon(`<path d="M12 20V8"/><path d="m7 13 5-5 5 5"/><path d="M5 4h14"/>`)
	// Into a tray, and out of it.
	iconComment = icon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	iconCloud   = icon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	// A tree whose branches each end in a ring, on its roots, and a box:
	// where the repository is checked out, each a tree of its own with a
	// commit it stands on, and the repositories it keeps.
	iconTree = icon(`<path d="M12 19.5V8"/><path d="M9.5 22 12 19.5l2.5 2.5"/><circle cx="12" cy="5.5" r="2.5"/>` +
		`<path d="M12 16.5l-3-3H7.5"/><circle cx="5" cy="13.5" r="2.5"/><path d="M12 13l3-3h1.5"/><circle cx="19" cy="10" r="2.5"/>`)
	iconPackage = icon(`<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>`)
	iconStash   = icon(`<path d="M12 3v10"/><path d="m8 9 4 4 4-4"/><path d="M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	iconPop     = icon(`<path d="M12 13V3"/><path d="m8 7 4-4 4 4"/><path d="M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	// The key of commands.
	iconCommands = icon(`<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/>`)
	// Two sliders.
	iconSettings = icon(`<path d="M4 7h9"/><path d="M17 7h3"/><circle cx="15" cy="7" r="2"/>` +
		`<path d="M4 17h3"/><path d="M11 17h9"/><circle cx="9" cy="17" r="2"/>`)
	// A cog: of the app itself, where the sliders are of one repository.
	iconPreferences = icon(`<path d="M10.14 5.05 L10.61 2.10 L13.39 2.10 L13.86 5.05 L15.60 5.76 L18.02 4.01 L19.99 5.98 L18.24 8.40 L18.95 10.14 L21.90 10.61 L21.90 13.39 L18.95 13.86 L18.24 15.60 L19.99 18.02 L18.02 19.99 L15.60 18.24 L13.86 18.95 L13.39 21.90 L10.61 21.90 L10.14 18.95 L8.40 18.24 L5.98 19.99 L4.01 18.02 L5.76 15.60 L5.05 13.86 L2.10 13.39 L2.10 10.61 L5.05 10.14 L5.76 8.40 L4.01 5.98 L5.98 4.01 L8.40 5.76z"/><circle cx="12" cy="12" r="3"/>`)
	// A commit on its line.
	iconCommit = icon(`<circle cx="12" cy="12" r="3.5"/><path d="M3 12h5.5"/><path d="M15.5 12H21"/>`)
	// A card with somebody on it.
	iconIdentity = icon(`<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="11" r="2"/>` +
		`<path d="M6 16a3 3 0 0 1 6 0"/><path d="M15 10h3"/><path d="M15 14h3"/>`)
	// A window with a prompt.
	// An arrow head, to the right over what is shut and down over what
	// shows.
	iconRight = icon(`<path stroke-width="3" d="m9 18 6-6-6-6"/>`)
	iconDown  = icon(`<path stroke-width="3" d="m6 9 6 6 6-6"/>`)
	// What is said of a commit, in the balloon of one who speaks, and
	// what it changes: a page with a line added and a line taken out.
	iconMessage = icon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	iconChanges = icon(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M9 10h6"/><path d="M12 13V7"/><path d="M9 17h6"/>`)
	// The graph laid down, its commits in rows, and across, in columns.
	iconRows    = icon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M21 9H3"/><path d="M21 15H3"/>`)
	iconColumns = icon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/><path d="M15 3v18"/>`)
	// A pointer pressing: what is under it opens when pressed.
	iconPress = icon(`<path d="M9 9l5 12 1.8-5.2L21 14z"/><path d="M7.2 2.2 8 5.1"/><path d="M5.1 8 2.2 7.2"/><path d="M14 4.1 12 6"/><path d="M6 12l-1.9 2"/>`)
	// A funnel: what lets through only what is found.
	iconFunnel = icon(`<path d="M22 3H2l8 9.46V19l4 2v-8.54L22 3z"/>`)
	// A glass to look through: what looks for a name.
	iconFind = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	// A sheet with lines on it: what failed, written down.
	iconLog = icon(`<path d="M7 3h7l4 4v14H7z"/><path d="M14 3v4h4"/><path d="M10 12h5"/><path d="M10 16h5"/>`)
	// A ring with an i in it: what the app is.
	iconAbout = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6"/><path d="M12 7.5v.01"/>`)
	// A disc, half of it dark.
	iconAppearance = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>`)
	// A branch that comes back into another: a request to merge.
	iconPull2 = icon(`<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M13 6h3a2 2 0 0 1 2 2v7"/><path d="M6 9v12"/>`)
	// A clock that an arrow turns back: where HEAD has been.
	// Two arrows, one each way: one thing beside another.
	iconCompare = icon(`<path d="M8 3 4 7l4 4"/><path d="M4 7h16"/><path d="m16 21 4-4-4-4"/><path d="M20 17H4"/>`)
	// Two arrows that meet head on, and what breaks between them: a conflict,
	// of a merge or of anything else that stops at one.
	iconResolve = icon(`<path d="M2 12h6"/><path d="m5.5 9 3 3-3 3"/><path d="M22 12h-6"/><path d="m18.5 9-3 3 3 3"/>` +
		`<path d="M13 3 11 10.5h2L11 21"/>`)
	iconReflog = icon(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>`)
	// A head and shoulders.
	iconAI      = icon(`<path d="M11 4l1.8 4.7L17.5 10.5l-4.7 1.8L11 17l-1.8-4.7L4.5 10.5l4.7-1.8z"/><path d="M18 15l.8 2.2 2.2.8-2.2.8L18 21l-.8-2.2-2.2-.8 2.2-.8z"/>`)
	iconAccount = icon(`<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`)
	// A sheet over another, and a tick.
	iconCopy = icon(`<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	// A check in a circle: done, where a check alone would be a mark.
	iconDone  = icon(`<circle cx="12" cy="12" r="9"/><path d="m8 12.5 2.8 2.8L16 9.8"/>`)
	iconCheck = icon(`<path d="M20 6 9 17l-5-5"/>`)
	// Arrows to the corners, and from them.
	// The sidebar, a panel at the left of a window, with an arrow head
	// to where it goes: away, and back.
	iconSideShut = icon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/><path d="m16 15-3-3 3-3"/>`)
	iconSideOpen = icon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/><path d="m14 9 3 3-3 3"/>`)
	iconMaximize = icon(`<path d="M15 3h6v6"/><path d="m21 3-7 7"/><path d="M9 21H3v-6"/><path d="m3 21 7-7"/>`)
	iconRestore  = icon(`<path d="M14 4v6h6"/><path d="m14 10 7-7"/><path d="M10 20v-6H4"/><path d="m10 14-7 7"/>`)
	iconTerminal = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 10 3 2-3 2"/><path d="M12 15h5"/>`)
)

// toolButton is a button of the toolbar: its icon over its label. It
// reports a click.
// How the icon of a button moves while what it started is under way.
const (
	moveTurn = "turn" // around itself, as the arrows of a fetch
	moveDown = "down" // down and back, as the arrow of a pull
	moveUp   = "up"   // up and back, as the arrow of a push
)

func toolButton(c *ui.Context, icon *ui.SVG, label, tooltip, off string, moving ...string) bool {
	// Off, it says why in place of what it would do.
	if off != "" {
		tooltip = off
	}
	return tool(c, icon, label, tooltip, off == "", false, ui.Color{}, counted{}, moving...)
}

// warnButton is toolButton in a color that warns of what pressing it
// would do, when tint is one: its icon, its word and its outline.
func warnButton(c *ui.Context, icon *ui.SVG, label, tooltip, off string, tint ui.Color, moving ...string) bool {
	if off != "" {
		tooltip = off
	}
	return tool(c, icon, label, tooltip, off == "", false, tint, counted{}, moving...)
}

// screenButton is a button of the toolbar that shows a screen in place
// of the graph, and the graph again: it is filled while its screen shows.
// It may count something, which it tells in a mark at the corner of its
// icon, and be reading what it counts.
func screenButton(c *ui.Context, icon *ui.SVG, label, tooltip string, on bool, count counted) bool {
	return tool(c, icon, label, tooltip, true, on, ui.Color{}, count)
}

// counted is what a button of the toolbar counts: the word under its
// icon, when that is not its label, which tells the count to who cannot
// see the mark; how many, 0 for no mark; and whether they are being read,
// when the icon of Fetch turns in its place, in the accent, the count
// staying as it was. The button is as wide whatever it counts, and
// whether or not it reads: those beside it do not move.
type counted struct {
	word    string
	n       int
	reading bool
	color   ui.Color // of the mark: the accent when none is given
}

// countButton is toolButton for a button that counts something: how many
// commits there are to pull, or to push. tint is warnButton's.
func countButton(c *ui.Context, icon *ui.SVG, label, tooltip, off string, tint ui.Color, count counted, moving ...string) bool {
	if off != "" {
		tooltip = off
	}
	return tool(c, icon, label, tooltip, off == "", false, tint, count, moving...)
}

func tool(c *ui.Context, icon *ui.SVG, label, tooltip string, enabled, on bool, tint ui.Color, count counted, moving ...string) bool {
	t := c.Theme()
	fill := func(b ui.Element) ui.Element {
		// Its screen showing, it is the other way round: filled with the
		// color of its icon and its word, which are in that of the window,
		// or in what is read over the color it has of its own.
		ink, over := t.Text, t.Background
		if tint.A > 0 {
			ink, over = tint, theme.Over(tint, t)
		}
		switch {
		case on:
			b.Background(ink).BorderColor(ink).TextColor(over)
		case tint.A > 0:
			b.TextColor(tint).BorderColor(tint)
		}
		return b
	}
	// The icon itself moves: it says what is under way, not only that
	// something is.
	mark := func() {
		if count.reading {
			// What it counts is being read: the arrows of a fetch, turning.
			icon, moving = iconFetch, []string{moveTurn}
		}
		var e ui.Element
		ui.Box(c).Children(func() {
			e = ui.Icon(c, icon).FontSize(fs(18))
			if count.n > 0 {
				// How many, at the corner of the icon, over the button: it
				// takes no room of it.
				said := strconv.Itoa(count.n)
				ground := count.color
				if ground.A == 0 {
					ground = t.Accent
				}
				// On a button filled with its color, the mark is the other
				// way round too.
				inside := t.Background
				if on && ground == tint {
					ground, inside = theme.Over(tint, t), tint
				}
				ui.Row(c.Key("count")).Absolute().Top(-fs(5)).Left(fs(11)).Width(fs(9) + fs(5.5)*float32(len(said))).Height(fs(14)).
					Radius(fs(7)).Center().Background(ground).PassThrough().Children(func() {
					ui.Text(c, said).FontSize(fs(9)).Bold().TextColor(inside).SingleLine()
				})
			}
		})
		if len(moving) == 0 || moving[0] == "" {
			return
		}
		// Under way, it is in a color of its own: not as it rests, nor as
		// the mark of a count beside it, which is in the accent.
		if tint.A == 0 {
			ink := underWay
			if ink.A == 0 {
				ink = t.Success
			}
			e.TextColor(ink)
		}
		switch moving[0] {
		case moveTurn:
			e.Rotate(-e.Loop("turn", time.Second, ui.Linear) * 360) // the way its arrows point
		case moveDown, moveUp:
			// There and back, once a turn of the loop.
			at := e.Loop("go", 900*time.Millisecond, ui.Linear)
			far := (1 - float32(math.Abs(float64(2*at-1)))) * fs(3)
			if moving[0] == moveUp {
				far = -far
			}
			e.Translate(0, far)
		}
	}
	if compactTools {
		// The icon alone: its word is said under the pointer.
		if tooltip == "" {
			tooltip = label
		} else {
			tooltip = label + ": " + tooltip
		}
		b := fill(ui.Button(c, "").Label(label).Padding(7, 9).Shrink(0)).Children(func() {
			mark()
		})
		if tint.A > 0 && enabled {
			return warnTip(c, b, tooltip).Clicked()
		}
		return unlessTip(c, b, tooltip, why(!enabled, tooltip)).Clicked()
	}
	b := fill(ui.Button(c, "").Label(label).Padding(5, 10).MinWidth(58).Shrink(0)).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Grow(1).Children(func() {
			mark()
			word := label
			if count.word != "" {
				word = count.word
			}
			ui.Text(c, word).FontSize(fs(11)).SingleLine()
		})
	})
	if tint.A > 0 && enabled {
		return warnTip(c, b, tooltip).Clicked()
	}
	return unlessTip(c, b, tooltip, why(!enabled, tooltip)).Clicked()
}

// underWay is the color of the icon of what is under way, of the theme
// in use: the teal of its palette.
var underWay ui.Color

// compactTools: the window is too narrow for the words of the toolbar's
// buttons, as the toolbar last found.
var compactTools bool
