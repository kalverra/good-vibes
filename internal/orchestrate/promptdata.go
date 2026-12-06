package orchestrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolvePromptPath turns a configured prompt path into a file path. A leading
// "~/" means the user's home directory; any other relative path resolves from
// the project root.
func resolvePromptPath(projectDir, raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", errors.New("prompt path is empty")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home directory for %q: %w", raw, err)
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	return filepath.Join(projectDir, path), nil
}
