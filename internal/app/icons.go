package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/vulcanshen/catree/internal/forge"
	"github.com/vulcanshen/catree/internal/theme"
)

// The toolbar's icons, drawn for the app: outlines in a square of 24,
// which take the color of the text around them.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" ` +
		`stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// mark is the sign of a host, filled, in a square of 24: what its users
// know it by, to tell where the remotes of a repository are.
func mark(shape string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="` + shape + `"/></svg>`))
}

var (
	markGitHub    = mark(`M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12`)
	markGitLab    = mark(`m23.6004 9.5927-.0337-.0862L20.3.9814a.851.851 0 0 0-.3362-.405.8748.8748 0 0 0-.9997.0539.8748.8748 0 0 0-.29.4399l-2.2055 6.748H7.5375l-2.2057-6.748a.8573.8573 0 0 0-.29-.4412.8748.8748 0 0 0-.9997-.0537.8585.8585 0 0 0-.3362.4049L.4332 9.5015l-.0325.0862a6.0657 6.0657 0 0 0 2.0119 7.0105l.0113.0087.03.0213 4.976 3.7264 2.462 1.8633 1.4995 1.1321a1.0085 1.0085 0 0 0 1.2197 0l1.4995-1.1321 2.4619-1.8633 5.006-3.7489.0125-.01a6.0682 6.0682 0 0 0 2.0094-7.003z`)
	markBitbucket = mark(`M.778 1.213a.768.768 0 00-.768.892l3.263 19.81c.084.5.515.868 1.022.873H19.95a.772.772 0 00.77-.646l3.27-20.03a.768.768 0 00-.768-.891zM14.52 15.53H9.522L8.17 8.466h7.561z`)
	markGitee     = mark(`M11.984 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.016 0zm6.09 5.333c.328 0 .593.266.592.593v1.482a.594.594 0 0 1-.593.592H9.777c-.982 0-1.778.796-1.778 1.778v5.63c0 .327.266.592.593.592h5.63c.982 0 1.778-.796 1.778-1.778v-.296a.593.593 0 0 0-.592-.593h-4.15a.592.592 0 0 1-.592-.592v-1.482a.593.593 0 0 1 .593-.592h6.815c.327 0 .593.265.593.592v3.408a4 4 0 0 1-4 4H5.926a.593.593 0 0 1-.593-.593V9.778a4.444 4.444 0 0 1 4.445-4.444h8.296z`)
)

// hostMark is the sign of the host a repository is fetched from, with
// its name: of the kind the app knows it as, else by what its address
// says. Nil for one the app has no sign for.
func hostMark(kind forge.Kind, address string) (*ui.SVG, string) {
	address = strings.ToLower(address)
	switch {
	case kind == forge.GitHub:
		return markGitHub, "GitHub"
	case kind == forge.GitLab:
		return markGitLab, "GitLab"
	case strings.Contains(address, "bitbucket"):
		return markBitbucket, "Bitbucket"
	case strings.Contains(address, "gitee"):
		return markGitee, "Gitee"
	}
	return nil, ""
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
	iconCloud = icon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	iconStash = icon(`<path d="M12 3v10"/><path d="m8 9 4 4 4-4"/><path d="M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	iconPop   = icon(`<path d="M12 13V3"/><path d="m8 7 4-4 4 4"/><path d="M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	// The key of commands.
	iconCommands = icon(`<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/>`)
	// Two sliders.
	iconSettings = icon(`<path d="M4 7h9"/><path d="M17 7h3"/><circle cx="15" cy="7" r="2"/>` +
		`<path d="M4 17h3"/><path d="M11 17h9"/><circle cx="9" cy="17" r="2"/>`)
	// A window with a prompt.
	// A disc, half of it dark.
	iconAppearance = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>`)
	// A branch that comes back into another: a request to merge.
	iconPull2 = icon(`<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M13 6h3a2 2 0 0 1 2 2v7"/><path d="M6 9v12"/>`)
	// A clock that an arrow turns back: where HEAD has been.
	iconReflog = icon(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>`)
	// A head and shoulders.
	iconAccount = icon(`<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`)
	// A sheet over another, and a tick.
	iconCopy  = icon(`<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	iconCheck = icon(`<path d="M20 6 9 17l-5-5"/>`)
	// Arrows to the corners, and from them.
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

func toolButton(c *ui.Context, icon *ui.SVG, label, tooltip string, enabled bool, moving ...string) bool {
	return tool(c, icon, label, tooltip, enabled, false, "", moving...)
}

// screenButton is a button of the toolbar that shows a screen in place
// of the graph, and the graph again: it is filled while its screen shows.
// While what it counts is being read, reading is its name alone, and the
// icon of Fetch turns where the count will be.
func screenButton(c *ui.Context, icon *ui.SVG, label, tooltip string, on bool, reading string) bool {
	return tool(c, icon, label, tooltip, true, on, reading)
}

func tool(c *ui.Context, icon *ui.SVG, label, tooltip string, enabled, on bool, reading string, moving ...string) bool {
	t := c.Theme()
	fill := func(b ui.Element) ui.Element {
		if on {
			b.Background(theme.Mix(t.Background, t.Accent, 0.28))
		}
		return b
	}
	// The icon itself moves: it says what is under way, not only that
	// something is.
	mark := func() {
		e := ui.Icon(c, icon).FontSize(fs(18))
		if len(moving) == 0 || moving[0] == "" {
			return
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
		return fill(ui.Button(c, "").Label(label).Tooltip(tooltip).Disabled(!enabled).Padding(7, 9).Shrink(0)).Children(func() {
			mark()
		}).Clicked()
	}
	return fill(ui.Button(c, "").Label(label).Tooltip(tooltip).Disabled(!enabled).Padding(5, 10).MinWidth(58).Shrink(0)).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Grow(1).Children(func() {
			mark()
			if reading == "" {
				ui.Text(c, label).FontSize(fs(11)).SingleLine()
				return
			}
			ui.Row(c).Gap(1).AlignItems(ui.Center).Children(func() {
				ui.Text(c, reading+" (").FontSize(fs(11)).SingleLine()
				// Lowered to the middle of the brackets around it, which
				// reach under the line the letters stand on.
				ui.Row(c).Padding(fs(2), 0, 0, 0).Children(func() {
					e := ui.Icon(c, iconFetch).FontSize(fs(10))
					e.Rotate(-e.Loop("turn", time.Second, ui.Linear) * 360)
				})
				ui.Text(c, ")").FontSize(fs(11)).SingleLine()
			})
		})
	}).Clicked()
}

// compactTools: the window is too narrow for the words of the toolbar's
// buttons, as the toolbar last found.
var compactTools bool
