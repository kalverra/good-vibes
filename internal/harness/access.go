package harness

import (
	"os"
	"path/filepath"
	"strings"
)

// mainTree returns the main tree that owns dir when dir is a linked
// worktree, both as given and with symlinks resolved. It returns nil for a
// main tree, a bare repository, or anything it cannot read.
//
// It reads the worktree's .git file and its common dir instead of calling
// git, so an argv builder stays pure and a test needs no repository. The
// resolved form is included because macOS hides /tmp and /var behind
// /private, and a harness may see either spelling of the same folder.
func mainTree(dir string) []string {
	if dir == "" {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	// A missing .git and a .git directory both mean dir is not a linked
	// worktree. Only the file form names another git dir.
	content, err := os.ReadFile(filepath.Join(abs, ".git")) //nolint:gosec // the .git file in the requested dir
	if err != nil {
		return nil
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
	if !ok {
		return nil
	}
	gitDir = resolvePath(abs, strings.TrimSpace(gitDir))
	common, err := os.ReadFile(filepath.Join(gitDir, "commondir")) //nolint:gosec // git's own metadata file
	if err != nil {
		return nil
	}
	commonDir := resolvePath(gitDir, strings.TrimSpace(string(common)))
	if filepath.Base(commonDir) != ".git" {
		return nil
	}
	return pathForms(filepath.Dir(commonDir))
}

// pathForms returns dir as an absolute path and, when it differs, with
// symlinks resolved. macOS hides /tmp and /var behind /private, so a harness
// may see either spelling of the same folder and every rule needs both.
func pathForms(dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	paths := []string{abs}
	if realDir, err := filepath.EvalSymlinks(abs); err == nil && realDir != abs && realDir != "" {
		paths = append(paths, realDir)
	}
	return paths
}

// resolvePath makes path absolute against base when it is relative.
func resolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}
