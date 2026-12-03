//go:build !windows

package bundled

import "os/exec"

// Stop ends a command that was started, and what it started in its turn.
// Where git is one program, ending it is all there is to it.
func Stop(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
