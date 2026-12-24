//go:build !windows

package bundled

import (
	"os/exec"
	"syscall"
	"time"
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

// End is Stop for what leaves nothing of its own to tidy but its locks,
// as a fetch or a push: asked to end first, for git to take away the
// locks it holds on what it was writing, which would refuse the next,
// then ended. A clone is not ended so: asked, git empties the directory
// it clones into, of what is not its own too.
func End(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	group, err := syscall.Getpgid(pid)
	if err != nil || group != pid || syscall.Kill(-group, syscall.SIGTERM) != nil {
		return Stop(cmd)
	}
	go func() {
		time.Sleep(endGrace)
		if syscall.Kill(-group, 0) == nil {
			syscall.Kill(-group, syscall.SIGKILL)
		}
	}()
	return nil
}

// endGrace is how long a command asked to end has to end by itself.
const endGrace = 2 * time.Second
