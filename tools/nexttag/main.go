// Command nexttag prints the next release tag for the current repository.
//
//	nexttag --bump patch
//	nexttag --bump minor
//
// It prints nothing and exits 0 when HEAD already carries the latest release
// tag. A major bump is refused: a 1.0 promise is not part of the release plan.
// The command is a repo-only tool for the release workflow.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	bumpPatch = "patch"
	bumpMinor = "minor"
	bumpMajor = "major"

	// firstTag is the tag for the first release, before any release tag exists.
	firstTag = "v0.1.0"
)

func main() {
	if err := run(os.Args[1:], ".", os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "nexttag: %v\n", err)
		os.Exit(1)
	}
}

// run parses the flags, reads the repository at dir, and writes the next tag
// to out. It writes nothing when HEAD is already tagged.
func run(args []string, dir string, out io.Writer) error {
	flags := flag.NewFlagSet("nexttag", flag.ContinueOnError)
	bump := flags.String("bump", bumpPatch, "version part to bump: patch or minor")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	tag, err := nextFromRepo(dir, *bump)
	if err != nil {
		return err
	}
	if tag == "" {
		return nil
	}
	_, err = fmt.Fprintln(out, tag)
	return err
}

// nextFromRepo reads the tags merged into HEAD and the commits since the
// latest release tag, then returns the next tag.
func nextFromRepo(dir, bump string) (string, error) {
	if err := validateBump(bump); err != nil {
		return "", err
	}
	tags, err := tagsAt(dir)
	if err != nil {
		return "", err
	}
	latest, ok := latestRelease(tags)
	if !ok {
		return firstTag, nil
	}
	commits, err := commitsSince(dir, latest)
	if err != nil {
		return "", err
	}
	return next(tags, commits, bump)
}

// next returns the tag to cut, or "" when HEAD is the last tag.
func next(tags []string, commitsSince int, bump string) (string, error) {
	if err := validateBump(bump); err != nil {
		return "", err
	}
	if commitsSince < 0 {
		return "", fmt.Errorf("commits since the latest tag is negative: %d", commitsSince)
	}
	latest, ok := latestRelease(tags)
	if !ok {
		return firstTag, nil
	}
	if commitsSince == 0 {
		return "", nil
	}
	return bumpTag(latest, bump)
}

// latestRelease returns the highest release tag merged into HEAD. A release
// tag is a full vX.Y.Z with no prerelease or build metadata. Shorthand and
// malformed tags are ignored. It returns "" when there is no release tag.
func latestRelease(tags []string) (string, bool) {
	latest := ""
	for _, tag := range tags {
		canonical := semver.Canonical(tag)
		if !semver.IsValid(tag) || semver.Prerelease(tag) != "" || canonical != tag {
			continue
		}
		if latest == "" || semver.Compare(tag, latest) > 0 {
			latest = tag
		}
	}
	return latest, latest != ""
}

// bumpTag raises the latest release tag by one patch or minor version.
func bumpTag(latest, bump string) (string, error) {
	parts := strings.Split(strings.TrimPrefix(semver.Canonical(latest), "v"), ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("latest tag %q is not a release version", latest)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return "", fmt.Errorf("parse major version in %q: %w", latest, err)
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", fmt.Errorf("parse minor version in %q: %w", latest, err)
	}
	patch, err := strconv.Atoi(parts[2])
	if err != nil {
		return "", fmt.Errorf("parse patch version in %q: %w", latest, err)
	}

	switch bump {
	case bumpPatch:
		return fmt.Sprintf("v%d.%d.%d", major, minor, patch+1), nil
	case bumpMinor:
		return fmt.Sprintf("v%d.%d.0", major, minor+1), nil
	default:
		return "", fmt.Errorf("unknown bump %q", bump)
	}
}

func validateBump(bump string) error {
	switch bump {
	case bumpPatch, bumpMinor:
		return nil
	case bumpMajor:
		return errors.New("a major bump is not supported: a 1.0 promise is out of scope")
	default:
		return fmt.Errorf("unknown bump %q: want patch or minor", bump)
	}
}

// tagsAt lists the tags merged into HEAD. The v* filter keeps release tags and
// the --merged filter drops tags from unmerged branches.
func tagsAt(dir string) ([]string, error) {
	out, err := git(dir, "tag", "--list", "v*", "--merged", "HEAD")
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// commitsSince counts the commits between tag and HEAD.
func commitsSince(dir, tag string) (int, error) {
	out, err := git(dir, "rev-list", "--count", tag+"..HEAD")
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("parse commit count: %w", err)
	}
	return count, nil
}

// git runs a git command in dir and returns its standard output.
func git(dir string, args ...string) ([]byte, error) {
	//nolint:gosec // git is a fixed command; the arguments come from this tool, not a user.
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
	}
	return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
}
