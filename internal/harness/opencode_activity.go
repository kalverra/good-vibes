package harness

import "encoding/json"

// Narrator decodes one OpenCode batch turn for a display.
func (*opencodeAdapter) Narrator(dir string) LineNarrator {
	return func(line []byte) ([]Note, bool) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, false
		}
		kind := stringAt(event, "type")
		part, _ := event["part"].(map[string]any)
		switch kind {
		case "text":
			text := noteText(stringAt(part, "text"), 200)
			if text == "" {
				return nil, true
			}
			return []Note{{Kind: NoteText, Text: text}}, true
		case "tool_use":
			return openCodeToolNote(dir, part), true
		case "error":
			text := noteText(stringAt(event, "message", "error"), 200)
			if text == "" {
				text = "the harness reported an error"
			}
			return []Note{{Kind: NoteError, Text: text}}, true
		case "step_finish":
			if usage := openCodeUsage(event, part); usage != nil {
				return []Note{{Usage: usage}}, true
			}
			return nil, true
		case "step_start", "reasoning", "snapshot":
			return nil, true
		default:
			// A new event type is quiet rather than noisy. The transcript
			// still has the raw line.
			return nil, true
		}
	}
}

// openCodeUsage reads the token and cost delta from a step-finish event.
func openCodeUsage(event, part map[string]any) *Usage {
	tokens := mapAt(part, "tokens")
	if tokens == nil {
		tokens = mapAt(event, "tokens")
	}
	cache := mapAt(tokens, "cache")
	usage := &Usage{
		InputTokens: intAt(tokens, "input", "input_tokens") +
			intAt(cache, "read") + intAt(cache, "write") +
			intAt(tokens, "cache_read") + intAt(tokens, "cache_write"),
		OutputTokens: intAt(tokens, "output", "output_tokens") +
			intAt(tokens, "reasoning", "thinking"),
		CacheReadTokens: intAt(cache, "read") + intAt(tokens, "cache_read"),
	}
	usage.CostUSD, usage.HasCost = floatAt(part, "cost")
	if !usage.HasCost {
		usage.CostUSD, usage.HasCost = floatAt(event, "cost")
	}
	if usage.InputTokens == 0 && usage.OutputTokens == 0 && !usage.HasCost {
		return nil
	}
	return usage
}

// openCodeToolNote renders one tool call.
func openCodeToolNote(dir string, part map[string]any) []Note {
	tool := stringAt(part, "tool")
	state, _ := part["state"].(map[string]any)
	input, _ := state["input"].(map[string]any)
	text := openCodeTool(dir, tool, input)
	if stringAt(state, "status") == "error" {
		detail := noteText(stringAt(state, "error", "output"), 160)
		return []Note{{Kind: NoteError, Text: withArg(tool+" failed:", detail)}}
	}
	if text == "" {
		return nil
	}
	return []Note{{Kind: NoteAction, Text: text}}
}

// openCodeTool names the useful part of a tool call.
func openCodeTool(dir, tool string, input map[string]any) string {
	switch tool {
	case "read":
		return withArg("read", shortPath(dir, stringAt(input, "path", "file_path")))
	case "write":
		return withArg("write", shortPath(dir, stringAt(input, "path", "file_path")))
	case "edit", "patch", "multiedit":
		return withArg("edit", shortPath(dir, stringAt(input, "path", "file_path")))
	case "shell", "bash":
		return withArg("$", stringAt(input, "command", "cmd"))
	case "grep":
		pattern := stringAt(input, "pattern", "query")
		path := shortPath(dir, stringAt(input, "path", "include"))
		if path != "" {
			return withArg("grep", pattern+" in "+path)
		}
		return withArg("grep", pattern)
	case "glob":
		return withArg("glob", stringAt(input, "pattern"))
	case "list", "ls":
		return withArg("list", shortPath(dir, stringAt(input, "path")))
	case "webfetch", "fetch":
		return withArg("fetch", stringAt(input, "url"))
	case "task", "agent":
		return withArg("agent", stringAt(input, "description", "prompt"))
	case "todowrite", "todoread":
		return "update the plan"
	default:
		return withArg(tool, stringAt(input, "description", "path", "command"))
	}
}
