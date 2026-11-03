package orchestrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/frontmatter"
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

// loadReviewContext reads the configured review context files and joins them
// into one block. YAML front matter is dropped, so a skill file contributes its
// body rather than its metadata. A read error names the configured path.
func loadReviewContext(projectDir string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(paths))
	for _, raw := range paths {
		path, err := resolvePromptPath(projectDir, raw)
		if err != nil {
			return "", err
		}
		content, err := os.ReadFile(path) //nolint:gosec // the person names the context file
		if err != nil {
			return "", fmt.Errorf("read review context %q (%s): %w", raw, path, err)
		}
		if _, body, ok := frontmatter.Split(content); ok {
			content = body
		}
		text := strings.TrimSpace(string(content))
		if text == "" {
			continue
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n"), nil
}
