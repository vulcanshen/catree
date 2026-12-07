//go:build e2e

package main

// Built with the tag e2e, the app listens on the socket MYGO_AUTOMATION
// names, through which its real window is driven for tests: read as
// what a screen reader is told, pressed, typed in and pictured. Not in
// what is released.
import _ "github.com/egoist/mygo/plugins/automation"
