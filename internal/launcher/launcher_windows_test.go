package launcher

import (
	"testing"
	"time"
)

const cmdExe = `C:\Windows\System32\cmd.exe`

func TestRunWaitsForProcess(t *testing.T) {
	if err := Run([]string{cmdExe, "/c", "exit 3"}); err != nil {
		t.Fatal(err)
	}
}

// A launcher that spawns the real game and exits immediately must be followed.
func TestRunFollowsChild(t *testing.T) {
	start := time.Now()
	// `start /b` spawns ping as a child of cmd, then cmd exits right away.
	err := Run([]string{cmdExe, "/c", "start", "", "/b", "ping", "-n", "3", "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 1500*time.Millisecond {
		t.Fatalf("returned after %v; did not wait for child", d)
	}
}

func TestRunBadPath(t *testing.T) {
	if err := Run([]string{"nodir.exe"}); err == nil {
		t.Fatal("expected error")
	}
}
