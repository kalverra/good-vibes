// Package fsx writes project files with the permissions repo files usually
// have. Gosec's default advice (0600 files, 0750 dirs) is stricter than files
// shared through git need to be.
package fsx

import (
	"os"
	"path/filepath"
)

const (
	fileMode = 0o644
	dirMode  = 0o755
)

// WriteFile writes a project file, creating parent folders as needed.
func WriteFile(path string, content []byte) error {
	if err := MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return os.WriteFile(path, content, fileMode)
}

// MkdirAll creates a project folder and its parents.
func MkdirAll(path string) error {
	return os.MkdirAll(path, dirMode)
}
