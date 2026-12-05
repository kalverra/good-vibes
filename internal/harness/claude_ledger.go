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
					CacheCreation            struct {
						Ephemeral1hInputTokens int `json:"ephemeral_1h_input_tokens"`
					} `json:"cache_creation"`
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
				OutputTokens:       line.Message.Usage.OutputTokens,
				CacheReadTokens:    line.Message.Usage.CacheReadInputTokens,
				CacheWriteTokens:   line.Message.Usage.CacheCreationInputTokens,
				CacheWrite1hTokens: line.Message.Usage.CacheCreation.Ephemeral1hInputTokens,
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
		total.CacheWrite1hTokens += message.usage.CacheWrite1hTokens
		totals[message.model] = total
	}
	return totals
}
