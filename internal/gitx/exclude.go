package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EnsureExcluded adds each repo-root-relative path to the repository's
// info/exclude file when git neither ignores nor tracks it. It returns the
// entries it added, so a caller can report them. A repeat call adds nothing.
// Entries keep the form the caller gives, so a rule such as "/.good-vibes/"
// stays anchored to the repo root.
func (r *Repo) EnsureExcluded(paths ...string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	root, err := r.Root()
	if err != nil {
		return nil, err
	}
	common, err := r.CommonDir()
	if err != nil {
		return nil, err
	}
	// git resolves a pathspec against the current directory, while these paths
	// are repo-root-relative, so ask from the root.
	atRoot := New(root)
	var wanted []string
	for _, path := range paths {
		// check-ignore rejects a leading slash. The trailing slash stays: it
		// lets a directory rule match before the folder exists.
		probe := strings.TrimPrefix(path, "/")
		if probe == "" {
			continue
		}
		ignored, err := atRoot.ignored(probe)
		if err != nil {
			return nil, err
		}
		if ignored {
			continue
		}
		tracked, err := atRoot.tracked(probe)
		if err != nil {
			return nil, err
		}
		if tracked {
			continue
		}
		wanted = append(wanted, path)
	}
	if len(wanted) == 0 {
		return nil, nil
	}

	exclude := filepath.Join(common, "info", "exclude")
	content, err := os.ReadFile(exclude) //nolint:gosec // path inside the repo's common git dir
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", exclude, err)
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		content = append(content, '\n')
	}
	for _, entry := range wanted {
		content = append(content, entry...)
		content = append(content, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o750); err != nil {
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(exclude), err)
	}
	if err := os.WriteFile(
		exclude,
		content,
		0o600,
	); err != nil { //nolint:gosec // path is inside the repo's common git dir
		return nil, fmt.Errorf("write %s: %w", exclude, err)
	}
	return wanted, nil
}

// ignored reports whether git's ignore rules hide path. It runs from the repo
// root and path has no leading slash, as check-ignore needs.
func (r *Repo) ignored(path string) (bool, error) {
	_, ok, err := r.runOptional("check-ignore", "-q", "--", path)
	if err != nil {
		return false, err
	}
	return ok, nil
}

// tracked reports whether the index holds path or a file under it.
func (r *Repo) tracked(path string) (bool, error) {
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "ls-files", "--", path)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "", nil
}
