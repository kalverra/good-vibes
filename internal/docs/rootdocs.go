package docs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/review"
)

var standardRootMetaFiles = map[string]bool{
	"agents.md":                            true,
	"claude.md":                            true,
	"contributing.md":                      true,
	"changelog.md":                         true,
	"code_of_conduct.md":                   true,
	"security.md":                          true,
	"license.md":                           true,
	strings.ToLower(review.ReviewFileName): true,
}

// lintRootDocs reports top-level Markdown files outside the docs root that are
// neither configured high-level docs, standard repository meta-files, nor
// matched by docs.lint.root_doc_ignore.
func (s Scan) lintRootDocs(cfg config.DocsConfig) []Finding {
	severity := lintSeverity(cfg.Lint.RootDocs)
	if severity == SeverityOff || s.ProjectDir == "" {
		return nil
	}
	entries, err := os.ReadDir(s.ProjectDir)
	if err != nil {
		return nil
	}
	highLevel := highLevelPaths(cfg)
	docsRoot := cfg.RootDir()
	var findings []Finding
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		if highLevel[name] || standardRootMetaFiles[strings.ToLower(name)] {
			continue
		}
		if excludedPath(name, cfg.Lint.RootDocIgnore) {
			continue
		}
		findings = append(findings, Finding{
			Path:     filepath.Join(s.ProjectDir, name),
			Rel:      name,
			Rule:     "root-doc",
			Severity: severity,
			Message: fmt.Sprintf(
				"top-level doc %s sits outside %s; move it under %s, register it under [docs.high_level], or add it to docs.lint.root_doc_ignore",
				name,
				docsRoot,
				docsRoot,
			),
		})
	}
	return findings
}
