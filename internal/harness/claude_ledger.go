package harness

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// claudeSyntheticModel marks a message Claude Code generated without a model
// call. It never carries spend, so its usage must not be counted.
const claudeSyntheticModel = "<synthetic>"

// claudeMessageUsage is the last usage seen for one Claude Code message. One
// assistant message is written as several lines, one per content block, and
// every line repeats the same id and usage, so a message is counted once.
type claudeMessageUsage struct {
	model string
	usage Usage
}

// SessionUsage reads a Claude Code session's own log for its token totals. The
// log records no cost, so every total leaves HasCost false for the caller to
// price. An empty session or a missing log returns an empty map, not an error.
func (claudeAdapter) SessionUsage(_, session string) (map[string]Usage, string, error) {
	if session == "" {
		return map[string]Usage{}, "", nil
	}
	config := claudeConfigDir()
	if config == "" {
		return map[string]Usage{}, session, nil
	}
	// The session id is unique, so a glob avoids re-implementing Claude Code's
	// working-directory encoding. Sub-agent sessions sit in a sibling directory.
	patterns := []string{
		filepath.Join(config, "projects", "*", session+".jsonl"),
		filepath.Join(config, "projects", "*", session, "subagents", "*.jsonl"),
	}
	var paths []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, session, fmt.Errorf("find claude session log: %w", err)
		}
		paths = append(paths, matches...)
	}

	messages := make(map[string]claudeMessageUsage)
	for _, path := range paths {
		if err := readClaudeSession(path, messages); err != nil {
			return nil, session, err
		}
	}
	return claudeTotals(messages), session, nil
}

// TurnEnded confirms a turn from the pinned Claude Code session log. Claude Code
// ends a turn with an assistant entry whose stop_reason is end_turn. The newest
// conversational entry after since decides: a later tool_use or user entry means
// the turn is still going. ok is false when the log has nothing after since.
func (claudeAdapter) TurnEnded(_, session string, since time.Time) (bool, bool, error) {
	if session == "" {
		return false, false, nil
	}
	config := claudeConfigDir()
	if config == "" {
		return false, false, nil
	}
	paths, err := filepath.Glob(filepath.Join(config, "projects", "*", session+".jsonl"))
	if err != nil {
		return false, false, fmt.Errorf("find claude session log: %w", err)
	}
	var latest claudeTurnRecord
	for _, path := range paths {
		record, err := readClaudeTurnRecord(path, since)
		if err != nil {
			return false, false, err
		}
		// A session id is unique, so there is normally one log. If a copy
		// exists, the newest entry across both logs decides.
		if record.found && (!latest.found || !record.when.Before(latest.when)) {
			latest = record
		}
	}
	return latest.ended, latest.found, nil
}

// claudeTurnRecord is the newest conversational entry after a prompt time.
type claudeTurnRecord struct {
	when  time.Time
	ended bool
	found bool
}

// readClaudeTurnRecord reads one session log's newest conversational entry
// after since. Sidechain entries belong to a sub-agent's conversation, and
// bookkeeping entries such as turn_duration say nothing about the turn.
func readClaudeTurnRecord(path string, since time.Time) (claudeTurnRecord, error) {
	file, err := os.Open(path) //nolint:gosec // the path comes from Claude Code's store
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return claudeTurnRecord{}, nil
		}
		return claudeTurnRecord{}, fmt.Errorf("read claude session log %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	var latest claudeTurnRecord
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Timestamp   string `json:"timestamp"`
			Message     struct {
				StopReason string `json:"stop_reason"`
			} `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.IsSidechain || (entry.Type != "assistant" && entry.Type != "user") {
			continue
		}
		when, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err != nil || !when.After(since) {
			continue
		}
		if latest.found && when.Before(latest.when) {
			continue
		}
		latest = claudeTurnRecord{
			when:  when,
			ended: entry.Type == "assistant" && entry.Message.StopReason == "end_turn",
			found: true,
		}
	}
	if err := scanner.Err(); err != nil {
		return claudeTurnRecord{}, fmt.Errorf("read claude session log %s: %w", path, err)
	}
	return latest, nil
}

// claudeConfigDir is where Claude Code keeps its projects. The runner inherits
// the agent's environment, so the agent and this reader agree on the store.
func claudeConfigDir() string {
	if dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude")
}

// readClaudeSession adds one session log's message usages to messages. A line
// that is malformed or still being written is skipped; a missing file is not an
// error.
func readClaudeSession(path string, messages map[string]claudeMessageUsage) error {
	file, err := os.Open(path) //nolint:gosec // the path comes from Claude Code's store
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read claude session log %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var line struct {
			Message struct {
				ID    string `json:"id"`
				Model string `json:"model"`
				Usage struct {
					InputTokens              int `json:"input_tokens"`
					OutputTokens             int `json:"output_tokens"`
					CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			continue
		}
		if line.Message.ID == "" || line.Message.Model == claudeSyntheticModel {
			continue
		}
		messages[line.Message.ID] = claudeMessageUsage{
			model: line.Message.Model,
			usage: Usage{
				InputTokens: line.Message.Usage.InputTokens +
					line.Message.Usage.CacheCreationInputTokens +
					line.Message.Usage.CacheReadInputTokens,
				OutputTokens:     line.Message.Usage.OutputTokens,
				CacheReadTokens:  line.Message.Usage.CacheReadInputTokens,
				CacheWriteTokens: line.Message.Usage.CacheCreationInputTokens,
			},
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read claude session log %s: %w", path, err)
	}
	return nil
}

// claudeTotals sums the deduplicated messages per model.
func claudeTotals(messages map[string]claudeMessageUsage) map[string]Usage {
	totals := make(map[string]Usage)
	for _, message := range messages {
		if message.usage.InputTokens == 0 && message.usage.OutputTokens == 0 {
			continue
		}
		total := totals[message.model]
		total.InputTokens += message.usage.InputTokens
		total.OutputTokens += message.usage.OutputTokens
		total.CacheReadTokens += message.usage.CacheReadTokens
		total.CacheWriteTokens += message.usage.CacheWriteTokens
		totals[message.model] = total
	}
	return totals
}
