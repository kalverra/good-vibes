// Package gate runs one verify gate: every fixing check in config order, then
// the reading checks. It owns the command execution, the changed-file guard, and
// the text the log, worker feedback, and reviewers read.
package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/kalverra/good-vibes/internal/config"
)

// Status is one check's outcome.
type Status string

// Check statuses. Running is only reported through Options.Progress; a
// finished Result never holds it.
const (
	Running Status = "running"
	Passed  Status = "passed"
	Failed  Status = "failed"
	Skipped Status = "skipped"
)

// Check modes say which form of an opted-in check ran. A result without a mode
// ran the plain command with no fresh-once rule.
const (
	// ModeFresh marks a check that ran its fresh command this attempt.
	ModeFresh = "fresh"
	// ModeCached marks an opted-in check that ran its plain command because an
	// earlier fresh pass in this process made the tool cache trustworthy.
	ModeCached = "cached"
)

// defaultFeedbackLines is the tail Feedback keeps when the caller passes no
// limit.
const defaultFeedbackLines = 60

// shellWaitDelay bounds how long a canceled check may hold the gate after its
// process is killed, so a process that escaped the group cannot hang it.
const shellWaitDelay = 2 * time.Second

// Options is one gate run.
type Options struct {
	// Dir is the worktree the commands run in.
	Dir string
	// Config is the gate to run.
	Config config.VerifyConfig
	// Changed holds repo-relative paths changed since the loop's review base.
	// Paths a fixing check writes join this list as it runs, so a later check
	// applies to the tree the fixing checks produced. Nil means no filtering,
	// so every check runs.
	Changed []string
	// Progress observes each check as it starts and ends. A skipped check is
	// reported once, when the gate reaches its place in the order: every
	// fixing check in config order, then the reading checks after the last
	// fixing check finishes. A check the gate cancels before it starts is
	// reported with its final result. It is safe for concurrent calls, so a
	// parallel gate may report several checks at once.
	Progress func(index int, check CheckResult)
	// Env is the full environment every check command runs with. A nil
	// environment inherits the binary's.
	Env []string
	// KeyEnv is the pinned part of Env that moves a check's result. The gate
	// hashes it into every result key, so a changed pin is a miss. Inherited
	// variables stay out, so a different process does not invalidate a pass.
	KeyEnv []string
	// Store keeps passing results for reuse on an unchanged tree. A nil store
	// runs every check fresh.
	Store Store
	// FreshRun names the opted-in checks that run their fresh command this
	// attempt. A non-nil map marks a gate that follows the fresh-once rule:
	// only a check with a fresh command then takes part in the store, so every
	// other check keeps its always-fresh behavior even with a store present. A
	// nil map marks a gate that reuses every stored pass.
	FreshRun map[string]bool
	// Source names who ran the checks in a stored record, such as "gate" or
	// "agent p2 t3". Empty records as "gate".
	Source string
	// Exec runs one shell command. Nil runs sh -c, so a caller that wraps
	// every execution keeps one seam.
	Exec ExecFunc
}

// ExecFunc runs one shell command in a directory with a full environment and
// returns its combined output.
type ExecFunc func(ctx context.Context, dir string, env []string, command string) (string, error)

// Result is the outcome of one gate run, in config order.
type Result struct {
	// Checks holds one result per configured check, including skipped ones.
	Checks []CheckResult
	// Moved are the paths the reading checks changed after the fixing checks
	// finished. A reading check that writes files is a config mistake, but it
	// does not fail the gate.
	Moved []string
}

// CheckResult is one check's outcome.
type CheckResult struct {
	Name     string
	Command  string
	Quick    string
	Status   Status
	Output   string
	Duration time.Duration
	// Changed are the sorted paths this fixing check wrote or deleted during
	// its original run. A reused result restores them from its record, so the
	// paths always describe the run that earned the pass, not this gate.
	Changed []string
	// Reused holds the stored pass when the result came from the store instead
	// of a live run. The status stays Passed.
	Reused *Record
	// Mode is ModeFresh when the check ran its fresh command, ModeCached when an
	// opted-in check ran its plain command, and empty for every other run.
	Mode string
}

// Run executes every fixing check in config order, then every reading check
// that applies. A failing check does not stop the others.
func Run(ctx context.Context, opts Options) Result {
	result := Result{}
	commands := commandRunner{ctx: ctx, dir: opts.Dir, env: opts.Env, exec: opts.Exec}

	result.Checks = make([]CheckResult, len(opts.Config.Checks))
	for i, check := range opts.Config.Checks {
		result.Checks[i] = CheckResult{
			Name:    check.Name,
			Command: check.Run,
			Quick:   check.Quick,
		}
	}

	// changed grows as fixing checks report the paths they write. A later
	// check then applies to the tree the earlier ones produced, not just the
	// diff the gate started with. Nil still means no filtering.
	changed := copyPaths(opts.Changed)
	runFixingChecks(ctx, commands, opts, result.Checks, &changed)

	// Reading checks are measured from the tree the fixing checks left, so
	// their writes are the only ones the moved-file warning reports. A gate
	// with no reader has nothing to measure, so it skips both snapshots.
	readers := make([]int, 0, len(opts.Config.Checks))
	skipped := make([]int, 0, len(opts.Config.Checks))
	for i, check := range opts.Config.Checks {
		if check.Fix {
			continue
		}
		if skipCheck(check, changed) {
			result.Checks[i].Status = Skipped
			skipped = append(skipped, i)
			continue
		}
		readers = append(readers, i)
	}

	var readerBase map[string]string
	var readerBaseErr error
	if len(readers) > 0 {
		readerBase, readerBaseErr = Snapshot(ctx, opts.Dir)
	}

	for _, i := range skipped {
		reportProgress(opts.Progress, i, result.Checks[i])
	}

	if opts.Config.Parallel {
		var wg sync.WaitGroup
		for _, index := range readers {
			wg.Go(func() {
				runCheck(commands, opts, index, result.Checks, opts.Progress)
			})
		}
		wg.Wait()
	} else {
		for _, index := range readers {
			if ctx.Err() != nil {
				result.Checks[index].Status = Failed
				result.Checks[index].Output = "canceled"
				reportProgress(opts.Progress, index, result.Checks[index])
				continue
			}
			runCheck(commands, opts, index, result.Checks, opts.Progress)
		}
	}

	if readerBase != nil && readerBaseErr == nil {
		if final, err := Snapshot(ctx, opts.Dir); err == nil {
			result.Moved = ChangedPaths(readerBase, final)
		}
	}
	return result
}

// runFixingChecks runs the checks marked fix = true one at a time in config
// order, before any reading check starts. Each check's writes join changed so a
// later fixing check or reader sees the tree it produced. A skipped check
// writes nothing; a canceled context marks every check that cannot start as
// failed, the same way the serial reader loop does.
func runFixingChecks(
	ctx context.Context,
	commands commandRunner,
	opts Options,
	results []CheckResult,
	changed *[]string,
) {
	for i, check := range opts.Config.Checks {
		if !check.Fix {
			continue
		}
		if skipCheck(check, *changed) {
			results[i].Status = Skipped
			reportProgress(opts.Progress, i, results[i])
			continue
		}
		if ctx.Err() != nil {
			results[i].Status = Failed
			results[i].Output = "canceled"
			reportProgress(opts.Progress, i, results[i])
			continue
		}
		runCheck(commands, opts, i, results, opts.Progress)
		if *changed != nil {
			*changed = append(*changed, results[i].Changed...)
		}
	}
}

// copyPaths copies a changed-path list, keeping nil distinct from empty. Nil
// means the gate does not filter checks by path.
func copyPaths(paths []string) []string {
	if paths == nil {
		return nil
	}
	copied := make([]string, len(paths))
	copy(copied, paths)
	return copied
}

// runCheck runs one configured check into results[index]. A pass in the store
// on the same inputs is reused; otherwise the check runs. A check that opts
// into the fresh-once rule and is named by FreshRun runs its fresh command,
// while the store still keys it by Run so a fresh pass can answer a later
// attempt. A fixing check's pass is recorded under the inputs it left, while an
// unmarked check's pass is recorded only when its inputs did not move while it
// ran. The check is reported as running first and with its final result last.
func runCheck(
	commands commandRunner,
	opts Options,
	index int,
	results []CheckResult,
	progress func(index int, check CheckResult),
) {
	check := opts.Config.Checks[index]
	command, mode, store := checkRunPlan(opts, check)
	inputs, key := "", ""
	if store != nil {
		if digest, err := InputDigest(commands.ctx, commands.dir, check.Paths); err == nil {
			inputs = digest
			// The key names the plain command, so a fresh pass answers the next
			// attempt in either form.
			key = resultKey(check.Name, check.Run, opts.KeyEnv, inputs)
			// A fresh-run check skips lookup even when an earlier pass matches
			// its inputs: fresh_paths may name an input outside the check's
			// paths, and this attempt must prove the check fresh.
			if mode != ModeFresh {
				if record, ok := store.Lookup(key); ok {
					result := CheckResult{
						Name:     check.Name,
						Command:  check.Run,
						Quick:    check.Quick,
						Status:   Passed,
						Output:   record.Output,
						Duration: time.Duration(record.DurationMS) * time.Millisecond,
						Changed:  copyPaths(record.Changed),
						Reused:   &record,
					}
					results[index] = result
					reportProgress(progress, index, result)
					return
				}
			}
		}
	}

	// A fixing check's writes belong to that one command, so its snapshot is
	// taken immediately before and after it rather than shared with another
	// fixer. Failure to snapshot only costs the attribution, never the run.
	var before map[string]string
	if check.Fix {
		before, _ = Snapshot(commands.ctx, commands.dir)
	}

	started := time.Now()
	reportProgress(progress, index, CheckResult{
		Name:    check.Name,
		Command: command,
		Quick:   check.Quick,
		Status:  Running,
		Mode:    mode,
	})
	output, err := commands.run(command)
	result := CheckResult{
		Name:     check.Name,
		Command:  command,
		Quick:    check.Quick,
		Duration: time.Since(started),
		Mode:     mode,
	}
	if check.Fix && before != nil {
		if after, err := Snapshot(commands.ctx, commands.dir); err == nil {
			result.Changed = ChangedPaths(before, after)
		}
	}
	if err != nil {
		result.Status = Failed
		if strings.TrimSpace(output) != "" {
			output = strings.TrimRight(output, "\n") + "\n"
		}
		output += err.Error()
		if commands.ctx.Err() != nil {
			output = "canceled"
		}
	} else {
		result.Status = Passed
	}
	result.Output = output
	results[index] = result
	recordPass(commands, opts, key, store, check, result)
	reportProgress(progress, index, result)
}

// checkRunPlan picks the command and store one check uses. A nil FreshRun marks
// the task gate, which reuses every stored pass it is given. A non-nil one marks
// the fresh-once rule: a check with a fresh command takes part in the store and
// runs its fresh command when FreshRun names it, while a check without one runs
// its plain command and skips the store, so it stays always fresh.
func checkRunPlan(opts Options, check config.CheckConfig) (command, mode string, store Store) {
	if opts.FreshRun == nil {
		return check.Run, "", opts.Store
	}
	if check.Fresh == "" {
		return check.Run, "", nil
	}
	if opts.FreshRun[check.Name] {
		return check.Fresh, ModeFresh, opts.Store
	}
	return check.Run, ModeCached, opts.Store
}

// recordPass stores one passing check. A fixing check passes on the tree it
// leaves, so its record goes under the post-run inputs; the next gate on that
// tree reuses it instead of running the same fixer again. An unmarked check
// keeps the stricter rule: a pass is stored only when its key did not move, so
// a check that raced an edit or wrote one of its covered inputs is never
// stored. A failure is never stored either. A fixing check's changed paths go
// with its pass so a reused result can report the writes the original run made.
func recordPass(
	commands commandRunner,
	opts Options,
	key string,
	store Store,
	check config.CheckConfig,
	result CheckResult,
) {
	if store == nil || key == "" || result.Status != Passed || commands.ctx.Err() != nil {
		return
	}
	after, err := InputDigest(commands.ctx, commands.dir, check.Paths)
	if err != nil {
		return
	}
	recordKey := key
	if check.Fix {
		recordKey = resultKey(check.Name, check.Run, opts.KeyEnv, after)
	} else if resultKey(check.Name, check.Run, opts.KeyEnv, after) != key {
		return
	}
	source := opts.Source
	if source == "" {
		source = "gate"
	}
	record := Record{
		Check:      check.Name,
		Command:    check.Run,
		DurationMS: result.Duration.Milliseconds(),
		Source:     source,
		FinishedAt: time.Now().UTC().Format(time.RFC3339),
		Output:     recordTail(result.Output),
		Changed:    copyPaths(result.Changed),
	}
	_ = store.Record(recordKey, record)
}

// recordTailLines is how much of a passing check's output a record keeps.
const recordTailLines = 60

// recordTail keeps the last lines of a passing check's output for the log a
// reused result shows.
func recordTail(output string) string {
	lines := splitLines(output)
	if len(lines) > recordTailLines {
		lines = lines[len(lines)-recordTailLines:]
	}
	return strings.Join(lines, "\n")
}

// reportProgress sends one check to the progress callback when one is set.
func reportProgress(progress func(index int, check CheckResult), index int, check CheckResult) {
	if progress != nil {
		progress(index, check)
	}
}

// skipCheck reports whether the check's paths match none of the changed files.
// A check without paths, or a run with no changed list, always runs.
func skipCheck(check config.CheckConfig, changed []string) bool {
	if changed == nil || len(check.Paths) == 0 {
		return false
	}
	relevant := false
	for _, path := range changed {
		// The binary's task notes are bookkeeping no check reads, so they do
		// not make a narrow check apply. A task that changed nothing else runs
		// the check, which then reuses its pass.
		if isChangeNote(path) {
			continue
		}
		relevant = true
		for _, pattern := range check.Paths {
			if ok, err := doublestar.Match(pattern, path); err == nil && ok {
				return false
			}
		}
	}
	return relevant
}

// commandRunner runs one gate's commands with its directory and environment.
// A nil exec falls back to sh -c.
type commandRunner struct {
	ctx  context.Context
	dir  string
	env  []string
	exec ExecFunc
}

// run executes one command through the caller's exec or the shell.
func (r commandRunner) run(command string) (string, error) {
	if r.exec != nil {
		return r.exec(r.ctx, r.dir, r.env, command)
	}
	return runShell(r.ctx, r.dir, r.env, command)
}

// runShell runs one shell command in a directory with a full environment and
// returns its combined output. A nil environment inherits the binary's.
func runShell(ctx context.Context, dir string, env []string, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the project's own check command
	cmd.Dir = dir
	cmd.Env = env
	isolateProcessGroup(cmd)
	// Bound the wait for a process that escaped the group and still holds the
	// output pipe, so a canceled check cannot hang the gate.
	cmd.WaitDelay = shellWaitDelay
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// Passed reports whether no check failed.
func (r Result) Passed() bool {
	return len(r.Failed()) == 0
}

// Failed returns the failed checks in config order.
func (r Result) Failed() []CheckResult {
	failed := make([]CheckResult, 0, len(r.Checks))
	for _, check := range r.Checks {
		if check.Status == Failed {
			failed = append(failed, check)
		}
	}
	return failed
}

// Skipped returns the skipped checks in config order.
func (r Result) Skipped() []CheckResult {
	skipped := make([]CheckResult, 0, len(r.Checks))
	for _, check := range r.Checks {
		if check.Status == Skipped {
			skipped = append(skipped, check)
		}
	}
	return skipped
}

// FailedNames names the failed checks in config order.
func (r Result) FailedNames() []string {
	failed := r.Failed()
	names := make([]string, 0, len(failed))
	for _, check := range failed {
		names = append(names, check.Name)
	}
	return names
}

var (
	durationPattern = regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ns|µs|us|ms|s)\b`)
	okTimingPattern = regexp.MustCompile(`(?m)^ok([ \t]+\S+)[ \t]+[0-9.]+s$`)
	cachedPattern   = regexp.MustCompile(`\s*\(cached\)`)
)

// Fingerprint hashes the failing check names and their normalized output, so a
// repeat is visible even when tools print fresh durations. NormalizeOutput drops
// durations, `ok <pkg> 0.3s` package timing lines, and `(cached)` markers. Each
// check's output is then reduced to sorted, unique, non-blank lines, so a tool
// that reorders or repeats the same failures still hashes the same.
func (r Result) Fingerprint() string {
	failed := r.Failed()
	if len(failed) == 0 {
		return ""
	}
	hash := sha256.New()
	for _, check := range failed {
		_, _ = fmt.Fprintf(hash, "### %s\n", check.Name)
		for _, line := range fingerprintLines(check.Output) {
			hash.Write([]byte(line))
			hash.Write([]byte{'\n'})
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// fingerprintLines returns a check's normalized output as sorted, unique,
// non-blank lines.
func fingerprintLines(output string) []string {
	seen := make(map[string]struct{})
	lines := make([]string, 0)
	for line := range strings.SplitSeq(NormalizeOutput(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}

// NormalizeOutput drops timing and cache noise so two runs of the same failure
// match.
func NormalizeOutput(output string) string {
	output = okTimingPattern.ReplaceAllString(output, "ok$1")
	output = cachedPattern.ReplaceAllString(output, "")
	return durationPattern.ReplaceAllString(output, "<dur>")
}

// Log is the full log file body.
func (r Result) Log() string {
	var b strings.Builder
	b.WriteString("# Verify gate\n")
	b.WriteString("\n## Checks\n")
	if len(r.Checks) == 0 {
		b.WriteString("\nNo checks configured.\n")
	}
	for _, check := range r.Checks {
		fmt.Fprintf(&b, "\n### %s (%s", check.Name, check.Status)
		if check.Status != Skipped {
			if check.Mode != "" {
				b.WriteString(", " + check.Mode)
			}
			if check.Reused != nil {
				b.WriteString(", " + reuseNote(check.Reused))
			} else {
				fmt.Fprintf(&b, ", %s", formatDuration(check.Duration))
			}
		}
		b.WriteString(")\n")
		if check.Status == Skipped {
			b.WriteString("No changed file matches its paths.\n")
			continue
		}
		fmt.Fprintf(&b, "$ %s\n", check.Command)
		if strings.TrimSpace(check.Output) != "" {
			b.WriteString(strings.TrimRight(check.Output, "\n"))
			b.WriteString("\n")
		}
		if len(check.Changed) > 0 {
			fmt.Fprintf(&b, "Changed: %s\n", strings.Join(check.Changed, ", "))
		}
	}
	if len(r.Moved) > 0 {
		b.WriteString("\n## Files changed by checks\n\n")
		for _, path := range r.Moved {
			fmt.Fprintf(&b, "- %s\n", path)
		}
	}
	return b.String()
}

// Summary is one line for reviewers and the handoff run log.
func (r Result) Summary() string {
	var b strings.Builder
	if r.Passed() {
		b.WriteString("verify passed")
	} else {
		b.WriteString("verify failed")
	}
	b.WriteString(": ")
	if len(r.Checks) == 0 {
		b.WriteString("no checks configured")
	} else {
		parts := make([]string, 0, len(r.Checks))
		for _, check := range r.Checks {
			if check.Status == Skipped {
				continue
			}
			parts = append(parts, checkSummary(check))
		}
		if len(parts) == 0 {
			b.WriteString("no checks ran")
		} else {
			b.WriteString(strings.Join(parts, ", "))
		}
	}
	if skipped := r.Skipped(); len(skipped) > 0 {
		names := make([]string, 0, len(skipped))
		for _, check := range skipped {
			names = append(names, check.Name+" (no matching files)")
		}
		fmt.Fprintf(&b, "; skipped: %s", strings.Join(names, ", "))
	}
	if len(r.Moved) > 0 {
		fmt.Fprintf(&b, "; checks changed: %s", strings.Join(r.Moved, ", "))
	}
	return b.String()
}

// checkSummary words one check for the one-line review summary. A fixing
// check that reported writes names them instead of its duration, so a reviewer
// sees what the pass produced.
func checkSummary(check CheckResult) string {
	name := check.Name
	if check.Reused != nil {
		name += " reused"
	}
	if len(check.Changed) > 0 {
		if check.Reused != nil {
			return name + ", changed: " + strings.Join(check.Changed, ", ")
		}
		return name + " changed: " + strings.Join(check.Changed, ", ")
	}
	if check.Reused != nil {
		return name
	}
	return fmt.Sprintf("%s %s", name, formatDuration(check.Duration))
}

// Feedback is the failing checks' output, tail-trimmed, for the worker.
func (r Result) Feedback(maxLines int) string {
	if maxLines <= 0 {
		maxLines = defaultFeedbackLines
	}
	failed := r.Failed()
	if len(failed) == 0 {
		return ""
	}
	var b strings.Builder
	for i, check := range failed {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "### %s failed: `%s`\n\n", check.Name, check.Command)
		lines := splitLines(check.Output)
		trimmed := false
		if len(lines) > maxLines {
			lines = lines[len(lines)-maxLines:]
			trimmed = true
		}
		b.WriteString("```text\n")
		if trimmed {
			b.WriteString("... earlier output trimmed ...\n")
		}
		b.WriteString(strings.Join(lines, "\n"))
		if len(lines) > 0 {
			b.WriteString("\n")
		}
		b.WriteString("```\n")
	}
	b.WriteString("\nThe full output is in the verify log.\n")
	return b.String()
}

// reuseNote words a reused pass for the verify log, such as
// "reused from gate at 19:18:03, ran 1m50s".
func reuseNote(record *Record) string {
	note := "reused"
	if record.Source != "" {
		note += " from " + record.Source
	}
	if finished, err := time.Parse(time.RFC3339, record.FinishedAt); err == nil {
		note += " at " + finished.Format("15:04:05")
	}
	note += ", ran " + formatDuration(time.Duration(record.DurationMS)*time.Millisecond)
	return note
}

// formatDuration keeps a timing short in summaries. A check faster than a
// tenth of a second reads as 0s, which is close enough for a person scanning
// the line.
func formatDuration(d time.Duration) string {
	if d < 100*time.Millisecond {
		return "0s"
	}
	return d.Round(100 * time.Millisecond).String()
}

// splitLines returns the output's lines without a trailing empty line.
func splitLines(output string) []string {
	trimmed := strings.TrimRight(output, "\n")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

// ChangedPaths returns the paths whose snapshot value differs, sorted.
func ChangedPaths(before, after map[string]string) []string {
	seen := make(map[string]bool)
	for path, value := range after {
		if before[path] != value {
			seen[path] = true
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			seen[path] = true
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// Snapshot maps every changed path in dir to its status and content digest.
// Hashing the content catches a fix or check that rewrites a file already
// listed as modified. A caller that compares two snapshots takes them with the
// same working tree state in between.
func Snapshot(ctx context.Context, dir string) (map[string]string, error) {
	cmd := exec.CommandContext(
		ctx,
		"git",
		"status",
		"--porcelain=v1",
		"-z",
		"--untracked-files=all",
	)
	cmd.Dir = dir
	// A status read must not write the index. Otherwise two checks running in
	// parallel, or an agent reading the worktree while the run stages, can
	// collide over index.lock.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("snapshot worktree: %w", err)
	}
	snapshot := map[string]string{}
	tokens := strings.Split(string(output), "\x00")
	for i := 0; i < len(tokens); i++ {
		entry := tokens[i]
		if len(entry) < 4 {
			continue
		}
		status := entry[:2]
		path := entry[3:]
		snapshot[path] = status + ":" + fileDigest(filepath.Join(dir, filepath.FromSlash(path)))
		if strings.ContainsAny(status, "RC") && i+1 < len(tokens) && tokens[i+1] != "" {
			i++
			snapshot[tokens[i]] = "D:missing"
		}
	}
	return snapshot, nil
}

// fileDigest hashes one file, or records that it is missing.
func fileDigest(path string) string {
	content, err := os.ReadFile(path) //nolint:gosec // path comes from git status in the worktree
	if err != nil {
		return "missing"
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
