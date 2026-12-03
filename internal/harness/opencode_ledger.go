package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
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
// carry the same content, timing, model, cost, and token fields.
type opencodeMessage struct {
	Type       string           `json:"type"`
	Role       string           `json:"role"`
	Info       *opencodeMessage `json:"info"`
	Content    []opencodePart   `json:"content"`
	Time       opencodeTime     `json:"time"`
	Model      opencodeModel    `json:"model"`
	ModelID    string           `json:"modelID"`
	ProviderID string           `json:"providerID"`
	Cost       *float64         `json:"cost"`
	Tokens     opencodeTokens   `json:"tokens"`
}

// opencodePart is one content part of a message. Only a shell tool part carries
// a command and a run time this ledger reads.
type opencodePart struct {
	Type  string            `json:"type"`
	Name  string            `json:"name"`
	State opencodeToolState `json:"state"`
	Time  opencodePartTime  `json:"time"`
}

// opencodeToolState is the saved state of one tool part.
type opencodeToolState struct {
	Input opencodeToolInput `json:"input"`
}

// opencodeToolInput is the argument object of a shell tool part.
type opencodeToolInput struct {
	Command string `json:"command"`
}

// opencodePartTime is when a tool part was created, started running, and
// completed. A part that never ran leaves Ran and Completed zero.
type opencodePartTime struct {
	Created   int64 `json:"created"`
	Ran       int64 `json:"ran"`
	Completed int64 `json:"completed"`
}

// opencodeTime is one message's lifecycle. Streamed is when the model stopped
// streaming and Completed is when the message's tools and parts were done.
type opencodeTime struct {
	Created    int64 `json:"created"`
	FirstToken int64 `json:"firstToken"`
	Streamed   int64 `json:"streamed"`
	Completed  int64 `json:"completed"`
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
func (a *opencodeAdapter) SessionUsage(dir, _ string) (map[string]Usage, string, error) {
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
	a.pending = &export
	return opencodeTotals(export), id, nil
}

// SessionCommands reads the newest OpenCode session for dir and returns its
// shell commands in order, each with the time its tool spent running. It reuses
// the export SessionUsage just read, so one turn runs `opencode session export`
// once. A session with no tool parts returns none. An empty session list
// returns no commands, not an error.
func (a *opencodeAdapter) SessionCommands(dir, _ string) ([]CommandRun, error) {
	if a.pending != nil {
		export := *a.pending
		a.pending = nil
		return opencodeCommands(export), nil
	}
	id, err := opencodeNewestSession(dir)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, nil
	}
	export, err := opencodeSessionExport(dir, id)
	if err != nil {
		return nil, err
	}
	return opencodeCommands(export), nil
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

// opencodeCommand builds one local read command in dir.
func opencodeCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "opencode", args...) //nolint:gosec // argv is built from constants and a session id
	cmd.Dir = dir
	return cmd
}

// opencodeSpend is what one assistant message spent: tokens, cost, and the
// model and tool time it recorded.
type opencodeSpend struct {
	model     string
	cost      *float64
	tokens    opencodeTokens
	modelMS   int64
	commandMS int64
}

// opencodeTotals sums assistant messages per model. A message with no recorded
// cost leaves its model's total unpriced, so the caller can estimate it.
func opencodeTotals(export opencodeExport) map[string]Usage {
	totals := make(map[string]Usage)
	priced := make(map[string]bool)
	for _, message := range export.Messages {
		spend := opencodeMessageSpend(message)
		if spend.cost == nil && !spend.tokens.hasTokens() &&
			spend.modelMS == 0 && spend.commandMS == 0 {
			continue
		}
		total := totals[spend.model]
		if _, seen := totals[spend.model]; !seen {
			priced[spend.model] = true
		}
		total.InputTokens += spend.tokens.Input + spend.tokens.Cache.Read + spend.tokens.Cache.Write
		total.OutputTokens += spend.tokens.Output + spend.tokens.Reasoning
		total.CacheReadTokens += spend.tokens.Cache.Read
		total.CacheWriteTokens += spend.tokens.Cache.Write
		total.ModelMS += spend.modelMS
		total.CommandMS += spend.commandMS
		if spend.cost != nil {
			total.CostUSD += *spend.cost
		} else {
			priced[spend.model] = false
		}
		total.HasCost = priced[spend.model]
		totals[spend.model] = total
	}
	return totals
}

// opencodeMessageSpend returns the parts of one message that can spend. Older
// exports nest the fields under info, newer ones do not.
func opencodeMessageSpend(message opencodeMessage) opencodeSpend {
	kind := message.Type
	if kind == "" {
		kind = message.Role
	}
	model := message.Model
	modelID := message.ModelID
	providerID := message.ProviderID
	cost := message.Cost
	tokens := message.Tokens
	parts := message.Content
	time := message.Time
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
		parts = info.Content
		time = info.Time
	}
	if kind != "assistant" {
		return opencodeSpend{}
	}
	if model.ID != "" {
		modelID = model.ID
	} else if model.ModelID != "" {
		modelID = model.ModelID
	}
	if model.ProviderID != "" {
		providerID = model.ProviderID
	}
	return opencodeSpend{
		model:     opencodeModelKey(providerID, modelID),
		cost:      cost,
		tokens:    tokens,
		modelMS:   opencodeModelMS(time),
		commandMS: opencodeCommandMS(parts),
	}
}

// opencodeModelMS is the time a message spent streaming. An older export with
// no streamed time falls back to its completed time, then its first token.
func opencodeModelMS(time opencodeTime) int64 {
	if time.Created <= 0 {
		return 0
	}
	end := time.Streamed
	if end <= 0 {
		end = time.Completed
	}
	if end <= 0 {
		end = time.FirstToken
	}
	return max(end-time.Created, 0)
}

// opencodeCommandMS sums the time a message's shell tools spent running.
func opencodeCommandMS(parts []opencodePart) int64 {
	var total int64
	for _, part := range parts {
		if !opencodeShellPart(part) {
			continue
		}
		total += opencodePartMS(part)
	}
	return total
}

// opencodeCommands returns every shell command in a session, in message order.
func opencodeCommands(export opencodeExport) []CommandRun {
	var commands []CommandRun
	for _, message := range export.Messages {
		for _, part := range opencodeMessageParts(message) {
			if !opencodeShellPart(part) {
				continue
			}
			command := strings.TrimSpace(part.State.Input.Command)
			if command == "" {
				continue
			}
			commands = append(commands, CommandRun{
				Command:    command,
				DurationMS: opencodePartMS(part),
			})
		}
	}
	return commands
}

// opencodeMessageParts returns a message's content, nested under info in an
// older export.
func opencodeMessageParts(message opencodeMessage) []opencodePart {
	if info := message.Info; info != nil && len(info.Content) > 0 {
		return info.Content
	}
	return message.Content
}

// opencodeShellPart reports whether a content part is a shell tool call.
func opencodeShellPart(part opencodePart) bool {
	return part.Type == "tool" && strings.EqualFold(part.Name, "shell")
}

// opencodePartMS is how long a tool part ran. A part that never reported a run
// start or completion has no measurable time.
func opencodePartMS(part opencodePart) int64 {
	if part.Time.Ran <= 0 || part.Time.Completed <= 0 {
		return 0
	}
	return max(part.Time.Completed-part.Time.Ran, 0)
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
