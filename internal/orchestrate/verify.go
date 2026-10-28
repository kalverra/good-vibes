package orchestrate

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// VerifyResult is the outcome of the configured verify commands.
type VerifyResult struct {
	// Passed is true when every command exited zero, or none were configured.
	Passed bool
	// Output is the combined output, prefixed with each command.
	Output string
	// Failed is the command that failed, empty on success.
	Failed string
}

// verify runs the commands in order and stops at the first failure. It reports
// the output to the worker, which is the only consumer.
func verify(ctx context.Context, dir string, commands []string) (result VerifyResult) {
	if len(commands) == 0 {
		return VerifyResult{Passed: true, Output: "no verify commands configured"}
	}
	var output strings.Builder
	for _, command := range commands {
		fmt.Fprintf(&output, "$ %s\n", command)
		cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the project's own verify command
		cmd.Dir = dir
		combined, err := cmd.CombinedOutput()
		output.Write(combined)
		if err != nil {
			if ctx.Err() != nil {
				return VerifyResult{Passed: false, Output: output.String(), Failed: command}
			}
			fmt.Fprintf(&output, "\n%v\n", err)
			return VerifyResult{Passed: false, Output: output.String(), Failed: command}
		}
		output.WriteString("\n")
	}
	return VerifyResult{Passed: true, Output: output.String()}
}
