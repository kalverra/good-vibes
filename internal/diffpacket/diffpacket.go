// Package diffpacket turns one git diff into a folder a reviewer can read: an
// index of every changed file, one whole patch per file, and the patches
// joined together.
package diffpacket

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// Status is the kind of change one patch makes.
type Status int

// The kinds of change a packet records. A mode-only change keeps the Modified
// letter in the index, because it changes a file rather than its identity.
const (
	StatusModified Status = iota
	StatusAdded
	StatusDeleted
	StatusRenamed
	StatusBinary
	StatusMode
)

// File is one changed file in a diff.
type File struct {
	// Path is the new path, or the old path for a delete.
	Path string
	// OldPath is set only for a rename.
	OldPath string
	Status  Status
	// Added and Removed count the changed lines in the hunks.
	Added, Removed int
	// Patch is the whole per-file patch, from its diff --git line to the line
	// before the next file.
	Patch string
	// binary marks a patch git reported as binary, so the index shows counts
	// as "bin" even when the file is also an add or a delete.
	binary bool
}

// Packet is one parsed diff.
type Packet struct {
	Files []File
}

// Layout names the files Write produced.
type Layout struct {
	Dir    string
	Index  string
	Source string
	Files  string
}

// Letter is the one-letter status shown in the index.
func (s Status) Letter() string {
	switch s {
	case StatusAdded:
		return "A"
	case StatusDeleted:
		return "D"
	case StatusRenamed:
		return "R"
	case StatusBinary:
		return "B"
	default:
		return "M"
	}
}

// Parse splits a diff at each diff --git line and reads each file's path,
// status, and line counts.
func Parse(diff string) Packet {
	var packet Packet
	var patch strings.Builder
	started := false
	flush := func() {
		if !started {
			return
		}
		packet.Files = append(packet.Files, parseFile(patch.String()))
		patch.Reset()
		started = false
	}
	for _, line := range strings.SplitAfter(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			started = true
		}
		if started {
			patch.WriteString(line)
		}
	}
	flush()
	return packet
}

// Paths returns every project path the diff touches, in diff order. A rename
// contributes both its old and new path, so the skip rule sees the old one too.
func (p Packet) Paths() []string {
	var paths []string
	seen := make(map[string]bool)
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		paths = append(paths, path)
	}
	for _, file := range p.Files {
		add(file.OldPath)
		add(file.Path)
	}
	return paths
}

// Index returns one short line per file, in diff order. A reviewer scans it to
// choose a patch.
func (p Packet) Index() []string {
	lines := make([]string, 0, len(p.Files))
	for _, file := range p.Files {
		lines = append(lines, indexLine(file))
	}
	return lines
}

// Write lays the packet out in dir: index.md, source.diff, and one patch per
// file under files/. It refuses a path that is absolute or climbs out of the
// packet, and it writes nothing when a path is unsafe.
func (p Packet) Write(dir string) (Layout, error) {
	layout := Layout{
		Dir:    dir,
		Index:  filepath.Join(dir, "index.md"),
		Source: filepath.Join(dir, "source.diff"),
		Files:  filepath.Join(dir, "files"),
	}
	targets := make([]string, len(p.Files))
	for i, file := range p.Files {
		if err := checkSafePath(file.Path); err != nil {
			return Layout{}, err
		}
		target := filepath.Join(layout.Files, filepath.FromSlash(file.Path)+".patch")
		rel, err := filepath.Rel(layout.Files, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return Layout{}, fmt.Errorf("diff packet: unsafe path %q", file.Path)
		}
		targets[i] = target
	}

	if err := fsx.WriteFile(layout.Index, []byte(linesFile(p.Index()))); err != nil {
		return Layout{}, err
	}
	var source strings.Builder
	for _, file := range p.Files {
		source.WriteString(file.Patch)
	}
	if err := fsx.WriteFile(layout.Source, []byte(source.String())); err != nil {
		return Layout{}, err
	}
	if err := fsx.MkdirAll(layout.Files); err != nil {
		return Layout{}, err
	}
	for i, file := range p.Files {
		if err := fsx.WriteFile(targets[i], []byte(file.Patch)); err != nil {
			return Layout{}, err
		}
	}
	return layout, nil
}

// indexLine is fixed in shape so a reviewer can scan a column of them.
func indexLine(file File) string {
	name := file.Path
	if file.OldPath != "" && file.OldPath != file.Path {
		name = file.OldPath + " -> " + file.Path
	}
	if file.binary {
		return fmt.Sprintf("%s %8s  %s", file.Status.Letter(), "bin", name)
	}
	return fmt.Sprintf("%s %+3d %+3d  %s", file.Status.Letter(), file.Added, -file.Removed, name)
}

// linesFile joins index lines with a final newline. An empty index is an empty
// file.
func linesFile(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// checkSafePath rejects a path that could write outside the packet.
func checkSafePath(path string) error {
	if path == "" {
		return errors.New("diff packet: empty path")
	}
	if filepath.IsAbs(filepath.FromSlash(path)) || filepath.IsAbs(path) {
		return fmt.Errorf("diff packet: unsafe path %q", path)
	}
	if slices.Contains(strings.Split(path, "/"), "..") {
		return fmt.Errorf("diff packet: unsafe path %q", path)
	}
	return nil
}

// fileState collects the header facts of one patch. Headers end at the first
// hunk.
type fileState struct {
	added, deleted, renamed, mode, binary, hunks bool
	minusPath, plusPath, oldPath, newPath        string
}

// parseFile reads one file's patch. Headers are only read before the first
// hunk, so a removed line that starts with --- cannot pass for a path.
func parseFile(patch string) File {
	file := File{Patch: patch}
	var state fileState
	header := true
	for _, line := range strings.SplitAfter(patch, "\n") {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case header && strings.HasPrefix(line, "@@"):
			header = false
			state.hunks = true
		case header:
			state.header(line)
		case strings.HasPrefix(line, "+"):
			file.Added++
		case strings.HasPrefix(line, "-"):
			file.Removed++
		}
	}
	file.Path = state.path()
	if state.renamed {
		file.OldPath = state.oldPath
	}
	file.Status = state.status()
	file.binary = state.binary
	return file
}

// header reads one line before the first hunk.
func (s *fileState) header(line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		s.oldPath, s.newPath = parseGitLine(line)
	case strings.HasPrefix(line, "new file mode "):
		s.added = true
	case strings.HasPrefix(line, "deleted file mode "):
		s.deleted = true
	case strings.HasPrefix(line, "rename from "):
		s.renamed = true
		s.oldPath = cleanPath(strings.TrimPrefix(line, "rename from "))
	case strings.HasPrefix(line, "rename to "):
		s.newPath = cleanPath(strings.TrimPrefix(line, "rename to "))
	case strings.HasPrefix(line, "old mode "), strings.HasPrefix(line, "new mode "):
		s.mode = true
	case strings.HasPrefix(line, "--- "):
		s.minusPath = headerPath(line, "--- ")
	case strings.HasPrefix(line, "+++ "):
		s.plusPath = headerPath(line, "+++ ")
	case strings.HasPrefix(line, "Binary files "):
		s.binary = true
	}
}

// path is the path the packet mirrors: the new path, or the old one for a
// delete.
func (s *fileState) path() string {
	switch {
	case s.plusPath != "":
		return s.plusPath
	case s.minusPath != "":
		return s.minusPath
	case s.newPath != "":
		return s.newPath
	default:
		return s.oldPath
	}
}

// status is the kind of change, with an add or delete outranking the binary
// marker so the index still says what happened to the file.
func (s *fileState) status() Status {
	switch {
	case s.renamed:
		return StatusRenamed
	case s.added:
		return StatusAdded
	case s.deleted:
		return StatusDeleted
	case s.binary:
		return StatusBinary
	case s.mode && !s.hunks:
		return StatusMode
	default:
		return StatusModified
	}
}

// parseGitLine reads the old and new path from a diff --git line. Git quotes a
// path with special characters and leaves spaces alone, so an unquoted line is
// cut where both halves carry git's one-letter path prefix.
func parseGitLine(line string) (string, string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		first, after, ok := cutQuoted(rest)
		if ok {
			second, _, ok := cutQuoted(strings.TrimLeft(after, " "))
			if ok {
				return trimDiffPrefix(first), trimDiffPrefix(second)
			}
		}
	}
	var fallbackOld, fallbackNew string
	for i := range len(rest) {
		if rest[i] != ' ' {
			continue
		}
		oldPart, newPart := rest[:i], rest[i+1:]
		if !hasDiffPrefix(oldPart) || !hasDiffPrefix(newPart) {
			continue
		}
		oldPath, newPath := trimDiffPrefix(oldPart), trimDiffPrefix(newPart)
		if oldPath == newPath {
			return oldPath, newPath
		}
		fallbackOld, fallbackNew = oldPath, newPath
	}
	if fallbackNew != "" {
		return fallbackOld, fallbackNew
	}
	return trimDiffPrefix(rest), trimDiffPrefix(rest)
}

// cutQuoted reads one C-quoted path from the front of s.
func cutQuoted(s string) (string, string, bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", s, false
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			raw := s[:i+1]
			if value, err := strconv.Unquote(raw); err == nil {
				return value, s[i+1:], true
			}
			return strings.Trim(raw, `"`), s[i+1:], true
		}
	}
	return "", s, false
}

// headerPath reads a --- or +++ path. Git ends a path with a tab when the path
// holds a space, and writes /dev/null on the side a file does not exist.
func headerPath(line, prefix string) string {
	file := cleanPath(strings.TrimPrefix(line, prefix))
	if file == "/dev/null" {
		return ""
	}
	return trimDiffPrefix(file)
}

// cleanPath strips git's quoting and the tab that ends a spaced path.
func cleanPath(raw string) string {
	raw = strings.TrimSuffix(raw, "\r")
	raw = strings.TrimSuffix(raw, "\t")
	if strings.HasPrefix(raw, `"`) {
		if value, err := strconv.Unquote(raw); err == nil {
			return value
		}
		return strings.Trim(raw, `"`)
	}
	return raw
}

// hasDiffPrefix reports whether p starts with git's one-letter path prefix,
// such as a/, b/, or the c/ and i/ a mnemonic prefix uses.
func hasDiffPrefix(p string) bool {
	return len(p) > 2 && p[1] == '/'
}

// trimDiffPrefix strips git's one-letter path prefix.
func trimDiffPrefix(p string) string {
	if hasDiffPrefix(p) {
		return p[2:]
	}
	return p
}
