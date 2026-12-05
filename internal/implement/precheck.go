package implement

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
)

// preCheckWaitDelay bounds how long Wait waits for inherited pipes after a
// timeout kills a check. Without it, a check that leaves a grandchild holding
// stdout open can outlive its timeout.
const preCheckWaitDelay = 2 * time.Second

// SlowPreCheckThreshold is the time after which a pre-check gets a warning.
// A readiness check reads machine state, so anything this slow is worth naming
// before a person mistakes it for a stall.
const SlowPreCheckThreshold = 2 * time.Second

// PreCheckExec runs one pre-check command from dir and returns its combined
// output. Tests inject a fake; nil runs sh -c.
type PreCheckExec func(ctx context.Context, dir, command string) (string, error)

// BuiltinCheck is one readiness check the binary knows how to run, such as a
// signing probe or a forge login. Run reports a failure; the remedy says what
// to do about it.
type BuiltinCheck struct {
	// Name labels the failure, for example "signing key".
	Name string
	// Remedy says how to make the check pass.
	Remedy string
	// Run performs the check. A nil Run is skipped.
	Run func(ctx context.Context) error
}

// PreCheckOptions is one readiness run. An empty Checks map is ready.
type PreCheckOptions struct {
	// Dir is the directory the checks run from: the project root at start, or
	// the run worktree before a worker turn.
	Dir string
	// Checks are the merged named readiness checks.
	Checks map[string]config.PreCheckConfig
	// Exec runs one command. Nil uses sh -c.
	Exec PreCheckExec
	// EachTurn runs only the enabled checks with each_turn = true. It is the
	// pass before a worker turn; start and resume leave it false.
	EachTurn bool
	// Warn reports a check slower than SlowPreCheckThreshold. It receives a
	// line that names the check and its time. Nil drops the warning.
	Warn func(string)
	// Builtin are the checks the binary runs itself. They run after the
	// configured checks, in slice order.
	Builtin []BuiltinCheck
	// Now is the clock used to time each check. Nil uses time.Now. A caller
	// that already owns a clock passes it here so a run and its checks agree.
	Now func() time.Time
}

// RunPreChecks runs every enabled readiness check in name order, or only the
// each_turn checks when EachTurn is set. It keeps going after a failure so one
// call reports every unready condition, and returns one formatted error with
// each failure's output and remedy. A canceled caller stops the run and returns
// the cancellation.
func RunPreChecks(ctx context.Context, opts PreCheckOptions) error {
	exec := opts.Exec
	if exec == nil {
		exec = runPreCheckShell
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	var failures []PreCheckFailure
	for _, name := range config.SortedPreCheckNames(opts.Checks) {
		check := opts.Checks[name]
		if check.Disabled || (opts.EachTurn && !check.EachTurn) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		timeout := check.TimeoutDuration()
		checkCtx, cancel := context.WithTimeout(ctx, timeout)
		started := now()
		output, err := exec(checkCtx, opts.Dir, check.Run)
		elapsed := now().Sub(started)
		timedOut := errors.Is(checkCtx.Err(), context.DeadlineExceeded)
		cancel()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		warnSlowCheck(opts.Warn, name, elapsed)
		if err == nil {
			continue
		}
		failure := PreCheckFailure{Name: name, Remedy: check.Remedy, Output: output}
		if timedOut {
			failure.Reason = fmt.Sprintf("timed out after %s", timeout)
		} else {
			failure.Reason = err.Error()
		}
		failures = append(failures, failure)
	}
	for _, check := range opts.Builtin {
		if check.Run == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		started := now()
		err := check.Run(ctx)
		elapsed := now().Sub(started)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		warnSlowCheck(opts.Warn, check.Name, elapsed)
		if err != nil {
			failures = append(failures, PreCheckFailure{
				Name:   check.Name,
				Reason: err.Error(),
				Remedy: check.Remedy,
			})
		}
	}
	if len(failures) == 0 {
		return nil
	}
	return &PreCheckError{Failures: failures}
}

// warnSlowCheck calls warn for a check slower than SlowPreCheckThreshold,
// naming the check and its time. It changes no pass or fail result.
func warnSlowCheck(warn func(string), name string, elapsed time.Duration) {
	if warn == nil || elapsed <= SlowPreCheckThreshold {
		return
	}
	warn(fmt.Sprintf("slow pre-check: %s took %s", name, elapsed.Round(10*time.Millisecond)))
}

// PreCheckError is a failed readiness pass. It lists every check that did not
// pass, so a caller can save the message and remedy for each one.
type PreCheckError struct {
	Failures []PreCheckFailure
}

// Error renders the same report a readiness failure prints.
func (e *PreCheckError) Error() string {
	return formatPreCheckFailures(e.Failures)
}

// PreCheckFailure is one readiness check that did not pass.
type PreCheckFailure struct {
	// Name is the configured check's name.
	Name string
	// Reason is the command's exit error or timeout.
	Reason string
	// Output is the command's combined output.
	Output string
	// Remedy is the configured next action.
	Remedy string
}

// formatPreCheckFailures renders one readiness report. Blank output is omitted
// and every output line is indented under its check.
func formatPreCheckFailures(failures []PreCheckFailure) string {
	var report strings.Builder
	report.WriteString("pre-checks failed:")
	for _, failure := range failures {
		fmt.Fprintf(&report, "\n  %s: %s", failure.Name, failure.Reason)
		if output := strings.TrimSpace(failure.Output); output != "" {
			for line := range strings.SplitSeq(output, "\n") {
				fmt.Fprintf(&report, "\n    %s", strings.TrimSuffix(line, "\r"))
			}
		}
		fmt.Fprintf(&report, "\n    next: %s", failure.Remedy)
	}
	return report.String()
}

// runPreCheckShell runs one check through the shell from dir. It inherits the
// process environment and returns combined output.
func runPreCheckShell(ctx context.Context, dir, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the project's own configured check
	cmd.Dir = dir
	cmd.Env = os.Environ()
	cmd.WaitDelay = preCheckWaitDelay
	output, err := cmd.CombinedOutput()
	return string(output), err
}
