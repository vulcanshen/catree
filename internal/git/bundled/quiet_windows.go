package bundled

import (
	"os/exec"
	"syscall"
)

// noWindow is CREATE_NO_WINDOW: the program gets no console of its own.
const noWindow = 0x08000000

// Quiet starts a command without a window: on Windows a program of the
// console started by one that has none, as the app is, opens a console of
// its own, which shows for as long as it runs. Git is started many times a
// minute, and each would flash on the screen.
func Quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
}
