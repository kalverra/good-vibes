package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// opencodeSession is one entry from `opencode session list --format json`.
type opencodeSession struct {
	ID string `json:"id"`
}

// opencodeExport is the document `opencode session export <id>` prints. Only
// the messages matter: the info totals repeat what the messages already hold.
type opencodeExport struct {
	Messages []opencodeMessage `json:"messages"`
}

// opencodeMessage is one message in an exported session. Older exports nest
// the message under "info"; newer ones keep it at the top level. Both shapes
// carry the same model, cost, and token fields.
type opencodeMessage struct {
	Type       string           `json:"type"`
	Role       string           `json:"role"`
	Info       *opencodeMessage `json:"info"`
	Model      opencodeModel    `json:"model"`
	ModelID    string           `json:"modelID"`
	ProviderID string           `json:"providerID"`
	Cost       *float64         `json:"cost"`
	Tokens     opencodeTokens   `json:"tokens"`
	// Finish is the assistant's stop reason, such as "stop" or "tool-calls".
	Finish string `json:"finish"`
	// Outcome is an idle marker's result, such as "succeeded".
	Outcome string       `json:"outcome"`
	Time    opencodeTime `json:"time"`
}

// opencodeTime is the created time OpenCode records on every message.
type opencodeTime struct {
	Created int64 `json:"created"`
}

// opencodeModel names the model a message ran on. Newer exports use id;
// older ones use modelID.
type opencodeModel struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

// opencodeTokens is one message's token counts. Input excludes both cache
// parts, which are added when the counts become a Usage.
type opencodeTokens struct {
	Input     int `json:"input"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
	Cache     struct {
		Read  int `json:"read"`
		Write int `json:"write"`
	} `json:"cache"`
}

// SessionUsage reads the newest OpenCode session for dir and sums its assistant
// messages per provider/model. OpenCode records a cost per message, so a total
// keeps HasCost true only when every contributing message had one. An empty
// session list returns an empty map, not an error.
func (opencodeAdapter) SessionUsage(dir, _ string) (map[string]Usage, string, error) {
	id, err := opencodeNewestSession(dir)
	if err != nil {
		return nil, "", err
	}
	if id == "" {
		return map[string]Usage{}, "", nil
	}
	export, err := opencodeSessionExport(dir, id)
	if err != nil {
		return nil, "", err
	}
	return opencodeTotals(export), id, nil
}

// TurnEnded confirms a turn from the newest OpenCode session in dir. A turn is
// done when an idle marker after since reports success and the newest assistant
// message stopped cleanly. An idle marker from before the prompt says nothing
// about this turn; a lack of any marker does too.
func (opencodeAdapter) TurnEnded(dir, _ string, since time.Time) (bool, bool, error) {
	id, err := opencodeNewestSession(dir)
	if err != nil {
		return false, false, err
	}
	if id == "" {
		return false, false, nil
	}
	export, err := opencodeSessionExport(dir, id)
	if err != nil {
		return false, false, err
	}
	return opencodeTurnEnded(export, since)
}

// opencodeNewestSession returns the first session in OpenCode's newest-first
// list, or "" when the project has no sessions.
func opencodeNewestSession(dir string) (string, error) {
	ctx := context.Background()
	listOut, err := opencodeCommand(ctx, dir, "session", "list", "--format", "json").Output()
	if err != nil {
		return "", fmt.Errorf("list opencode sessions: %w", err)
	}
	var sessions []opencodeSession
	if strings.TrimSpace(string(listOut)) != "" {
		if err := json.Unmarshal(listOut, &sessions); err != nil {
			return "", fmt.Errorf("read opencode session list: %w", err)
		}
	}
	for _, session := range sessions {
		if session.ID != "" {
			return session.ID, nil
		}
	}
	return "", nil
}

// opencodeSessionExport reads one session's exported messages.
func opencodeSessionExport(dir, id string) (opencodeExport, error) {
	ctx := context.Background()
	exportOut, err := opencodeCommand(ctx, dir, "session", "export", id).Output()
	if err != nil {
		return opencodeExport{}, fmt.Errorf("read opencode session %s: %w", id, err)
	}
	var export opencodeExport
	if err := json.Unmarshal(exportOut, &export); err != nil {
		return opencodeExport{}, fmt.Errorf("read opencode session %s: %w", id, err)
	}
	return export, nil
}

// opencodeTurnEnded reads the export's turn-end record. ended is true only
// when an idle marker after since reports success and the newest assistant
// message stopped. ok reports that an idle marker for this turn exists.
func opencodeTurnEnded(export opencodeExport, since time.Time) (bool, bool, error) {
	marker := false
	succeeded := false
	stop := false
	lastAssistant := int64(-1)
	for _, message := range export.Messages {
		kind, finish, outcome, created := opencodeMessageTurn(message)
		switch kind {
		case "assistant":
			// Exports can list messages out of order, so take the newest by
			// creation time. Equal times keep export order.
			if created >= lastAssistant {
				lastAssistant = created
				stop = finish == "stop"
			}
		case "idle":
			if created > since.UnixMilli() {
				marker = true
				succeeded = succeeded || outcome == "succeeded"
			}
		}
	}
	if !marker {
		return false, false, nil
	}
	return succeeded && stop, true, nil
}

// opencodeMessageTurn returns the fields that mark a turn's end. Older exports
// nest them under info; newer ones keep them at the top level.
func opencodeMessageTurn(message opencodeMessage) (kind, finish, outcome string, created int64) {
	kind = message.Type
	if kind == "" {
		kind = message.Role
	}
	finish = message.Finish
	outcome = message.Outcome
	created = message.Time.Created
	if info := message.Info; info != nil {
		if kind == "" {
			kind = info.Type
		}
		if kind == "" {
			kind = info.Role
		}
		if info.Finish != "" || info.Outcome != "" || info.Time.Created != 0 {
			finish = info.Finish
			outcome = info.Outcome
			created = info.Time.Created
		}
	}
	return kind, finish, outcome, created
}

// opencodeCommand builds one local read command in dir.
func opencodeCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "opencode", args...) //nolint:gosec // argv is built from constants and a session id
	cmd.Dir = dir
	return cmd
}

// opencodeTotals sums assistant messages per model. A message with no recorded
// cost leaves its model's total unpriced, so the caller can estimate it.
func opencodeTotals(export opencodeExport) map[string]Usage {
	totals := make(map[string]Usage)
	priced := make(map[string]bool)
	for _, message := range export.Messages {
		model, cost, tokens := opencodeMessageSpend(message)
		if cost == nil && !tokens.hasTokens() {
			continue
		}
		total := totals[model]
		if _, seen := totals[model]; !seen {
			priced[model] = true
		}
		total.InputTokens += tokens.Input + tokens.Cache.Read + tokens.Cache.Write
		total.OutputTokens += tokens.Output + tokens.Reasoning
		total.CacheReadTokens += tokens.Cache.Read
		total.CacheWriteTokens += tokens.Cache.Write
		if cost != nil {
			total.CostUSD += *cost
		} else {
			priced[model] = false
		}
		total.HasCost = priced[model]
		totals[model] = total
	}
	return totals
}

// opencodeMessageSpend returns the parts of one message that can spend. Older
// exports nest the fields under info, newer ones do not.
func opencodeMessageSpend(message opencodeMessage) (string, *float64, opencodeTokens) {
	kind := message.Type
	if kind == "" {
		kind = message.Role
	}
	model := message.Model
	modelID := message.ModelID
	providerID := message.ProviderID
	cost := message.Cost
	tokens := message.Tokens
	if info := message.Info; info != nil {
		if kind == "" {
			kind = info.Type
		}
		if kind == "" {
			kind = info.Role
		}
		model = info.Model
		modelID = info.ModelID
		providerID = info.ProviderID
		cost = info.Cost
		tokens = info.Tokens
	}
	if kind != "assistant" {
		return "", nil, opencodeTokens{}
	}
	if model.ID != "" {
		modelID = model.ID
	} else if model.ModelID != "" {
		modelID = model.ModelID
	}
	if model.ProviderID != "" {
		providerID = model.ProviderID
	}
	return opencodeModelKey(providerID, modelID), cost, tokens
}

// opencodeModelKey joins the provider and model the way model flags and the
// price catalog spell them. A message without a provider keeps the bare model.
func opencodeModelKey(providerID, modelID string) string {
	switch {
	case providerID == "":
		return modelID
	case modelID == "":
		return providerID
	default:
		return providerID + "/" + modelID
	}
}

// hasTokens reports whether a message reported any token count.
func (t opencodeTokens) hasTokens() bool {
	return t.Input != 0 || t.Output != 0 || t.Reasoning != 0 ||
		t.Cache.Read != 0 || t.Cache.Write != 0
}
