//go:build e2e

package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

// TestImplementSpawnsRealHarness builds the CLI and runs it as a subprocess.
// The in-process tests inject a fake adapter, so this is the only test that
// covers config loading, the command line, and exec.
func TestImplementSpawnsRealHarness(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	bin := filepath.Join(t.TempDir(), "good-vibes")

	build := exec.CommandContext( //nolint:gosec // test builds the project binary
		t.Context(), "go", "build", "-o", bin, "./cmd/good-vibes",
	)
	build.Dir = root
	buildOutput, err := build.CombinedOutput()
	require.NoError(t, err, string(buildOutput))

	project := t.TempDir()
	fixture := filepath.Join(project, "changes", "e2e-smoke")
	require.NoError(t, os.MkdirAll(fixture, 0o750))
	for _, name := range []string{"proposal.md", "design.md"} {
		//nolint:gosec // fixture files in the test package
		body, err := os.ReadFile(filepath.Join("change", name))
		require.NoError(t, err)
		//nolint:gosec // fixture names are constants
		err = os.WriteFile(filepath.Join(fixture, name), body, 0o600)
		require.NoError(t, err)
	}
	// The generic harness is a real subprocess. echo prints the prompt it
	// receives, so the test can see the prompt crossed the exec boundary.
	config := `[change]
dir = "changes"

[harness.generic]
command = ["/bin/echo", "{prompt}"]
`
	require.NoError(t, os.WriteFile(filepath.Join(project, "good-vibes.toml"), []byte(config), 0o600))

	//nolint:gosec // test runs the project binary
	run := exec.CommandContext(t.Context(), bin, "implement", "e2e-smoke", "--harness", "generic")
	run.Dir = project
	run.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
	}
	output, err := run.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Contains(t, string(output), "implementing e2e-smoke: Phase 1")
	assert.Contains(t, string(output), "# Implement phase 1 of the change")
	assert.Contains(t, string(output), "Create `tmp/e2e/hello.txt`")

	proposal, err := change.LoadProposal(filepath.Join(fixture, "proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusImplementing, proposal.Meta.Status)
}
