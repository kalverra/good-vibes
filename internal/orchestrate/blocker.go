package orchestrate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/harness"
)

// blockerDir is where each turn keeps its optional request file inside the
// lane worktree's run folder.
const blockerDir = "blockers"

const (
	// maxBlockRequestBytes caps one request file so a runaway agent cannot flood
	// the run record or the feed.
	maxBlockRequestBytes = 64 << 10
	// maxBlockFieldBytes caps the question and remedy separately.
	maxBlockFieldBytes = 16 << 10
)

// blockRequestSection tells an agent how to ask for a person. callHarness adds
// it to every turn's prompt after the role template.
const blockRequestSection = `## If you need a person

If a decision, permission, or missing information prevents this turn from
finishing, state the question in your normal output and write this file:
%s

{"question":"What do you need answered?","remedy":"The concrete next action"}

Then end your turn. Do not guess or start other work. Remedy is optional.
`

// blockRequestPath names the request file for one turn. The transcript name is
// unique per turn, so two reviewers or two lanes never share a path.
func (l *lane) blockRequestPath(logName string) string {
	stem := strings.TrimSuffix(logName, filepath.Ext(logName))
	if stem == "" {
		stem = "turn"
	}
	return l.runFile(filepath.Join(blockerDir, stem+".json"))
}

// prepareBlockRequest creates the request folder and clears a stale file, so a
// resumed turn cannot apply an earlier attempt's question twice.
func (l *lane) prepareBlockRequest(logName string) (string, error) {
	path := l.blockRequestPath(logName)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", fmt.Errorf("create block request folder: %w", err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("clear block request %s: %w", path, err)
	}
	return path, nil
}

// blockRequestPrompt adds the request instructions for this turn.
func blockRequestPrompt(prompt, path string) string {
	return prompt + "\n\n" + fmt.Sprintf(blockRequestSection, path)
}

// readBlockRequest reads and consumes one explicit request. A missing file
// means the agent asked for nothing. A malformed or oversized file is a turn
// error that names its path instead of silently dropping the request.
func readBlockRequest(path string) (*harness.BlockRequest, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read block request %s: %w", path, err)
	}
	if info.Size() > maxBlockRequestBytes {
		return nil, fmt.Errorf(
			"block request %s is too large: %d bytes (limit %d)",
			path,
			info.Size(),
			maxBlockRequestBytes,
		)
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the lane worktree
	if err != nil {
		return nil, fmt.Errorf("read block request %s: %w", path, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var request harness.BlockRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("parse block request %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse block request %s: unexpected trailing data", path)
	}
	request.Question = strings.TrimSpace(request.Question)
	request.Remedy = strings.TrimSpace(request.Remedy)
	if request.Question == "" {
		return nil, fmt.Errorf("block request %s has an empty question", path)
	}
	if len(request.Question) > maxBlockFieldBytes || len(request.Remedy) > maxBlockFieldBytes {
		return nil, fmt.Errorf(
			"block request %s has oversized text (limit %d bytes per field)",
			path,
			maxBlockFieldBytes,
		)
	}
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("consume block request %s: %w", path, err)
	}
	return &request, nil
}

// nextBlocker builds the saved blocker for a blocked turn. A repeated hosted
// block without a new request keeps the saved question and remedy for the same
// role, while the agent name always refreshes.
func nextBlocker(prev *Blocker, role, agent string, request *harness.BlockRequest) *Blocker {
	blocker := &Blocker{Role: role, Agent: agent}
	if request != nil {
		blocker.Question = strings.TrimSpace(request.Question)
		blocker.Remedy = strings.TrimSpace(request.Remedy)
		return blocker
	}
	if prev != nil && prev.Role == role {
		blocker.Question = prev.Question
		blocker.Remedy = prev.Remedy
	}
	return blocker
}

// blockedReason is the short stop reason the desktop and multiplexer
// notifications show. It comes from the blocker that was just saved, so a
// repeated hosted block keeps a question the agent already gave. The resume
// command stays in the view's next-step line, not in the reason.
func blockedReason(blocker *Blocker) string {
	role := "the agent"
	agent := ""
	if blocker != nil {
		if blocker.Role != "" {
			role = blocker.Role
		}
		agent = blocker.Agent
		if question := oneLine(blocker.Question); question != "" {
			return fmt.Sprintf("%s needs you: %s", role, truncateRunes(question, 200))
		}
	}
	if agent != "" {
		return fmt.Sprintf("%s is blocked in Herdr agent %s", role, agent)
	}
	return role + " is blocked"
}

// oneLine collapses whitespace so a multi-line question stays a short reason.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// cloneBlocker copies a saved blocker so an event never shares memory with the
// running cursor.
func cloneBlocker(blocker *Blocker) *Blocker {
	if blocker == nil {
		return nil
	}
	clone := *blocker
	return &clone
}
