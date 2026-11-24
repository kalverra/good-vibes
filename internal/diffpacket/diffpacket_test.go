package diffpacket_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/diffpacket"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// TestPacketMatchesGit builds every patch shape in a real repo and checks the
// packet against the diff git produced.
func TestPacketMatchesGit(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, filepath.Join(dir, "keep", "modified.go"), "package keep\n\nconst A = 1\n")
	write(t, filepath.Join(dir, "deleted.txt"), "deleted\n")
	write(t, filepath.Join(dir, "old name.txt"), "renamed content\n")
	write(t, filepath.Join(dir, "pure.txt"), "pure rename\n")
	write(t, filepath.Join(dir, "mode.sh"), "#!/bin/sh\necho hi\n")
	write(t, filepath.Join(dir, "both.sh"), "#!/bin/sh\necho both\n")
	write(t, filepath.Join(dir, "nested", "deep", "file.txt"), "nested\n")
	write(t, filepath.Join(dir, "space name.txt"), "space\n")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "logo.bin"), []byte{0, 1, 2, 'b', 'i', 'n'}))
	commitAll(t, dir, "base")

	write(t, filepath.Join(dir, "keep", "modified.go"), "package keep\n\nconst A = 2\nconst B = 3\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "deleted.txt")))
	gitRun(t, dir, "mv", "old name.txt", "renamed name.txt")
	write(t, filepath.Join(dir, "renamed name.txt"), "renamed content\nplus a line\n")
	gitRun(t, dir, "mv", "pure.txt", "pure renamed.txt")
	makeExecutable(t, filepath.Join(dir, "mode.sh"))
	write(t, filepath.Join(dir, "both.sh"), "#!/bin/sh\necho changed\n")
	makeExecutable(t, filepath.Join(dir, "both.sh"))
	write(t, filepath.Join(dir, "nested", "deep", "file.txt"), "nested changed\n")
	write(t, filepath.Join(dir, "space name.txt"), "space changed\nmore\n")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "logo.bin"), []byte{0, 1, 9, 'b', 'i', 'n'}))
	write(t, filepath.Join(dir, "pkg", "new file.txt"), "new\n")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "assets", "new logo.bin"), []byte{0, 0xff}))
	gitRun(t, dir, "add", "-A")

	full := gitRaw(t, dir, "diff", "--cached", "--no-color")
	packet := diffpacket.Parse(full)
	require.Len(t, packet.Files, 11)

	byPath := make(map[string]diffpacket.File, len(packet.Files))
	var joined strings.Builder
	for _, file := range packet.Files {
		byPath[file.Path] = file
		joined.WriteString(file.Patch)
	}
	assert.Equal(t, full, joined.String(), "joining the patches rebuilds the diff")

	for _, file := range packet.Files {
		pathArgs := []string{"diff", "--cached", "--no-color", "--"}
		if file.OldPath != "" {
			pathArgs = append(pathArgs, file.OldPath)
		}
		pathArgs = append(pathArgs, file.Path)
		assert.Equal(t, gitRaw(t, dir, pathArgs...), file.Patch, "whole patch for %s", file.Path)
	}

	modified := byPath["keep/modified.go"]
	assert.Equal(t, diffpacket.StatusModified, modified.Status)
	assert.Equal(t, 2, modified.Added)
	assert.Equal(t, 1, modified.Removed)

	deleted := byPath["deleted.txt"]
	assert.Equal(t, diffpacket.StatusDeleted, deleted.Status)
	assert.Equal(t, 0, deleted.Added)
	assert.Equal(t, 1, deleted.Removed)

	renamed := byPath["renamed name.txt"]
	assert.Equal(t, diffpacket.StatusRenamed, renamed.Status)
	assert.Equal(t, "old name.txt", renamed.OldPath)
	assert.Equal(t, 1, renamed.Added)

	pure := byPath["pure renamed.txt"]
	assert.Equal(t, diffpacket.StatusRenamed, pure.Status)
	assert.Equal(t, "pure.txt", pure.OldPath)
	assert.Zero(t, pure.Added)
	assert.Zero(t, pure.Removed)

	mode := byPath["mode.sh"]
	assert.Equal(t, diffpacket.StatusMode, mode.Status)
	assert.Zero(t, mode.Added)
	assert.Zero(t, mode.Removed)

	both := byPath["both.sh"]
	assert.Equal(t, diffpacket.StatusModified, both.Status, "a mode change with content stays modified")
	assert.Equal(t, 1, both.Added)
	assert.Equal(t, 1, both.Removed)

	assert.Equal(t, diffpacket.StatusModified, byPath["nested/deep/file.txt"].Status)
	assert.Equal(t, diffpacket.StatusModified, byPath["space name.txt"].Status)
	assert.Equal(t, diffpacket.StatusBinary, byPath["logo.bin"].Status)
	assert.Equal(t, diffpacket.StatusAdded, byPath["pkg/new file.txt"].Status)
	assert.Equal(t, diffpacket.StatusAdded, byPath["assets/new logo.bin"].Status)

	paths := packet.Paths()
	assert.Contains(t, paths, "old name.txt")
	assert.Contains(t, paths, "renamed name.txt")
	assert.Contains(t, paths, "pure.txt")
	assert.Contains(t, paths, "pure renamed.txt")
	assert.Contains(t, paths, "nested/deep/file.txt")
	assert.Contains(t, paths, "space name.txt")

	assertLineCountsMatchNumstat(t, dir, packet)

	layout, err := packet.Write(t.TempDir())
	require.NoError(t, err)
	assert.Equal(t, linesFile(packet.Index()), read(t, layout.Index))
	assert.Equal(t, full, read(t, layout.Source))
	assert.Len(t, packet.Index(), len(packet.Files))
	index := read(t, layout.Index)
	assert.Contains(t, index, "old name.txt -> renamed name.txt")
	assert.Contains(t, index, "bin", "a binary file shows bin instead of line counts")
	for _, file := range packet.Files {
		assert.Equal(t, file.Patch,
			read(t, filepath.Join(layout.Files, filepath.FromSlash(file.Path)+".patch")),
			"patch file for %s", file.Path)
	}
}

// TestWriteRefusesUnsafePaths checks a hostile path cannot escape the packet
// and that a refused packet writes nothing at all.
func TestWriteRefusesUnsafePaths(t *testing.T) {
	t.Parallel()
	for _, unsafe := range []string{"../escape.txt", "/abs/escape.txt", "a/../../escape.txt", ""} {
		t.Run(unsafe, func(t *testing.T) {
			t.Parallel()
			packet := diffpacket.Packet{Files: []diffpacket.File{{Path: unsafe, Patch: "patch\n"}}}
			dir := t.TempDir()
			_, err := packet.Write(dir)
			require.Error(t, err)
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr)
			assert.Empty(t, entries, "an unsafe packet writes nothing")
		})
	}
}

// TestEmptyPacket covers an empty diff: no files, no index lines, and a packet
// folder with an empty index and source diff.
func TestEmptyPacket(t *testing.T) {
	t.Parallel()
	packet := diffpacket.Parse("")
	assert.Empty(t, packet.Files)
	assert.Empty(t, packet.Paths())
	assert.Empty(t, packet.Index())

	dir := t.TempDir()
	layout, err := packet.Write(dir)
	require.NoError(t, err)
	assert.Empty(t, read(t, layout.Index))
	assert.Empty(t, read(t, layout.Source))
	assert.DirExists(t, layout.Files)
}

// assertLineCountsMatchNumstat zips the packets with git's numstat, which
// lists files in the same order.
func assertLineCountsMatchNumstat(t *testing.T, dir string, packet diffpacket.Packet) {
	t.Helper()
	out := gitRaw(t, dir, "diff", "--cached", "--numstat", "--no-color")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	require.Len(t, lines, len(packet.Files))
	for i, file := range packet.Files {
		fields := strings.SplitN(lines[i], "\t", 3)
		require.Len(t, fields, 3, "numstat line %q", lines[i])
		if fields[0] == "-" {
			assert.Zero(t, file.Added, "binary file %s", file.Path)
			assert.Zero(t, file.Removed, "binary file %s", file.Path)
			continue
		}
		added, err := strconv.Atoi(fields[0])
		require.NoError(t, err)
		removed, err := strconv.Atoi(fields[1])
		require.NoError(t, err)
		assert.Equal(t, added, file.Added, "added lines in %s", file.Path)
		assert.Equal(t, removed, file.Removed, "removed lines in %s", file.Path)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	_, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "config", "user.email", "test@example.com")
	gitRun(t, dir, "config", "user.name", "Test")
	gitRun(t, dir, "config", "commit.gpgsign", "false")
	gitRun(t, dir, "config", "diff.mnemonicPrefix", "false")
	gitRun(t, dir, "config", "diff.noprefix", "false")
	gitRun(t, dir, "config", "diff.renames", "true")
	return dir
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", message)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(path, []byte(content)))
}

// makeExecutable sets the bit the mode-only patch needs.
func makeExecutable(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0o755)) //nolint:gosec // the fixture needs an executable file
}

// read returns a packet file. The path comes from the test's own temp folder.
func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test helper reads files it wrote
	require.NoError(t, err)
	return string(content)
}

func linesFile(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	_ = gitRaw(t, dir, args...)
}

func gitRaw(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper runs git with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), "git %s: %s", strings.Join(args, " "), stderr.String())
	return stdout.String()
}
