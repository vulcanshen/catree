package bundled

import (
	"os/exec"
	"syscall"
	"unsafe"
)

// Stop ends a command that was started, and what it started in its turn.
// The git that ships for Windows is started by a small program, git.exe
// under cmd, which starts the git that does the work and waits for it:
// ended alone, it leaves that one running with nobody to read what it
// says, and it stays for good. Those it started are ended with it.
func Stop(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	for _, pid := range started(uint32(cmd.Process.Pid)) {
		end(pid)
	}
	return cmd.Process.Kill()
}

// started are the programs a program started, and those they started in
// their turn, as the system has them now: not those an earlier program of
// the same number started, which began before it.
func started(by uint32) []uint32 {
	all, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(all)
	of := map[uint32][]uint32{}
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = syscall.Process32First(all, &entry); err == nil; err = syscall.Process32Next(all, &entry) {
		of[entry.ParentProcessID] = append(of[entry.ParentProcessID], entry.ProcessID)
	}
	return descendants(by, of, began)
}

// began tells when a program began, as the system counts time, if it is
// there and can be asked.
func began(pid uint32) (int64, bool) {
	// PROCESS_QUERY_LIMITED_INFORMATION, which syscall does not name: it
	// is enough to ask when a program began, and given for more of them.
	process, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(process)
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return 0, false
	}
	return created.Nanoseconds(), true
}

// end ends a program by its number, if it is there still.
func end(pid uint32) {
	const terminate = 0x0001 // PROCESS_TERMINATE
	process, err := syscall.OpenProcess(terminate, false, pid)
	if err != nil {
		return
	}
	syscall.TerminateProcess(process, 1)
	syscall.CloseHandle(process)
}

// End is Stop: there is no asking a program without a window to end.
func End(cmd *exec.Cmd) error { return Stop(cmd) }
