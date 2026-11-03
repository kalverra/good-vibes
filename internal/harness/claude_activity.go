package harness

import "encoding/json"

// Narrator decodes one Claude Code batch turn for a display.
func (claudeAdapter) Narrator(dir string) LineNarrator {
	reportedCost := 0.0
	return func(line []byte) ([]Note, bool) {
		var event struct {
			Type         string   `json:"type"`
			TotalCostUSD *float64 `json:"total_cost_usd"`
			Message      struct {
				Content []struct {
					Type  string         `json:"type"`
					Text  string         `json:"text"`
					Name  string         `json:"name"`
					Input map[string]any `json:"input"`
				} `json:"content"`
				Usage struct {
					InputTokens              int `json:"input_tokens"`
					OutputTokens             int `json:"output_tokens"`
					CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, false
		}
		if event.Type == "result" {
			// The result carries the turn's total cost. Tokens were already
			// reported per assistant message, so only the cost delta is new.
			if event.TotalCostUSD == nil {
				return nil, true
			}
			delta := *event.TotalCostUSD - reportedCost
			if delta <= 0 {
				return nil, true
			}
			reportedCost = *event.TotalCostUSD
			return []Note{{Usage: &Usage{CostUSD: delta, HasCost: true}}}, true
		}
		if event.Type != "assistant" {
			// system, user, and stream bookkeeping carry no activity a person
			// needs while the turn runs.
			return nil, true
		}
		notes := make([]Note, 0, len(event.Message.Content)+1)
		for _, block := range event.Message.Content {
			switch block.Type {
			case "text":
				if text := noteText(block.Text, 200); text != "" {
					notes = append(notes, Note{Kind: NoteText, Text: text})
				}
			case "tool_use":
				if text := claudeTool(dir, block.Name, block.Input); text != "" {
					notes = append(notes, Note{Kind: NoteAction, Text: text})
				}
			}
		}
		usage := &Usage{
			InputTokens: event.Message.Usage.InputTokens +
				event.Message.Usage.CacheCreationInputTokens +
				event.Message.Usage.CacheReadInputTokens,
			OutputTokens:    event.Message.Usage.OutputTokens,
			CacheReadTokens: event.Message.Usage.CacheReadInputTokens,
		}
		if usage.InputTokens > 0 || usage.OutputTokens > 0 {
			notes = append(notes, Note{Usage: usage})
		}
		return notes, true
	}
}

// claudeTool names the useful part of a Claude Code tool call.
func claudeTool(dir, name string, input map[string]any) string {
	switch name {
	case "Read", "NotebookRead":
		return withArg("read", shortPath(dir, stringAt(input, "file_path", "notebook_path")))
	case "Write":
		return withArg("write", shortPath(dir, stringAt(input, "file_path", "notebook_path")))
	case "Edit", "MultiEdit", "NotebookEdit":
		return withArg("edit", shortPath(dir, stringAt(input, "file_path", "notebook_path")))
	case "Bash":
		return withArg("$", stringAt(input, "command"))
	case "Grep":
		pattern := stringAt(input, "pattern", "query")
		path := shortPath(dir, stringAt(input, "path"))
		if path != "" {
			return withArg("grep", pattern+" in "+path)
		}
		return withArg("grep", pattern)
	case "Glob":
		return withArg("glob", stringAt(input, "pattern"))
	case "WebFetch":
		return withArg("fetch", stringAt(input, "url"))
	case "Task":
		return withArg("agent", stringAt(input, "description", "subagent_type"))
	case "TodoWrite":
		return "update the plan"
	default:
		return withArg(name, stringAt(input, "description", "file_path", "command"))
	}
}
