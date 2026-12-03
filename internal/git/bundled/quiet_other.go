//go:build !windows

package bundled

import (
	"os/exec"
	"syscall"
)

// Quiet starts a command without a window, where it would open one: on
// Windows alone. Here it starts it at the head of a group of its own, so
// that it can be ended with all it started (Stop).
func Quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
