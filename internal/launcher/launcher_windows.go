// Package launcher starts a game and blocks until it (and any process a
// short-lived launcher hands off to) has exited.
package launcher

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"

	"smart_grecording/internal/gamepath"
)

// Run executes args[0] with args[1:] in the executable's directory and waits
// for it. If the process spawned a child before exiting (common for
// launchers), Run follows that child, repeating until no child remains.
func Run(args []string) error {
	dir, err := gamepath.ParentDir(args[0])
	if err != nil {
		return fmt.Errorf("could not parse game working directory: %w", err)
	}
	slog.Info("parsed game working directory", "dir", dir)

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := uint32(cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		// A non-zero exit code is still a finished game session.
		slog.Warn("game process exited", "err", err)
	}

	for {
		child, cpid, ok := openChild(pid)
		if !ok {
			return nil
		}
		_, err := windows.WaitForSingleObject(child, windows.INFINITE)
		windows.CloseHandle(child)
		if err != nil {
			return fmt.Errorf("waiting for process %d: %w", cpid, err)
		}
		pid = cpid
	}
}

// openChild finds a process whose parent is parentPID and opens a handle to it.
func openChild(parentPID uint32) (windows.Handle, uint32, bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, 0, false
	}
	defer windows.CloseHandle(snap)

	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID != parentPID {
			continue
		}
		name := windows.UTF16ToString(e.ExeFile[:])
		slog.Info("found child process", "pid", e.ProcessID, "exe", name)
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err == nil {
			return h, e.ProcessID, true
		}
	}
	return 0, 0, false
}
