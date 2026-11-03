package gitx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MinGitVersion is the oldest git that supports `merge-tree --write-tree
// --merge-base`, which landing parallel lanes needs.
const MinGitVersion = "2.40.0"

// ErrGitTooOld reports a git binary older than good-vibes needs.
var ErrGitTooOld = errors.New("git is too old")

// GitVersion returns the version of the git binary this repo runs, formatted
// as major.minor.patch.
func (r *Repo) GitVersion() (string, error) {
	out, err := r.trimmed("version")
	if err != nil {
		return "", err
	}
	version, err := parseGitVersion(out)
	if err != nil {
		return "", fmt.Errorf("parse git version %q: %w", out, err)
	}
	return formatGitVersion(version), nil
}

// RequireGitVersion fails with ErrGitTooOld when have is older than
// MinGitVersion. have accepts a version number or the output of `git version`.
func RequireGitVersion(have string) error {
	version, err := parseGitVersion(have)
	if err != nil {
		return fmt.Errorf("parse git version %q: %w", have, err)
	}
	minimum, err := parseGitVersion(MinGitVersion)
	if err != nil {
		return fmt.Errorf("parse minimum git version %q: %w", MinGitVersion, err)
	}
	if compareVersions(version, minimum) < 0 {
		return fmt.Errorf(
			"%w: git %s is older than %s; upgrade git to run phases in parallel",
			ErrGitTooOld,
			formatGitVersion(version),
			MinGitVersion,
		)
	}
	return nil
}

// CheckMergeTreeSupport verifies that this repo's git can merge trees without
// touching a worktree, which landing parallel lanes needs.
func (r *Repo) CheckMergeTreeSupport() error {
	have, err := r.GitVersion()
	if err != nil {
		return err
	}
	return RequireGitVersion(have)
}

// parseGitVersion reads a version number from the output of `git version` or
// from a bare number. Vendor suffixes such as "2.43.0.windows.1" are ignored
// after the third field, and missing fields become zero.
func parseGitVersion(out string) ([3]int, error) {
	text := strings.TrimSpace(out)
	text = strings.TrimSpace(strings.TrimPrefix(text, "git version "))
	end := 0
	for end < len(text) && (isASCIIDigit(text[end]) || text[end] == '.') {
		end++
	}
	raw := strings.Trim(text[:end], ".")
	if raw == "" {
		return [3]int{}, errors.New("no version number")
	}
	parts := strings.Split(raw, ".")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	var version [3]int
	for i, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil {
			return [3]int{}, fmt.Errorf("bad version part %q", part)
		}
		if number < 0 {
			return [3]int{}, fmt.Errorf("bad version part %q", part)
		}
		version[i] = number
	}
	return version, nil
}

// formatGitVersion renders a parsed version as major.minor.patch.
func formatGitVersion(version [3]int) string {
	return fmt.Sprintf("%d.%d.%d", version[0], version[1], version[2])
}

// compareVersions returns -1, 0, or 1 as a is older than, equal to, or newer
// than b.
func compareVersions(a, b [3]int) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

// isASCIIDigit reports whether b is a decimal digit.
func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}
