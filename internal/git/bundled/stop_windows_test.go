package bundled

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The git that ships is started by a launcher, which starts the git that
// does the work: stopped, both are gone, where ending the launcher alone
// left the other running for good.
func TestStoppingGitStopsWhatItStarted(t *testing.T) {
	if os.Getenv(Env) == "" {
		t.Skip("without the git that ships, there is no launcher")
	}
	// Told where it is, it is there, or this says nothing of it.
	if Use(os.Getenv(Env)) == "" || !strings.HasSuffix(strings.ToLower(Git()), `cmd\git.exe`) {
		t.Fatalf("the git that ships is not at %s: %s runs", os.Getenv(Env), Git())
	}
	// One that waits for what it is given to read, which never comes.
	cmd := exec.Command(Git(), "hash-object", "--stdin")
	cmd.Env = Environ()
	Quiet(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var kids []uint32
	for range 100 {
		if kids = started(uint32(cmd.Process.Pid)); len(kids) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(kids) == 0 {
		cmd.Process.Kill()
		t.Fatal("the launcher started nothing: git is one program here")
	}
	// Each is held, so that its number is not that of another by the time
	// it is looked for.
	const synchronize = 0x00100000
	var held []syscall.Handle
	for _, pid := range kids {
		process, err := syscall.OpenProcess(synchronize, false, pid)
		if err != nil {
			t.Fatalf("what it started, %d, is gone already: %v", pid, err)
		}
		defer syscall.CloseHandle(process)
		held = append(held, process)
	}
	if err := Stop(cmd); err != nil {
		t.Errorf("stopped: %v", err)
	}
	cmd.Wait()
	for i, process := range held {
		if event, err := syscall.WaitForSingleObject(process, 10000); err != nil || event != syscall.WAIT_OBJECT_0 {
			t.Errorf("what it started, %d, runs still: %v, %v", kids[i], event, err)
		}
	}
}
