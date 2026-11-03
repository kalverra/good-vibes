package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SetUserKey sets one string setting in a TOML config file, creating the file
// and its folder when needed. An empty path uses DefaultUserPath.
//
// It edits lines instead of decoding and re-encoding, so the person's
// comments, blank lines, and key order survive. It handles a missing table and
// an existing assignment. A shape it cannot edit safely returns an error with
// the lines to add by hand.
func SetUserKey(path, key, value string) error {
	section, name, err := splitSettingKey(key)
	if err != nil {
		return err
	}
	if path == "" {
		path, err = DefaultUserPath()
		if err != nil {
			return err
		}
	}
	data, mode, err := readUserFile(path)
	if err != nil {
		return err
	}
	updated, err := setTOMLKey(data, section, name, value)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return writeUserFile(path, updated, mode)
}

// splitSettingKey splits "section.name" into its table and its key.
func splitSettingKey(key string) (string, string, error) {
	dot := strings.LastIndex(key, ".")
	if dot <= 0 || dot == len(key)-1 {
		return "", "", fmt.Errorf("setting %q must be table.name", key)
	}
	section, name := key[:dot], key[dot+1:]
	for part := range strings.SplitSeq(section, ".") {
		if !isBareKey(part) {
			return "", "", fmt.Errorf("setting %q is not a valid TOML key", key)
		}
	}
	if !isBareKey(name) {
		return "", "", fmt.Errorf("setting %q is not a valid TOML key", key)
	}
	return section, name, nil
}

// isBareKey reports whether key matches TOML's unquoted key syntax.
func isBareKey(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// readUserFile reads a config file and the mode to keep when rewriting it.
// A missing file is not an error.
func readUserFile(path string) ([]byte, fs.FileMode, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the caller names the user config path
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0o600, nil
		}
		return nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, fmt.Errorf("stat %s: %w", path, err)
	}
	return data, info.Mode().Perm(), nil
}

// writeUserFile writes the new config beside the old one and renames it, so a
// crash never leaves a half-written user config.
func writeUserFile(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config folder: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".good-vibes-config-*.toml")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		return fmt.Errorf("set config mode: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

// setTOMLKey returns data with section.name set to value. It rewrites only the
// line it has to, and adds a table or an assignment when they are missing.
func setTOMLKey(data []byte, section, name, value string) ([]byte, error) {
	var lines []string
	if len(data) > 0 {
		lines = strings.Split(string(data), "\n")
	}
	current := ""
	sectionLine, keyLine := -1, -1
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if table, isArray, ok := parseTableHeader(line); ok {
			switch {
			case isArray && (table == section || isChildTable(table, section, name)):
				return nil, manualAddError(section, name, value)
			case table == section:
				if sectionLine >= 0 {
					return nil, manualAddError(section, name, value)
				}
				sectionLine = i
			case isChildTable(table, section, name):
				return nil, manualAddError(section, name, value)
			}
			current = table
			continue
		}
		left, right, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		left = strings.TrimSpace(left)
		if current == "" {
			if left == section || strings.HasPrefix(left, section+".") {
				return nil, manualAddError(section, name, value)
			}
			continue
		}
		if current != section {
			continue
		}
		switch {
		case left == name:
			if keyLine >= 0 || complexValue(right) {
				return nil, manualAddError(section, name, value)
			}
			keyLine = i
		case strings.HasPrefix(left, name+"."):
			return nil, manualAddError(section, name, value)
		}
	}

	assignment := name + " = " + strconv.Quote(value)
	switch {
	case keyLine >= 0:
		lines[keyLine] = replaceAssignment(lines[keyLine], assignment, rightOf(lines[keyLine]))
	case sectionLine >= 0:
		lines = insertAfterComments(lines, sectionLine, assignment)
	default:
		lines = appendTable(lines, section, assignment)
	}
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return []byte(out), nil
}

// rightOf returns everything after the first "=" on an assignment line.
func rightOf(line string) string {
	_, right, _ := strings.Cut(line, "=")
	return right
}

// replaceAssignment keeps the line's indentation and trailing comment.
func replaceAssignment(line, assignment, right string) string {
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	if comment := trailingComment(right); comment != "" {
		return indent + assignment + " " + comment
	}
	return indent + assignment
}

// insertAfterComments puts an assignment below a table header and any comment
// lines that describe the table. It stops at the first blank or setting line.
func insertAfterComments(lines []string, header int, assignment string) []string {
	at := header + 1
	for at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "#") {
		at++
	}
	lines = append(lines, "")
	copy(lines[at+1:], lines[at:len(lines)-1])
	lines[at] = assignment
	return lines
}

// appendTable adds a new table with one key at the end of the file.
func appendTable(lines []string, section, assignment string) []string {
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		lines = append(lines, "")
	}
	return append(lines, "["+section+"]", assignment)
}

// parseTableHeader reads a "[table]" or "[[table]]" line. A line that opens
// an array value is not a header.
func parseTableHeader(line string) (string, bool, bool) {
	if !strings.HasPrefix(line, "[") {
		return "", false, false
	}
	isArray := strings.HasPrefix(line, "[[")
	start := 1
	closing := "]"
	if isArray {
		start = 2
		closing = "]]"
	}
	end := strings.Index(line[start:], closing)
	if end < 0 {
		return "", false, false
	}
	end += start
	name := strings.TrimSpace(line[start:end])
	rest := strings.TrimSpace(line[end+len(closing):])
	if !isTableName(name) || (rest != "" && !strings.HasPrefix(rest, "#")) {
		return "", false, false
	}
	return name, isArray, true
}

// isTableName reports whether name is a plain dotted table path. Quoted table
// names and array values that happen to use brackets are not headers here.
func isTableName(name string) bool {
	for part := range strings.SplitSeq(name, ".") {
		if !isBareKey(part) {
			return false
		}
	}
	return true
}

// isChildTable reports whether table would make section.name a table rather
// than a value.
func isChildTable(table, section, name string) bool {
	path := section + "." + name
	return table == path || strings.HasPrefix(table, path+".")
}

// complexValue reports whether a value spans lines or is an inline table. The
// line editor cannot replace those safely.
func complexValue(right string) bool {
	value := strings.TrimSpace(right)
	for _, prefix := range []string{"{", "[", `"""`, "'''"} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

// trailingComment returns the part of a value starting at an unquoted "#".
func trailingComment(right string) string {
	inBasic, inLiteral, escaped := false, false, false
	for i := range len(right) {
		c := right[i]
		if escaped {
			escaped = false
			continue
		}
		if inBasic {
			switch c {
			case '\\':
				escaped = true
			case '"':
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			continue
		}
		switch c {
		case '"':
			inBasic = true
		case '\'':
			inLiteral = true
		case '#':
			return strings.TrimSpace(right[i:])
		}
	}
	return ""
}

// manualAddError names the exact lines a person has to add when the file uses
// a shape the line editor refuses to rewrite.
func manualAddError(section, name, value string) error {
	return fmt.Errorf(
		"cannot set %s.%s automatically; add this by hand:\n[%s]\n%s = %s",
		section, name, section, name, strconv.Quote(value),
	)
}
