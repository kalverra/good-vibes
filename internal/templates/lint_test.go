package templates_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// TestTemplatesPassMarkdownLint renders every Markdown template with realistic
// data and lints the result with the repo config. A template that stops passing
// fails here instead of in a scaffolded project.
func TestTemplatesPassMarkdownLint(t *testing.T) {
	t.Parallel()
	rumdl, err := exec.LookPath("rumdl")
	if err != nil {
		t.Skip("rumdl is not on PATH; CI always has it")
	}
	root := moduleRoot(t)
	dir := t.TempDir()
	data := templates.Data{
		Slug:  "rate-limit-api",
		Title: "Rate limit the API",
		ID:    "rate-limit-api",
		Type:  "concept",
		Date:  "2026-10-28",
	}
	for _, name := range templates.Names() {
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		content, err := templates.Render(name, data)
		require.NoError(t, err)
		require.NoError(t, fsx.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), content))
	}

	//nolint:gosec // rumdl is resolved from PATH, not user input
	cmd := exec.CommandContext(t.Context(), rumdl, "check", "--config", filepath.Join(root, "rumdl.toml"), ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	assert.NoError(t, err, string(out))
}

// TestEmbeddedRumdlConfigMatchesRoot keeps the config handed to new projects in
// step with the one this repo lints with.
func TestEmbeddedRumdlConfigMatchesRoot(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	want, err := os.ReadFile(filepath.Join(root, "rumdl.toml")) //nolint:gosec // fixed repo path
	require.NoError(t, err)
	got, err := templates.Render(templates.TemplateRumdl, templates.Data{})
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// TestRootAgentsBlockMatchesTemplate keeps the good-vibes block in the repo's
// own AGENTS.md in step with the template shipped to other projects.
func TestRootAgentsBlockMatchesTemplate(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	content, err := os.ReadFile(filepath.Join(root, "AGENTS.md")) //nolint:gosec // fixed repo path
	require.NoError(t, err)

	got, err := templates.Render(templates.TemplateAgents, templates.Data{})
	require.NoError(t, err)

	const (
		begin  = "<!-- good-vibes:begin -->"
		end    = "<!-- good-vibes:end -->"
		notice = "<!-- Managed by `good-vibes init`. Edits inside this block are overwritten. -->"
	)
	wantBlock := begin + "\n" + notice + "\n\n" + strings.TrimSpace(string(got)) + "\n" + end
	assert.Contains(t, string(content), wantBlock)
}

// moduleRoot walks up from the test's working directory to the module root.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "go.mod not found above %s", dir)
		dir = parent
	}
}
