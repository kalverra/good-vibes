package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// genericAdapter runs a command template from config. It is the escape hatch
// for a harness this release does not know.
type genericAdapter struct {
	command []string
}

// Name returns the configured harness name.
func (genericAdapter) Name() string {
	return "generic"
}

// Run expands the argv template and runs it. The template owns its own mode
// and permission handling; good-vibes only supplies the values.
func (a genericAdapter) Run(ctx context.Context, req Request) (Result, error) {
	args, err := expandTemplate(a.command, req)
	if err != nil {
		return Result{}, err
	}
	return run(ctx, invocation{bin: args[0], args: args[1:], capture: req.Mode == Batch}, req)
}

// expandTemplate fills the placeholders in a configured argv template. Unknown
// placeholders are errors so a typo fails before a process starts.
func expandTemplate(template []string, req Request) ([]string, error) {
	if len(template) == 0 {
		return nil, errors.New("generic harness needs harness.generic.command; set an argv template")
	}
	prompt := req.Prompt
	if req.System != "" && req.Session == "" {
		// A generic harness has no system-prompt field, so a fresh conversation
		// reads the system text as the first part of its prompt.
		prompt = req.System + "\n\n" + prompt
	}
	values := map[string]string{
		"prompt":      prompt,
		"dir":         req.Dir,
		"model":       req.Model,
		"effort":      req.Effort,
		"session":     req.Session,
		"permissions": req.Permissions.String(),
		"mode":        req.Mode.String(),
	}
	hasPrompt := false
	args := make([]string, 0, len(template))
	for _, part := range template {
		expanded, err := expandArg(part, values)
		if err != nil {
			return nil, err
		}
		if strings.Contains(part, "{prompt}") {
			hasPrompt = true
		}
		args = append(args, expanded)
	}
	if !hasPrompt {
		return nil, errors.New("harness.generic.command must contain {prompt}")
	}
	if args[0] == "" {
		return nil, errors.New("harness.generic.command must start with the program to run")
	}
	return args, nil
}

// expandArg replaces {name} placeholders in one argv element.
func expandArg(part string, values map[string]string) (string, error) {
	var out strings.Builder
	rest := part
	for {
		open := strings.Index(rest, "{")
		if open < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:open])
		end := strings.Index(rest[open:], "}")
		if end < 0 {
			out.WriteString(rest[open:])
			break
		}
		name := rest[open+1 : open+end]
		value, ok := values[name]
		if !ok {
			return "", fmt.Errorf("harness.generic.command has unknown placeholder {%s}", name)
		}
		out.WriteString(value)
		rest = rest[open+end+1:]
	}
	return out.String(), nil
}
