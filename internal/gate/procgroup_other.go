//go:build !unix

package gate

import "os/exec"

// isolateProcessGroup is a no-op where process groups are unavailable. Cancel
// still kills the shell itself, so the package runs everywhere.
func isolateProcessGroup(*exec.Cmd) {}
