package harness

import (
	"encoding/json"
	"strings"
)

// Narrator decodes one Antigravity batch turn for a display. Text arrives in
// chunks, so the narrator accumulates it and emits one note per step.
func (agyAdapter) Narrator(dir string) LineNarrator {
	var pending strings.Builder
	step := -1
	emittedText := false
	emittedUsage := false

	flush := func() []Note {
		text := noteText(pending.String(), 200)
		pending.Reset()
		if text == "" {
			return nil
		}
		emittedText = true
		return []Note{{Kind: NoteText, Text: text}}
	}

	return func(line []byte) ([]Note, bool) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, false
		}
		switch stringAt(event, "event") {
		case "init":
			return nil, true
		case "step_update":
			update, _ := event["step_update"].(map[string]any)
			index := numberAt(update, "step_index")
			notes := make([]Note, 0, 2)
			if index != step {
				notes = append(notes, flush()...)
				step = index
			}
			switch stringAt(update, "step_type") {
			case "tool":
				if stringAt(update, "state") != "ACTIVE" {
					return notes, true
				}
				info, _ := update["tool_info"].(map[string]any)
				params, _ := info["parameters"].(map[string]any)
				if text := agyTool(dir, stringAt(update, "tool_name"), params); text != "" {
					notes = append(notes, Note{Kind: NoteAction, Text: text})
				}
			case "agent_response":
				pending.WriteString(stringAt(update, "text_delta", "text"))
				if stringAt(update, "state") == "DONE" {
					notes = append(notes, flush()...)
					if usage := agyUsage(update); usage != nil {
						emittedUsage = true
						notes = append(notes, Note{Usage: usage})
					}
				}
			}
			return notes, true
		case "result":
			notes := flush()
			result, _ := event["result"].(map[string]any)
			if !emittedText {
				if text := noteText(stringAt(result, "response"), 200); text != "" {
					notes = append(notes, Note{Kind: NoteText, Text: text})
				}
			}
			if !emittedUsage {
				if usage := agyUsage(result); usage != nil {
					notes = append(notes, Note{Usage: usage})
				}
			}
			return notes, true
		default:
			return nil, true
		}
	}
}

// agyUsage reads one step's token delta. Antigravity does not report a cost.
func agyUsage(object map[string]any) *Usage {
	usage := mapAt(object, "usage")
	if usage == nil {
		return nil
	}
	result := &Usage{
		InputTokens: intAt(usage, "input_tokens") +
			intAt(usage, "cache_read_tokens") + intAt(usage, "cache_creation_tokens"),
		OutputTokens:    intAt(usage, "output_tokens") + intAt(usage, "thinking_tokens"),
		CacheReadTokens: intAt(usage, "cache_read_tokens"),
	}
	if result.InputTokens == 0 && result.OutputTokens == 0 {
		return nil
	}
	return result
}

// agyTool names the useful part of an Antigravity tool call.
func agyTool(dir, name string, params map[string]any) string {
	switch name {
	case "read_file", "view_file":
		return withArg("read", shortPath(dir, stringAt(params, "Path", "AbsolutePath", "path")))
	case "write_to_file":
		return withArg("write", shortPath(dir, stringAt(params, "TargetFile", "Path", "path")))
	case "replace_file_content", "multi_replace_file_content":
		return withArg("edit", shortPath(dir, stringAt(params, "TargetFile", "Path", "path")))
	case "run_command":
		return withArg("$", stringAt(params, "CommandLine", "Command", "command"))
	case "grep_search":
		return withArg("grep", stringAt(params, "Query", "Pattern", "query"))
	case "find_by_name":
		return withArg("find", stringAt(params, "Pattern", "pattern"))
	case "list_dir":
		return withArg("list", shortPath(dir, stringAt(params, "DirectoryPath", "Path", "path")))
	case "search_web":
		return withArg("search", stringAt(params, "Query", "query"))
	case "read_url_content":
		return withArg("fetch", stringAt(params, "Url", "URL", "url"))
	case "invoke_subagent":
		return withArg("agent", stringAt(params, "Role", "Name", "name"))
	default:
		return withArg(name, stringAt(params, "Path", "CommandLine", "Query", "description"))
	}
}

// numberAt reads a JSON number as an int. A missing or non-numeric value is -1,
// which never matches a real step index.
func numberAt(object map[string]any, key string) int {
	if value, ok := object[key].(float64); ok {
		return int(value)
	}
	return -1
}
