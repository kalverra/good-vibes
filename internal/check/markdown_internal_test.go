package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// writeExecutable writes a shell script and returns its path.
func writeExecutable(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	content := []byte("#!/bin/sh\n" + body + "\n")
	//nolint:gosec // test scripts must be executable
	require.NoError(t, os.WriteFile(path, content, 0o755))
	return path
}

func TestRunRumdlParsesDiagnostics(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := writeExecutable(t, dir, "rumdl", `
printf '%s' '[{"file":"changes/demo/design.md","line":94,"column":121,"rule":"MD013","message":"Line length 190 exceeds 120 characters","severity":"warning","fixable":false}]'
exit 1
`)

	findings, err := runRumdl(t.Context(), bin, dir, []string{"changes/demo/design.md"})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, filepath.Join(dir, "changes", "demo", "design.md"), findings[0].Path)
	assert.Equal(t, "markdown", findings[0].Rule)
	assert.Equal(t, Error, findings[0].Severity)
	assert.Equal(t, "line 94: MD013: Line length 190 exceeds 120 characters", findings[0].Message)
}

func TestRunRumdlReportsFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := writeExecutable(t, dir, "rumdl", `echo 'bad config' >&2; exit 2`)

	_, err := runRumdl(t.Context(), bin, dir, []string{"changes/demo/design.md"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bad config")
}

func TestMarkdownSkipsWithoutConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	findings, err := Markdown(t.Context(), dir, []string{filepath.Join(dir, "changes", "demo", "design.md")})
	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestMarkdownSkipsWithoutRumdl(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "rumdl.toml"), []byte("[MD013]\nline-length = 120\n")))
	t.Setenv("PATH", t.TempDir())

	findings, err := Markdown(t.Context(), dir, []string{filepath.Join(dir, "changes", "demo", "design.md")})
	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestMarkdownLintsWithRumdl(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "rumdl.toml"), []byte("[MD013]\nline-length = 120\n")))
	bin := writeExecutable(t, dir, "rumdl", `
printf '%s' '[{"file":"changes/demo/design.md","line":3,"column":121,"rule":"MD013","message":"Line length 190 exceeds 120 characters","severity":"warning"}]'
exit 1
`)
	t.Setenv("PATH", filepath.Dir(bin))

	findings, err := Markdown(t.Context(), dir, []string{filepath.Join(dir, "changes", "demo", "design.md")})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, filepath.Join(dir, "changes", "demo", "design.md"), findings[0].Path)
	assert.Contains(t, findings[0].Message, "MD013")
}
