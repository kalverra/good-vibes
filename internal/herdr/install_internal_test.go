package herdr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallWritesMainLast(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "mods", ModName)
	var wrote []string
	recordWrite := func(name string, data []byte) error {
		wrote = append(wrote, filepath.Base(name))
		return os.WriteFile(name, data, 0o600)
	}

	require.NoError(t, installInto(dir, "0.1.0", false, recordWrite))

	assert.Equal(
		t,
		[]string{
			"actions.js", "document.js", "feed.js", "icon.svg", "mermaid.js",
			"mod.json", "panel.js", "spaces.js", mainFile, recordFile,
		},
		wrote,
	)
	record, ok, err := readRecord(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "0.1.0", record.Version)
	assert.Len(t, record.Files, 9)
}

func TestPinConstUsesAbsolutePath(t *testing.T) {
	t.Parallel()
	feed := []byte("a\n" + binaryLine + "\nb\n")
	pinned := string(pinConst(feed, binaryLine, "/opt/bin/good-vibes"))
	assert.Contains(t, pinned, `const BINARY = "/opt/bin/good-vibes";`)
	assert.NotContains(t, pinned, binaryLine)
	assert.Equal(t, string(feed), string(pinConst(feed, binaryLine, "")))
}

func TestPinConstQuotesValue(t *testing.T) {
	t.Parallel()
	source := []byte("before\n" + mmdcPathLine + "\nafter\n")
	value := `/opt/my "tools"$/bin`
	pinned := string(pinConst(source, mmdcPathLine, value))
	assert.Contains(t, pinned, `const MMDC_PATH = "/opt/my \"tools\"$/bin";`)
	assert.NotContains(t, pinned, mmdcPathLine)
	assert.Contains(t, pinned, "\nafter\n")
}

func TestEmbeddedFilesKeepDefaultsWithoutRenderer(t *testing.T) {
	// No t.Parallel: this test sets PATH.
	t.Setenv("PATH", t.TempDir())
	files, err := embeddedFiles()
	require.NoError(t, err)
	assert.Contains(t, string(files["mermaid.js"]), mmdcLine)
	assert.Contains(t, string(files["mermaid.js"]), mmdcPathLine)
}

func TestEmbeddedFilesPinRenderer(t *testing.T) {
	// No t.Parallel: this test sets PATH.
	bin := t.TempDir()
	renderer := filepath.Join(bin, "mmdc")
	//nolint:gosec // a renderer fixture must be executable
	require.NoError(t, os.WriteFile(renderer, []byte("#!/bin/sh\n"), 0o750))
	toolPath := bin + string(os.PathListSeparator) + "/usr/bin:/bin"
	t.Setenv("PATH", toolPath)

	files, err := embeddedFiles()
	require.NoError(t, err)
	text := string(files["mermaid.js"])
	assert.Contains(t, text, `const MMDC = `+quotedJSON(t, renderer)+`;`)
	assert.Contains(t, text, `const MMDC_PATH = `+quotedJSON(t, toolPath)+`;`)
}

// quotedJSON is how setup writes a value into a marked constant line.
func quotedJSON(t *testing.T, value string) string {
	t.Helper()
	quoted, err := json.Marshal(value)
	require.NoError(t, err)
	return string(quoted)
}

func TestEmbeddedMermaidHasPinLines(t *testing.T) {
	t.Parallel()
	data, err := modContent.ReadFile("mod/mermaid.js")
	require.NoError(t, err)
	assert.Contains(t, string(data), mmdcLine)
	assert.Contains(t, string(data), mmdcPathLine)
}

func TestEmbeddedFeedHasPinLine(t *testing.T) {
	t.Parallel()
	data, err := modContent.ReadFile("mod/feed.js")
	require.NoError(t, err)
	assert.Contains(t, string(data), binaryLine)
}
