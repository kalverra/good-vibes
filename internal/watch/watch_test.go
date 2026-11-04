package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

var testNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func TestLoadTailReadsNewestLog(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	older := filepath.Join(dir, "worker-p1-t1-r1.log")
	newer := filepath.Join(dir, "worker-p1-t1-r2.log")
	require.NoError(t, fsx.WriteFile(older, []byte("old\n")))
	require.NoError(t, fsx.WriteFile(newer, []byte("first\nsecond\nthird\n")))
	require.NoError(t, os.Chtimes(older, testNow, testNow))
	require.NoError(t, os.Chtimes(newer, testNow.Add(time.Minute), testNow.Add(time.Minute)))

	tail := LoadTail(dir, 2)
	assert.Equal(t, "worker-p1-t1-r2.log", tail.Name)
	assert.Equal(t, []string{"second", "third"}, tail.Lines)
}

func TestLoadTailEmptyAndUnreadable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	tail := LoadTail(dir, 5)
	assert.Empty(t, tail.Name)
	assert.Empty(t, tail.Lines)

	require.NoError(t, os.Mkdir(filepath.Join(dir, "not-a-log.log"), 0o750))
	tail = LoadTail(dir, 5)
	assert.Empty(t, tail.Lines, "an unreadable log is empty")
}

func TestLoadTailEmptyFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "run.log"), []byte("\n")))

	tail := LoadTail(dir, 5)
	assert.Equal(t, "run.log", tail.Name)
	assert.Empty(t, tail.Lines)
}

func TestLoadTailDefaultLimit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, strings.Repeat("x", i))
	}
	content := strings.Join(lines, "\n") + "\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "worker.log"), []byte(content)))

	tail := LoadTail(dir, 0)
	require.Len(t, tail.Lines, defaultTail)
	assert.Equal(t, strings.Repeat("x", 9), tail.Lines[0])
	assert.Equal(t, strings.Repeat("x", 20), tail.Lines[len(tail.Lines)-1])
}
