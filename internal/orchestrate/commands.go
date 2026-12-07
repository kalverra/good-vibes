package orchestrate

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

// commandLimit is how many of a run's slowest shell commands the record keeps.
// A long run can run thousands, and only the slowest few explain the time.
const commandLimit = 30

// Command kinds. A kind is a rough group for a table, not a gate.
const (
	commandTest  = "test"
	commandBuild = "build"
	commandLint  = "lint"
	commandOther = "other"
)

// RecordCommands folds a turn's shell commands into the run's command list.
// Commands merge by normalized text, and only the slowest commandLimit stay.
func (c *recorder) RecordCommands(commands []harness.CommandRun) {
	if len(commands) == 0 {
		return
	}
	checks := configuredChecks(c.r.opts.Config)
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	c.r.run.Commands = mergeCommands(c.r.run.Commands, commands, checks)
}

// mergeCommands folds new runs into existing stats, merges equal normalized
// text, and returns the slowest commandLimit entries.
func mergeCommands(
	existing []CommandStat,
	runs []harness.CommandRun,
	checks []config.CheckConfig,
) []CommandStat {
	merged := make(map[string]CommandStat, len(existing)+len(runs))
	order := make([]string, 0, len(existing)+len(runs))
	add := func(stat CommandStat) {
		if _, ok := merged[stat.Command]; !ok {
			order = append(order, stat.Command)
		}
		merged[stat.Command] = stat
	}
	for _, stat := range existing {
		command := normalizeCommand(stat.Command)
		if command == "" {
			continue
		}
		stat.Command = command
		if _, ok := merged[command]; ok {
			current := merged[command]
			current.Count += stat.Count
			current.DurationMS += stat.DurationMS
			merged[command] = current
			continue
		}
		add(stat)
	}
	for _, run := range runs {
		command := normalizeCommand(run.Command)
		if command == "" {
			continue
		}
		stat, ok := merged[command]
		if !ok {
			stat = CommandStat{Command: command, Kind: commandKind(command), Check: commandCheck(command, checks)}
			order = append(order, command)
		}
		stat.Count++
		stat.DurationMS += max(run.DurationMS, 0)
		merged[command] = stat
	}

	stats := make([]CommandStat, 0, len(order))
	for _, command := range order {
		stat := merged[command]
		// Recompute the derived fields so an entry saved by an older binary
		// gains a kind or check it did not record.
		stat.Kind = commandKind(command)
		stat.Check = commandCheck(command, checks)
		stats = append(stats, stat)
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].DurationMS != stats[j].DurationMS {
			return stats[i].DurationMS > stats[j].DurationMS
		}
		if stats[i].Count != stats[j].Count {
			return stats[i].Count > stats[j].Count
		}
		return stats[i].Command < stats[j].Command
	})
	if len(stats) > commandLimit {
		stats = stats[:commandLimit]
	}
	return stats
}

// configuredChecks lists every gate check a run may execute. A worker's raw
// command matches a check when its normalized text equals the check's run; a
// quick form never matches, because a narrow run is the legitimate use.
func configuredChecks(cfg config.Config) []config.CheckConfig {
	checks := make([]config.CheckConfig, 0,
		len(cfg.Implement.Verify.Checks)+len(cfg.Implement.Final.Verify.Checks))
	checks = append(checks, cfg.Implement.Verify.Checks...)
	checks = append(checks, cfg.Implement.Final.Verify.Checks...)
	return checks
}

// normalizeCommand makes two spellings of one command compare equal. A leading
// `cd <dir> &&` is dropped, the text is cut at the first pipe, `2>&1`, or `;`,
// and runs of space collapse.
func normalizeCommand(command string) string {
	command = strings.TrimSpace(command)
	command = stripLeadingCD(command)
	command = cutCommandTail(command)
	return strings.Join(strings.Fields(command), " ")
}

// stripLeadingCD drops a `cd <dir> &&` prefix, with or without spaces around
// the `&&`.
func stripLeadingCD(command string) string {
	before, after, ok := strings.Cut(command, "&&")
	if !ok {
		return command
	}
	head := strings.TrimSpace(before)
	if head != "cd" && !strings.HasPrefix(head, "cd ") {
		return command
	}
	return strings.TrimSpace(after)
}

// cutCommandTail drops everything from the first pipe, `2>&1`, or semicolon.
func cutCommandTail(command string) string {
	cut := len(command)
	for _, marker := range []string{"|", "2>&1", ";"} {
		if index := strings.Index(command, marker); index >= 0 && index < cut {
			cut = index
		}
	}
	return command[:cut]
}

// commandKind groups a normalized command by its leading words. The list is
// short on purpose: a command it does not know is `other`.
func commandKind(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return commandOther
	}
	switch fields[0] {
	case "go":
		if len(fields) > 1 {
			switch fields[1] {
			case "test":
				return commandTest
			case "build":
				return commandBuild
			}
		}
	case "pytest":
		return commandTest
	case "make":
		return commandBuild
	case "golangci-lint", "rumdl", "gofmt":
		return commandLint
	}
	return commandOther
}

// commandCheck names the configured check whose full run is exactly this
// command, or "" when none matches.
func commandCheck(command string, checks []config.CheckConfig) string {
	for _, check := range checks {
		if normalizeCommand(check.Run) == command {
			return check.Name
		}
	}
	return ""
}

// handRunFloor is how long a family-matched command must take to count as a
// hand run. A shorter narrow run is the quick feedback the worker prompt asks
// for. An exact full run counts at any duration.
const handRunFloor = 60 * time.Second

// matchHandRun reports whether one raw command does a configured check's job.
// An exact full run matches at any duration. Otherwise the command's leading
// fields must equal a check family, which is the check's run up to the first
// path field, and the run must last at least handRunFloor. The longest family
// wins, and ties keep config order. extra lists the command's flag fields the
// check's run does not have.
func matchHandRun(command string, durationMS int64, checks []config.CheckConfig) (config.CheckConfig, []string, bool) {
	command = normalizeCommand(command)
	if command == "" {
		return config.CheckConfig{}, nil, false
	}
	// An exact full run is the clearest duplicate and counts however short it
	// was. Find it before the quick-form and family passes so a full run that
	// happens to read like another check's quick form still counts.
	for _, check := range checks {
		run := normalizeCommand(check.Run)
		if run != "" && command == run {
			return check, nil, true
		}
	}
	for _, check := range checks {
		if quick := normalizeCommand(check.Quick); quick != "" && command == quick {
			// The configured quick form is the narrow run the worker prompt
			// asks for, even when it lasts past the floor.
			return config.CheckConfig{}, nil, false
		}
	}
	if time.Duration(durationMS)*time.Millisecond < handRunFloor {
		return config.CheckConfig{}, nil, false
	}
	fields := strings.Fields(command)
	var (
		best     config.CheckConfig
		bestSize int
	)
	for _, check := range checks {
		family := checkFamily(normalizeCommand(check.Run))
		if len(family) == 0 || len(family) > len(fields) || len(family) <= bestSize {
			continue
		}
		if !slices.Equal(fields[:len(family)], family) {
			continue
		}
		best = check
		bestSize = len(family)
	}
	if bestSize == 0 {
		return config.CheckConfig{}, nil, false
	}
	return best, extraFlags(fields, strings.Fields(normalizeCommand(best.Run))), true
}

// checkFamily is a check's run split into fields up to the first path field.
// The path boundary keeps a narrow command such as `go test ./internal/gate/`
// matching the `go test` family without hard-coding one language's tool names.
func checkFamily(run string) []string {
	fields := strings.Fields(run)
	for i, field := range fields {
		if isPathField(field) {
			return fields[:i]
		}
	}
	return fields
}

// isPathField reports whether a command field names a path, so a family stops
// before it. A field starting with `.`, `/`, or `~` is a path, as is any field
// holding `...`.
func isPathField(field string) bool {
	return strings.HasPrefix(field, ".") ||
		strings.HasPrefix(field, "/") ||
		strings.HasPrefix(field, "~") ||
		strings.Contains(field, "...")
}

// extraFlags lists the command's flag fields that the check's run does not
// have, in command order. A flag the run already passes is part of the check,
// not a worker's addition.
func extraFlags(command, run []string) []string {
	have := make(map[string]bool, len(run))
	for _, field := range run {
		if strings.HasPrefix(field, "-") {
			have[field] = true
		}
	}
	var extra []string
	seen := make(map[string]bool, len(command))
	for _, field := range command {
		if !strings.HasPrefix(field, "-") || have[field] || seen[field] {
			continue
		}
		seen[field] = true
		extra = append(extra, field)
	}
	return extra
}

// handRunsForTurn folds one turn's commands into the hand runs the next worker
// prompt names. Equal normalized commands merge, and their total time decides
// whether a family match reached the floor.
func handRunsForTurn(commands []harness.CommandRun, cfg config.Config) []HandRun {
	if len(commands) == 0 {
		return nil
	}
	checks, finalOnly := configuredCheckList(cfg)
	type group struct {
		command    string
		durationMS int64
		count      int
	}
	groups := make(map[string]*group, len(commands))
	order := make([]string, 0, len(commands))
	for _, run := range commands {
		command := normalizeCommand(run.Command)
		if command == "" {
			continue
		}
		existing, ok := groups[command]
		if !ok {
			existing = &group{command: command}
			groups[command] = existing
			order = append(order, command)
		}
		existing.count++
		existing.durationMS += max(run.DurationMS, 0)
	}
	var handRuns []HandRun
	for _, command := range order {
		group := groups[command]
		check, extra, ok := matchHandRun(group.command, group.durationMS, checks)
		if !ok {
			continue
		}
		handRuns = append(handRuns, HandRun{
			Command:    group.command,
			Check:      check.Name,
			Final:      finalOnly[check.Name],
			Count:      group.count,
			DurationMS: group.durationMS,
			Extra:      extra,
		})
	}
	return handRuns
}

// configuredCheckList gathers every check a run may execute, in config order,
// and marks the ones only final verify runs.
func configuredCheckList(cfg config.Config) ([]config.CheckConfig, map[string]bool) {
	implement := cfg.Implement.Verify.Checks
	final := cfg.Implement.Final.Verify.Checks
	checks := make([]config.CheckConfig, 0, len(implement)+len(final))
	checks = append(checks, implement...)
	checks = append(checks, final...)
	implemented := make(map[string]bool, len(implement))
	for _, check := range implement {
		implemented[check.Name] = true
	}
	finalOnly := make(map[string]bool, len(final))
	for _, check := range final {
		if !implemented[check.Name] {
			finalOnly[check.Name] = true
		}
	}
	return checks, finalOnly
}
