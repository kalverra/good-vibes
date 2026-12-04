package docs_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestLintRulesAreUniqueAndDescribed(t *testing.T) {
	t.Parallel()
	seen := make(map[string]bool, len(docs.LintRules))
	for _, rule := range docs.LintRules {
		assert.NotEmpty(t, rule.Name)
		assert.NotEmpty(t, rule.Description, rule.Name)
		require.False(t, seen[rule.Name], "duplicate lint rule %q", rule.Name)
		seen[rule.Name] = true
	}
}

// TestLintRulesMatchSource keeps the registry and the code that reports
// findings in step. A fixed rule name in the package must be registered, and
// every registered fixed name must appear in the source.
func TestLintRulesMatchSource(t *testing.T) {
	t.Parallel()
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`add(?:At)?\(\s*"([a-z_-]+)"`),
		regexp.MustCompile(`budgetFindingf?\(\s*"([a-z_-]+)"`),
		regexp.MustCompile(`Rule:\s*"([a-z_-]+)"`),
	}
	inSource := make(map[string]bool)
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		//nolint:gosec // test reads the package's own source files
		content, err := os.ReadFile(
			filepath.Join(".", name),
		)
		require.NoError(t, err)
		for _, pattern := range patterns {
			for _, match := range pattern.FindAllStringSubmatch(string(content), -1) {
				inSource[match[1]] = true
			}
		}
	}
	registered := make(map[string]bool, len(docs.LintRules))
	for _, rule := range docs.LintRules {
		registered[rule.Name] = true
		if !strings.Contains(rule.Name, "<") {
			assert.True(t, inSource[rule.Name], "rule %q is registered but the source never reports it", rule.Name)
		}
	}
	for name := range inSource {
		if strings.HasSuffix(name, "-") {
			// A generated family such as names-<vocab> is registered once.
			continue
		}
		assert.True(t, registered[name], "rule %q is reported but not registered", name)
	}
}
