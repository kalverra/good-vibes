//go:build unix

package gate

import (
	"errors"
	"os/exec"
	"syscall"
)

// isolateProcessGroup runs cmd in its own process group, so canceling the gate
// stops every process the check started. A shell may fork its command instead
// of execing it, and the child then holds the output pipe open: killing only
// the shell leaves Wait blocked until the child exits on its own.
func isolateProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// The negative pid signals the whole group. ESRCH means every process
		// in it is already gone, which is the outcome cancellation wants.
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return err
	}
}
