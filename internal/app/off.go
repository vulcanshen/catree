package app

import "github.com/egoist/mygo/ui"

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
// it is dimmed as one, told unavailable, and its clicks are not heard.
func unless(e ui.Element, reason string) offable {
	if reason == "" {
		return offable{Element: e}
	}
	return offable{Element: e.AccessDisabled(true).Opacity(0.5).Tooltip(reason), off: true}
}

// unlessItem is unless for the item of a menu.
func unlessItem(it *ui.MenuItem, reason string) *ui.MenuItem {
	if reason == "" {
		return it
	}
	return it.Disabled(true).Tooltip(reason)
}
