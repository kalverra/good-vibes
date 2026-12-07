package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tags    []string
		commits int
		bump    string
		want    string
		wantErr string
	}{
		{
			name:    "no tags starts at v0.1.0",
			commits: 3,
			bump:    bumpPatch,
			want:    "v0.1.0",
		},
		{
			name:    "head at the latest tag releases nothing",
			tags:    []string{"v0.4.2", "v0.4.1"},
			commits: 0,
			bump:    bumpPatch,
			want:    "",
		},
		{
			name:    "patch bump",
			tags:    []string{"v0.4.2", "v0.4.1"},
			commits: 2,
			bump:    bumpPatch,
			want:    "v0.4.3",
		},
		{
			name:    "minor bump",
			tags:    []string{"v0.4.2", "v0.3.9"},
			commits: 2,
			bump:    bumpMinor,
			want:    "v0.5.0",
		},
		{
			name:    "highest tag wins whatever the order",
			tags:    []string{"v0.3.9", "v0.10.0", "v0.4.2"},
			commits: 1,
			bump:    bumpPatch,
			want:    "v0.10.1",
		},
		{
			name:    "prerelease tags are ignored",
			tags:    []string{"v0.4.2", "v0.5.0-rc.1"},
			commits: 1,
			bump:    bumpPatch,
			want:    "v0.4.3",
		},
		{
			name:    "build metadata tags are ignored",
			tags:    []string{"v0.4.2", "v0.5.0+build.7"},
			commits: 1,
			bump:    bumpPatch,
			want:    "v0.4.3",
		},
		{
			name:    "malformed tags are ignored",
			tags:    []string{"v0.4.2", "release-7", "v1.2", "v2.0.0.1"},
			commits: 1,
			bump:    bumpMinor,
			want:    "v0.5.0",
		},
		{
			name:    "only malformed tags means a first release",
			tags:    []string{"release-7", "v1.2"},
			commits: 4,
			bump:    bumpPatch,
			want:    "v0.1.0",
		},
		{
			name:    "major bump is refused",
			tags:    []string{"v0.4.2"},
			commits: 1,
			bump:    bumpMajor,
			wantErr: "major",
		},
		{
			name:    "unknown bump is refused",
			tags:    []string{"v0.4.2"},
			commits: 1,
			bump:    "banana",
			wantErr: "unknown bump",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := next(test.tags, test.commits, test.bump)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestNextFromRepo(t *testing.T) {
	t.Parallel()

	t.Run("no tags", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")

		got, err := nextFromRepo(dir, bumpPatch)
		require.NoError(t, err)
		assert.Equal(t, "v0.1.0", got)
	})

	t.Run("head at the latest tag", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.1.0")

		got, err := nextFromRepo(dir, bumpPatch)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("patch and minor after a tag", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.1.0")
		commitFile(t, dir, "two.txt", "two")

		got, err := nextFromRepo(dir, bumpPatch)
		require.NoError(t, err)
		assert.Equal(t, "v0.1.1", got)

		got, err = nextFromRepo(dir, bumpMinor)
		require.NoError(t, err)
		assert.Equal(t, "v0.2.0", got)
	})

	t.Run("prerelease and malformed tags are ignored", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.2.0")
		tag(t, dir, "v0.3.0-rc.1")
		tag(t, dir, "v0.3")
		tag(t, dir, "release-9")
		commitFile(t, dir, "two.txt", "two")

		got, err := nextFromRepo(dir, bumpPatch)
		require.NoError(t, err)
		assert.Equal(t, "v0.2.1", got)
	})

	t.Run("tag on an unmerged branch is ignored", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.1.0")

		gitTest(t, dir, "checkout", "-q", "-b", "side")
		commitFile(t, dir, "side.txt", "side")
		tag(t, dir, "v0.9.0")
		gitTest(t, dir, "checkout", "-q", "main")

		commitFile(t, dir, "main.txt", "main")

		tags, err := tagsAt(dir)
		require.NoError(t, err)
		assert.Equal(t, []string{"v0.1.0"}, tags)

		got, err := nextFromRepo(dir, bumpPatch)
		require.NoError(t, err)
		assert.Equal(t, "v0.1.1", got)
	})

	t.Run("major bump is refused", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")

		_, err := nextFromRepo(dir, bumpMajor)
		require.ErrorContains(t, err, "major")
	})
}

func TestRun(t *testing.T) {
	t.Parallel()

	t.Run("prints the next tag", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.4.2")
		commitFile(t, dir, "two.txt", "two")

		var out bytes.Buffer
		require.NoError(t, run([]string{"--bump", bumpMinor}, dir, &out))
		assert.Equal(t, "v0.5.0\n", out.String())
	})

	t.Run("prints nothing when head is tagged", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.4.2")

		var out bytes.Buffer
		require.NoError(t, run(nil, dir, &out))
		assert.Empty(t, out.String())
	})

	t.Run("rejects a major bump", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")
		tag(t, dir, "v0.4.2")
		commitFile(t, dir, "two.txt", "two")

		var out bytes.Buffer
		err := run([]string{"--bump", bumpMajor}, dir, &out)
		require.ErrorContains(t, err, "major")
		assert.Empty(t, out.String())
	})

	t.Run("rejects extra arguments", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commitFile(t, dir, "one.txt", "one")

		var out bytes.Buffer
		err := run([]string{"extra"}, dir, &out)
		require.ErrorContains(t, err, "unexpected arguments")
	})
}

// newRepo creates an empty git repository on main with local commit identity.
func newRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	gitTest(t, dir, "init", "-q", "-b", "main")
	gitTest(t, dir, "config", "user.name", "nexttag")
	gitTest(t, dir, "config", "user.email", "nexttag@example.com")
	return dir
}

// commitFile writes a file and commits it, so each call adds one commit.
func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	gitTest(t, dir, "add", name)
	gitTest(t, dir, "commit", "-q", "-m", content)
}

func tag(t *testing.T, dir, name string) {
	t.Helper()

	gitTest(t, dir, "tag", name)
}

// gitTest runs a git command in dir, isolated from the caller's git config.
func gitTest(t *testing.T, dir string, args ...string) {
	t.Helper()

	//nolint:gosec // git is a fixed command; the arguments come from this test, not a user.
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}
