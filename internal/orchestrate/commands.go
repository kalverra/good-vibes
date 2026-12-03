package orchestrate

import (
	"sort"
	"strings"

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
