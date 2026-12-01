//go:build !windows

package bundled

import "os/exec"

// Quiet starts a command without a window, where it would open one: on
// Windows alone.
func Quiet(*exec.Cmd) {}
