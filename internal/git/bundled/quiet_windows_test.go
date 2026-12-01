package bundled

import (
	"os/exec"
	"testing"
)

// A command made quiet is started with no console of its own, and runs.
func TestAQuietCommandOpensNoConsole(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "echo quiet")
	Quiet(cmd)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&noWindow == 0 || !cmd.SysProcAttr.HideWindow {
		t.Fatalf("started with %+v", cmd.SysProcAttr)
	}
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		t.Errorf("it said %q: %v", out, err)
	}
}
