package fix

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// IsDerived reports whether a repo-relative path is one whole file the docs
// index writes: the main map, any map under the docs root, any area map, or the
// configured nav file. It reads config alone and never scans, so it works on a
// tree whose files hold conflict markers.
func IsDerived(cfg config.DocsConfig, rel string) bool {
	rel = path.Clean(filepath.ToSlash(rel))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	if cfg.Nav != "" && rel == path.Clean(filepath.ToSlash(cfg.Nav)) {
		return true
	}
	root := cfg.Root
	if root == "" {
		root = "docs"
	}
	root = path.Clean(filepath.ToSlash(root))
	under, ok := strings.CutPrefix(rel, root+"/")
	if !ok {
		return false
	}
	if path.Base(under) == docs.IndexFile {
		return true
	}
	return strings.HasSuffix(under, ".txt") && path.Base(path.Dir(under)) == "areas"
}

// Derived rewrites every whole file the docs index owns: the main map, the type
// and area maps, the orphan cleanup, and the configured nav file. It scans the
// docs tree, so it works on a merge that conflicted only in those files. A
// project that keeps no index gains no file.
func Derived(ctx context.Context, dir string, cfg config.Config) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tree := docs.NewTree(dir, cfg.Docs)
	if !tree.KeepsIndex(cfg.Docs.Nav) {
		return nil, nil
	}
	return tree.WriteIndex(gitx.New(dir).ProjectName(), cfg.Docs.Nav)
}
