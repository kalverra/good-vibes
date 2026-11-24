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
	"github.com/kalverra/good-vibes/internal/gitx"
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
	assert.Empty(t, layout.Generated, "no file is generated")
	assert.NoFileExists(t, filepath.Join(layout.Dir, "generated.diff"))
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

// TestGeneratedPrecedence builds the fixture from the design's verification:
// every attribute source and every rule, with an explicit false beating the
// built-in list and renames judged by their new path.
func TestGeneratedPrecedence(t *testing.T) {
	t.Parallel()
	root := newRepo(t)
	write(t, filepath.Join(root, ".gitattributes"), strings.Join([]string{
		"gen/** linguist-generated",
		"go.sum linguist-generated=false",
		"vendor/keep.go -linguist-vendored",
		"",
	}, "\n"))
	write(t, filepath.Join(root, "go.sum"), "old\n")
	write(t, filepath.Join(root, "vendor", "keep.go"), "package vendor\n")
	write(t, filepath.Join(root, "gen", "leaving.txt"), "plain content\n")
	write(t, filepath.Join(root, "plain", "entering.txt"), "plain content\n")
	write(t, filepath.Join(root, "header", "deleted.py"), strings.Join([]string{
		"# Code generated by sqlc. DO NOT EDIT.",
		`print("alpha")`,
		`print("beta")`,
		`print("gamma")`,
		`print("delta")`,
		`print("epsilon")`,
		`print("zeta")`,
		`print("eta")`,
		`print("theta")`,
		"",
	}, "\n"))
	commitAll(t, root, "base")

	dir := filepath.Join(t.TempDir(), "worktree")
	worktree, err := gitx.New(root).EnsureWorktree(dir, "gv/generated", "")
	require.NoError(t, err)

	coreAttributes := filepath.Join(t.TempDir(), "attributes")
	write(t, coreAttributes, "coreattr.txt linguist-generated\n")
	gitRun(t, dir, "config", "core.attributesFile", coreAttributes)
	write(t, filepath.Join(root, ".git", "info", "attributes"), "infoattr.txt gitlab-generated\n")

	write(t, filepath.Join(dir, "go.sum"), "old\nnew\n")
	write(t, filepath.Join(dir, "vendor", "keep.go"), "package vendor\n\nconst Changed = true\n")
	write(t, filepath.Join(dir, "gen", "a.go"), "package gen\n")
	write(t, filepath.Join(dir, "coreattr.txt"), "package coreattr\n")
	write(t, filepath.Join(dir, "infoattr.txt"), "package infoattr\n")
	write(t, filepath.Join(dir, "project", "made.go"), "package project\n")
	write(t, filepath.Join(dir, "Cargo.lock"), "# lock\n")
	write(t, filepath.Join(dir, "node_modules", "pkg", "index.js"), "module.exports = 1;\n")
	write(t, filepath.Join(dir, "assets", "app.min.js"), "var a=1;\n")
	write(t, filepath.Join(dir, "header", "new.go"),
		"// Code generated by sqlc. DO NOT EDIT.\npackage header\n")
	write(t, filepath.Join(dir, "deep", "body.go"),
		"package deep\n\n// "+strings.Repeat("filler ", 200)+"\n// Code generated by fake. DO NOT EDIT.\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "header", "deleted.py")))
	gitRun(t, dir, "mv", "gen/leaving.txt", "plain/leaving.txt")
	gitRun(t, dir, "mv", "plain/entering.txt", "gen/entering.txt")
	gitRun(t, dir, "add", "-A")

	full := gitRaw(t, dir, "diff", "--cached", "--no-color")
	packet := diffpacket.Parse(full)
	require.Len(t, packet.Files, 14)
	attrs, err := worktree.Attributes(packet.Paths(), gitx.GeneratedAttributes)
	require.NoError(t, err)
	packet.Classify(diffpacket.Classifier{
		Attributes: attrs,
		Project:    []string{"project/**"},
		ReadFile: func(name string) ([]byte, error) {
			//nolint:gosec // the test reads the fixture it wrote
			return os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		},
	})

	reasons := make(map[string]diffpacket.Reason, len(packet.Files))
	for _, file := range packet.Files {
		reasons[file.Path] = file.Generated
	}
	assert.Equal(t, map[string]diffpacket.Reason{
		"gen/a.go":                  diffpacket.ReasonAttribute,
		"coreattr.txt":              diffpacket.ReasonAttribute,
		"infoattr.txt":              diffpacket.ReasonAttribute,
		"gen/entering.txt":          diffpacket.ReasonAttribute,
		"go.sum":                    "",
		"vendor/keep.go":            "",
		"project/made.go":           diffpacket.ReasonConfig,
		"Cargo.lock":                diffpacket.ReasonLockfile,
		"node_modules/pkg/index.js": diffpacket.ReasonVendored,
		"assets/app.min.js":         diffpacket.ReasonBuild,
		"header/new.go":             diffpacket.ReasonHeader,
		"header/deleted.py":         diffpacket.ReasonHeader,
		"deep/body.go":              "",
		"plain/leaving.txt":         "",
	}, reasons)

	lines := packet.Index()
	sourceLines, generatedLines := 0, 0
	generatedSeen := false
	for _, line := range lines {
		if strings.Contains(line, "generated: ") {
			generatedSeen = true
			generatedLines++
			continue
		}
		assert.False(t, generatedSeen, "source line after a generated one: %s", line)
		sourceLines++
	}
	assert.Equal(t, 4, sourceLines)
	assert.Equal(t, 10, generatedLines)
	assert.Contains(t, strings.Join(lines, "\n"), "generated: lockfile")
	assert.Contains(t, strings.Join(lines, "\n"), "generated: header")

	layout, err := packet.Write(t.TempDir())
	require.NoError(t, err)
	require.NotEmpty(t, layout.Generated)
	source, generated := read(t, layout.Source), read(t, layout.Generated)
	for _, file := range packet.Files {
		target := filepath.Join(layout.Files, filepath.FromSlash(file.Path)+".patch")
		if file.Generated == "" {
			assert.Contains(t, source, file.Patch, "source patch for %s", file.Path)
			assert.Equal(t, file.Patch, read(t, target), "patch file for %s", file.Path)
			continue
		}
		assert.Contains(t, generated, file.Patch, "generated patch for %s", file.Path)
		assert.NotContains(t, source, file.Patch, "generated patch stays out of source.diff: %s", file.Path)
		assert.NoFileExists(t, target, "a generated file gets no per-file patch")
	}
}

// TestClassifyFallsBackWithoutAttributeAnswers covers a failed check-attr: the
// caller passes a nil map, and the project, built-in, and header rules still
// sort files.
func TestClassifyFallsBackWithoutAttributeAnswers(t *testing.T) {
	t.Parallel()
	packet := diffpacket.Packet{Files: []diffpacket.File{
		{Path: "go.sum", Status: diffpacket.StatusModified},
		{Path: "project/made.go", Status: diffpacket.StatusAdded},
		{Path: "header/new.go", Status: diffpacket.StatusAdded},
		{Path: "header/at.go", Status: diffpacket.StatusAdded},
		{Path: "assets/app.min.js", Status: diffpacket.StatusAdded},
		{Path: "plain.go", Status: diffpacket.StatusAdded},
	}}
	packet.Classify(diffpacket.Classifier{
		Project: []string{"project/**"},
		ReadFile: func(name string) ([]byte, error) {
			switch name {
			case "header/new.go":
				return []byte("// Code generated by sqlc. DO NOT EDIT.\npackage x\n"), nil
			case "header/at.go":
				return []byte("# @generated\n"), nil
			default:
				return []byte("package x\n"), nil
			}
		},
	})

	got := make(map[string]diffpacket.Reason, len(packet.Files))
	for _, file := range packet.Files {
		got[file.Path] = file.Generated
	}
	assert.Equal(t, map[string]diffpacket.Reason{
		"go.sum":            diffpacket.ReasonLockfile,
		"project/made.go":   diffpacket.ReasonConfig,
		"header/new.go":     diffpacket.ReasonHeader,
		"header/at.go":      diffpacket.ReasonHeader,
		"assets/app.min.js": diffpacket.ReasonBuild,
		"plain.go":          "",
	}, got)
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
	assert.Empty(t, layout.Generated)
	assert.NoFileExists(t, filepath.Join(dir, "generated.diff"))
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

// TestIndexLineSpellsOutZeroCounts pins the sign of a zero count: an added file
// removed nothing (-0) and a deleted file added nothing (+0).
func TestIndexLineSpellsOutZeroCounts(t *testing.T) {
	t.Parallel()
	packet := diffpacket.Parse(strings.Join([]string{
		"diff --git a/new.go b/new.go",
		"new file mode 100644",
		"--- /dev/null",
		"+++ b/new.go",
		"@@ -0,0 +1,2 @@",
		"+one",
		"+two",
		"diff --git a/old.go b/old.go",
		"deleted file mode 100644",
		"--- a/old.go",
		"+++ /dev/null",
		"@@ -1,1 +0,0 @@",
		"-gone",
		"",
	}, "\n"))
	assert.Equal(t, []string{
		"A  +2  -0  new.go",
		"D  +0  -1  old.go",
	}, packet.Index())
}

// TestGeneratedHeaderNeedsALeadingMarker keeps prose that mentions a marker
// from hiding a file: a Markdown heading about @generated files is source, and
// so is a comment that only mentions the phrase.
func TestGeneratedHeaderNeedsALeadingMarker(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"docs/notes.md":    "# Handling @generated markers\n",
		"docs/bullets.md":  "* @generated files are skipped\n",
		"docs/marked.md":   "<!-- @generated -->\n# Title\n",
		"mention.go":       "// This tool skips files with @generated in the header.\npackage x\n",
		"mention_other.go": "// See: Code generated files end with DO NOT EDIT.\npackage x\n",
		"real.go":          "// Code generated by sqlc. DO NOT EDIT.\npackage x\n",
		"meta.py":          "# @generated SignedSource<<abc>>\n",
	}
	packet := diffpacket.Packet{}
	for name := range files {
		packet.Files = append(packet.Files, diffpacket.File{Path: name, Status: diffpacket.StatusAdded})
	}
	packet.Classify(diffpacket.Classifier{
		ReadFile: func(name string) ([]byte, error) { return []byte(files[name]), nil },
	})
	got := make(map[string]diffpacket.Reason, len(files))
	for _, file := range packet.Files {
		got[file.Path] = file.Generated
	}
	assert.Equal(t, map[string]diffpacket.Reason{
		"docs/notes.md":    "",
		"docs/bullets.md":  "",
		"docs/marked.md":   diffpacket.ReasonHeader,
		"mention.go":       "",
		"mention_other.go": "",
		"real.go":          diffpacket.ReasonHeader,
		"meta.py":          diffpacket.ReasonHeader,
	}, got)
}

// TestWriteReplacesAnOlderPacket checks a packet written again into the same
// folder, as a resumed review does, keeps nothing from the first write.
func TestWriteReplacesAnOlderPacket(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := diffpacket.Packet{Files: []diffpacket.File{
		{Path: "kept.go", Patch: "kept\n"},
		{Path: "gone.go", Patch: "gone\n"},
		{Path: "go.sum", Patch: "sum\n", Generated: diffpacket.ReasonLockfile},
	}}
	layout, err := first.Write(dir)
	require.NoError(t, err)
	require.FileExists(t, layout.Generated)

	second := diffpacket.Packet{Files: []diffpacket.File{{Path: "kept.go", Patch: "kept again\n"}}}
	layout, err = second.Write(dir)
	require.NoError(t, err)
	assert.Empty(t, layout.Generated)
	assert.NoFileExists(t, filepath.Join(dir, "generated.diff"))
	assert.NoFileExists(t, filepath.Join(layout.Files, "gone.go.patch"))
	assert.Equal(t, "kept again\n", read(t, filepath.Join(layout.Files, "kept.go.patch")))
}
