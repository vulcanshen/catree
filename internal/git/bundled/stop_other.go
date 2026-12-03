//go:build !windows

package bundled

import (
	"os/exec"
	"syscall"
)

// Stop ends a command that was started, and what it started in its turn:
// git starts other programs for some of what it does, as the one that
// talks to a remote over HTTP, and ended alone it leaves them running,
// holding what it was to say. A command made quiet leads a group of its
// own (Quiet), and the group is ended whole.
func Stop(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	if group, err := syscall.Getpgid(pid); err == nil && group == pid {
		if syscall.Kill(-group, syscall.SIGKILL) == nil {
			return nil
		}
	}
	return cmd.Process.Kill()
}
