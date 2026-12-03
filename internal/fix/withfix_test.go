package fix_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fix"
)

const (
	fixDocsRoot   = "docs"
	fixChangePath = "changes/fix-command"
)

// fixBuiltinPaths is every path the built-in check should cover.
var fixBuiltinPaths = []string{
	"docs/**",
	"changes/fix-command/**",
	"**/*.md",
	"rumdl.toml",
	"good-vibes.toml",
}

func TestWithFixAddsBuiltinToEmptyTurnGate(t *testing.T) {
	t.Parallel()
	got := fix.WithFix(
		config.VerifyConfig{AutoFix: true},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		false,
	)

	require.Len(t, got.Checks, 1, "an empty per-turn gate still gets the fix")
	check := got.Checks[0]
	assert.Equal(t, "gv-fix", check.Name)
	assert.True(t, check.Fix)
	assert.Equal(t, "good-vibes fix --fast --no-checks", check.Run)
	assert.ElementsMatch(t, fixBuiltinPaths, check.Paths)
}

func TestWithFixLeavesEmptyFinalGateEmpty(t *testing.T) {
	t.Parallel()
	got := fix.WithFix(
		config.VerifyConfig{AutoFix: true},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		true,
	)

	assert.Empty(t, got.Checks, "the wrapper never turns an off final gate on")
}

func TestWithFixUsesFullFormAtFinalGate(t *testing.T) {
	t.Parallel()
	got := fix.WithFix(
		config.VerifyConfig{
			AutoFix: true,
			Checks:  []config.CheckConfig{{Name: "test", Run: "go test ./..."}},
		},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		true,
	)

	require.Len(t, got.Checks, 2)
	assert.Equal(t, "gv-fix", got.Checks[0].Name)
	assert.Equal(t, "good-vibes fix --no-checks", got.Checks[0].Run,
		"the final gate regenerates regions before its readers")
	assert.Equal(t, "test", got.Checks[1].Name, "the project's checks keep their order")
}

func TestWithFixKeepsProjectOwnGVFix(t *testing.T) {
	t.Parallel()
	own := config.CheckConfig{Name: "gv-fix", Run: "make fix", Fix: true}
	got := fix.WithFix(
		config.VerifyConfig{AutoFix: true, Checks: []config.CheckConfig{own}},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		false,
	)

	require.Len(t, got.Checks, 1)
	assert.Equal(t, own, got.Checks[0], "a project check named gv-fix keeps its own")
}

func TestWithFixDoesNotSuppressOnFixName(t *testing.T) {
	t.Parallel()
	got := fix.WithFix(
		config.VerifyConfig{
			AutoFix: true,
			Checks:  []config.CheckConfig{{Name: "fix", Run: "eslint --fix"}},
		},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		false,
	)

	require.Len(t, got.Checks, 2)
	assert.Equal(t, "gv-fix", got.Checks[0].Name)
	assert.Equal(t, "fix", got.Checks[1].Name)
}

func TestWithFixHonorsAutoFixFalse(t *testing.T) {
	t.Parallel()
	project := config.CheckConfig{Name: "test", Run: "go test ./..."}
	got := fix.WithFix(
		config.VerifyConfig{AutoFix: false, Checks: []config.CheckConfig{project}},
		config.DocsConfig{Root: fixDocsRoot},
		fixChangePath,
		false,
	)

	require.Len(t, got.Checks, 1)
	assert.Equal(t, project, got.Checks[0])
}
