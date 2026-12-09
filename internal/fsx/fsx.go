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
	return os.WriteFile(path, content, fileMode) //nolint:gosec // project files are 0644 by design
}

// WriteFileAtomic writes a file through a temporary sibling and a rename, so a
// reader never sees a partial file and a crash leaves the old content.
func WriteFileAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := MkdirAll(dir); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := temp.Write(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, fileMode); err != nil { //nolint:gosec // project files are 0644 by design
		return err
	}
	return os.Rename(name, path)
}

// MkdirAll creates a project folder and its parents.
func MkdirAll(path string) error {
	return os.MkdirAll(path, dirMode) //nolint:gosec // project dirs are 0755 by design
}
