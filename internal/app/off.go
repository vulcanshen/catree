package app

import "github.com/egoist/mygo/ui"

// offTip is the color of the reason a button is off, of the theme of the
// window, which sets it with the text of the settings: its lavender,
// which the theme of the widgets has no name for.
var offTip = ui.Hex("#b4befe")

// why is the reason something cannot be done, while it cannot.
func why(is bool, reason string) string {
	if is {
		return reason
	}
	return ""
}

// either is the first of the reasons there is.
func either(reasons ...string) string {
	for _, r := range reasons {
		if r != "" {
			return r
		}
	}
	return ""
}

// offable is a button that may be off: pressed while it is, it does
// nothing.
type offable struct {
	ui.Element
	off bool
}

// Clicked reports a click on the button, and none while it is off.
func (o offable) Clicked() bool { return !o.off && o.Element.Clicked() }

// unless has a button off while there is a reason it cannot be pressed,
// and says the reason under the pointer that rests on it: a button that
// is off and does not say why leaves the user to guess. It is not
// Disabled, which would take the pointer from it and its tip with it:
// it is told unavailable, and its clicks are not heard. It shows as its
// outline alone, a little dimmed: a face of its own, which the pointer
// over it does not change, in place of one only paler. The outline is
// drawn inside its edge, and takes no room: a button with no border of
// its own is as large off as on, and nothing beside it moves.
//
// The reason is in a color of its own, on a tip as any other: what keeps
// from something is told from what something does.
func unless(c *ui.Context, e ui.Element, reason string) offable {
	if reason == "" {
		return offable{Element: e}
	}
	t := c.Theme()
	e.AccessDisabled(true).Background(ui.RGBA(0, 0, 0, 0.004)).BorderColor(ui.RGBA(0, 0, 0, 0)).
		InsetShadow(0, 0, 0, 1, t.Border).TextColor(t.TextMuted).Opacity(0.8).Description(reason)
	ui.TooltipBase(c, e, func(tip ui.Element) {
		tip.MaxWidth(t.Space(80)).Padding(t.Space(1.25), t.Space(2)).Radius(t.Space(1.25)).
			Background(t.Inverse).TextColor(offTip).FontSize(t.FontSize - 1)
		tip.Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.2))
		tip.Children(func() { ui.Text(c, reason) })
		tip.AttachTo(e, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, t.Space(1.5), 0)
	})
	return offable{Element: e, off: true}
}

// unlessTip is unless for a button with a tip of its own, which says
// what it does while it is on: off, it says why in its place.
func unlessTip(c *ui.Context, e ui.Element, tip, reason string) offable {
	if reason == "" {
		return offable{Element: e.Tooltip(tip)}
	}
	return unless(c, e, reason)
}

// unlessItem is unless for the item of a menu.
func unlessItem(it *ui.MenuItem, reason string) *ui.MenuItem {
	if reason == "" {
		return it
	}
	return it.Disabled(true).Tooltip(reason)
}
