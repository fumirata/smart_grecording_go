//go:build !windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"

	"smart_grecording/internal/gamepath"
)

// Run executes args[0] in its directory and waits for it. Child-process
// following is only implemented on Windows.
func Run(args []string) error {
	dir, err := gamepath.ParentDir(args[0])
	if err != nil {
		return fmt.Errorf("could not parse game working directory: %w", err)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Wait()
	return nil
}
