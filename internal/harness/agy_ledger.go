package harness

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// agyHistoryEntry is one line of Antigravity's conversation index. A line for a
// slash command has no conversation, so ConversationID can be empty.
type agyHistoryEntry struct {
	Workspace      string `json:"workspace"`
	ConversationID string `json:"conversationId"`
	Timestamp      int64  `json:"timestamp"`
}

// agyPlannerStep is the spend-bearing part of one transcript line. Only
// PLANNER_RESPONSE steps carry tokens, and they name no model.
type agyPlannerStep struct {
	Type            string `json:"type"`
	InputTokens     int    `json:"input_tokens"`
	CacheReadTokens int    `json:"cache_read_tokens"`
	OutputTokens    int    `json:"output_tokens"`
}

// SessionUsage reads Antigravity's history index for the newest conversation in
// dir, then sums that conversation's planner steps. Antigravity records no
// model and no cost, so every total lands under one empty model key with
// HasCost false for the caller to price at the launched model. A missing index
// or transcript returns an empty map, not an error.
func (agyAdapter) SessionUsage(dir, _ string) (map[string]Usage, string, error) {
	config := agyConfigDir()
	if config == "" {
		return map[string]Usage{}, "", nil
	}
	id, err := agyNewestConversation(filepath.Join(config, "history.jsonl"), dir)
	if err != nil {
		return nil, "", err
	}
	if id == "" {
		return map[string]Usage{}, "", nil
	}
	totals, err := agyTranscriptTotals(filepath.Join(config, "brain", id, ".system_generated", "logs"))
	if err != nil {
		return nil, id, err
	}
	return totals, id, nil
}

// agyConfigDir is where Antigravity keeps its index and transcripts. The runner
// inherits the agent's environment, so the agent and this reader agree on the
// store.
func agyConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

// agyNewestConversation returns the newest indexed conversation for dir. A
// slash command entry has no conversation and is skipped.
func agyNewestConversation(index, dir string) (string, error) {
	file, err := os.Open(index) //nolint:gosec // the path comes from Antigravity's store
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("read antigravity history: %w", err)
	}
	defer func() { _ = file.Close() }()

	var newest agyHistoryEntry
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var entry agyHistoryEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.ConversationID == "" || !agySameWorkspace(entry.Workspace, dir) {
			continue
		}
		if entry.Timestamp >= newest.Timestamp {
			newest = entry
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("read antigravity history: %w", err)
	}
	return newest.ConversationID, nil
}

// agySameWorkspace reports whether an index entry names the run's directory.
// The index stores an absolute path, so compare cleaned and resolved forms to
// survive a symlinked temp dir or worktree.
func agySameWorkspace(workspace, dir string) bool {
	if workspace == "" || dir == "" {
		return false
	}
	if filepath.Clean(workspace) == filepath.Clean(dir) {
		return true
	}
	absWorkspace, workspaceErr := filepath.Abs(workspace)
	absDir, dirErr := filepath.Abs(dir)
	if workspaceErr != nil || dirErr != nil {
		return false
	}
	if absWorkspace == absDir {
		return true
	}
	realWorkspace, workspaceErr := filepath.EvalSymlinks(absWorkspace)
	realDir, dirErr := filepath.EvalSymlinks(absDir)
	return workspaceErr == nil && dirErr == nil && realWorkspace == realDir
}

// agyTranscriptTotals reads the full transcript when present, falling back to
// Antigravity's truncated copy. A conversation with neither file has no spend.
func agyTranscriptTotals(logsDir string) (map[string]Usage, error) {
	for _, name := range []string{"transcript_full.jsonl", "transcript.jsonl"} {
		totals, found, err := readAgyTranscript(filepath.Join(logsDir, name))
		if err != nil {
			return nil, err
		}
		if found {
			return totals, nil
		}
	}
	return map[string]Usage{}, nil
}

// readAgyTranscript sums one transcript's planner steps. A malformed or
// half-written line is skipped; found reports whether the file exists.
func readAgyTranscript(path string) (map[string]Usage, bool, error) {
	file, err := os.Open(path) //nolint:gosec // the path comes from Antigravity's store
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read antigravity transcript %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	var total Usage
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var step agyPlannerStep
		if err := json.Unmarshal(scanner.Bytes(), &step); err != nil {
			continue
		}
		if step.Type != "PLANNER_RESPONSE" {
			continue
		}
		total.InputTokens += step.InputTokens + step.CacheReadTokens
		total.OutputTokens += step.OutputTokens
		total.CacheReadTokens += step.CacheReadTokens
	}
	if err := scanner.Err(); err != nil {
		return nil, true, fmt.Errorf("read antigravity transcript %s: %w", path, err)
	}
	if total.InputTokens == 0 && total.OutputTokens == 0 {
		return map[string]Usage{}, true, nil
	}
	return map[string]Usage{"": total}, true, nil
}
