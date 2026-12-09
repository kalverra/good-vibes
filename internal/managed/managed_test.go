package managed

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// proposeCopy returns the propose skill copy.
func proposeCopy(t *testing.T, copies []Copy) Copy {
	t.Helper()
	for _, entry := range copies {
		if entry.Kind == KindSkill && entry.Path == ".agents/skills/gv-propose/SKILL.md" {
			return entry
		}
	}
	require.FailNow(t, "propose skill copy not found")
	return Copy{}
}

// writeCopy writes one stamped copy into dir.
func writeCopy(t *testing.T, dir string, entry Copy, version string) {
	t.Helper()
	content := Stamp(entry.Want, version)
	full := filepath.Join(dir, filepath.FromSlash(entry.Path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	if entry.Kind == KindAgentsBlock {
		writeBlock(t, dir, content)
		return
	}
	require.NoError(t, os.WriteFile(full, content, 0o600))
}

// writeBlock writes an AGENTS.md file around a block body.
func writeBlock(t *testing.T, dir string, block []byte) {
	t.Helper()
	content := "# Agents\n\n" + string(WrapBlock(block))
	require.NoError(t,
		os.WriteFile(filepath.Join(dir, AgentsFile), []byte(content), 0o600))
}

// writeAllCurrent writes every copy with the given stamp.
func writeAllCurrent(t *testing.T, dir string, copies []Copy, version string) {
	t.Helper()
	for _, entry := range copies {
		writeCopy(t, dir, entry, version)
	}
}

// result returns the result for one path, or fails when it is missing.
func result(t *testing.T, report Report, target string) Result {
	t.Helper()
	for _, res := range report.Results {
		if res.Copy.Path == target {
			return res
		}
	}
	require.FailNow(t, "no result for "+target)
	return Result{}
}

// TestInspectCurrentIgnoresStamp checks an equal body is current whatever the
// stamp says, including a stamp from a much newer build.
func TestInspectCurrentIgnoresStamp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	copies, err := Copies()
	require.NoError(t, err)
	writeAllCurrent(t, dir, copies, "v9.9.9")

	report, err := Inspect(dir, "v0.5.0")
	require.NoError(t, err)

	require.Len(t, report.Results, len(copies))
	for _, res := range report.Results {
		assert.Equal(t, Current, res.State, res.Copy.Path)
	}
	assert.False(t, report.HasState(Older))
}

// TestInspectSkillStates checks the state each stamp and body pair produces.
func TestInspectSkillStates(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	propose := proposeCopy(t, copies)
	cases := []struct {
		name   string
		binary string
		body   []byte
		want   State
	}{
		{
			name:   "unstamped differing body is older",
			binary: "v0.5.0",
			body:   append(append([]byte{}, propose.Want...), []byte("older rule\n")...),
			want:   Older,
		},
		{
			name:   "older stamp is older",
			binary: "v0.5.0",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("older rule\n")...), "v0.4.0"),
			want:   Older,
		},
		{
			name:   "newer stamp is newer",
			binary: "v0.4.0",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("newer rule\n")...), "v0.5.0"),
			want:   Newer,
		},
		{
			name:   "equal stamp with a different body is edited",
			binary: "v0.5.0",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("local edit\n")...), "v0.5.0"),
			want:   Edited,
		},
		{
			name:   "dev binary is not comparable",
			binary: "dev",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("local edit\n")...), "v0.5.0"),
			want:   Differs,
		},
		{
			name:   "commit hash binary is not comparable",
			binary: "b5d7e92e",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("local edit\n")...), "v0.5.0"),
			want:   Differs,
		},
		{
			name:   "pseudo-version compares as semver",
			binary: "v0.5.0-0.20240101120000-abcdef123456",
			body:   Stamp(append(append([]byte{}, propose.Want...), []byte("pseudo rule\n")...), "v0.4.0"),
			want:   Older,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeAllCurrent(t, dir, copies, "v0.5.0")
			full := filepath.Join(dir, filepath.FromSlash(propose.Path))
			require.NoError(t, os.WriteFile(full, tc.body, 0o600))

			report, err := Inspect(dir, tc.binary)
			require.NoError(t, err)

			got := result(t, report, propose.Path)
			assert.Equal(t, tc.want, got.State)
		})
	}
}

// TestInspectMissingAndAbsent checks a repo with one good-vibes skill folder
// reports every other copy as missing, and a repo with none reports absent.
func TestInspectMissingAndAbsent(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	propose := proposeCopy(t, copies)

	t.Run("empty repo is absent", func(t *testing.T) {
		t.Parallel()
		report, err := Inspect(t.TempDir(), "v0.5.0")
		require.NoError(t, err)
		for _, res := range report.Results {
			assert.Equal(t, Absent, res.State, res.Copy.Path)
		}
	})

	t.Run("one skill folder makes the rest missing", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeCopy(t, dir, propose, "v0.5.0")

		report, err := Inspect(dir, "v0.5.0")
		require.NoError(t, err)

		assert.Equal(t, Current, result(t, report, propose.Path).State)
		assert.Equal(t, Missing, result(t, report, ".agents/skills/gv-design/SKILL.md").State)
		assert.Equal(t, Missing, result(t, report, AgentsFile).State)
	})

	t.Run("a block alone makes the skills missing", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		copies, err := Copies()
		require.NoError(t, err)
		for _, entry := range copies {
			if entry.Kind == KindAgentsBlock {
				writeCopy(t, dir, entry, "v0.5.0")
			}
		}

		report, err := Inspect(dir, "v0.5.0")
		require.NoError(t, err)

		assert.Equal(t, Current, result(t, report, AgentsFile).State)
		assert.Equal(t, Missing, result(t, report, propose.Path).State)
	})
}

// TestInspectHarnessCopies checks a symlinked harness folder is skipped and a
// copied one is inspected.
func TestInspectHarnessCopies(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	propose := proposeCopy(t, copies)

	t.Run("symlinked root is skipped", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeAllCurrent(t, dir, copies, "v0.5.0")
		require.NoError(t, os.MkdirAll(filepath.Join(dir, ".claude"), 0o750))
		err := os.Symlink(filepath.Join("..", ".agents", "skills"), filepath.Join(dir, ".claude", "skills"))
		if err != nil {
			t.Skipf("symlinks unsupported: %v", err)
		}

		report, err := Inspect(dir, "v0.5.0")
		require.NoError(t, err)

		for _, res := range report.Results {
			assert.False(t, strings.HasPrefix(res.Copy.Path, ".claude/"), res.Copy.Path)
		}
	})

	t.Run("copied skill is inspected", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeAllCurrent(t, dir, copies, "v0.5.0")
		stale := append(append([]byte{}, propose.Want...), []byte("stale copy\n")...)
		harness := Copy{
			Path: path.Join(".claude", "skills", "gv-propose", "SKILL.md"),
			Kind: KindSkill,
			Want: propose.Want,
		}
		full := filepath.Join(dir, filepath.FromSlash(harness.Path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, Stamp(stale, "v0.4.0"), 0o600))

		report, err := Inspect(dir, "v0.5.0")
		require.NoError(t, err)

		assert.Equal(t, Older, result(t, report, harness.Path).State)
	})
}

// TestStampRoundTrip checks a stamped copy comes back to its body and records
// its version.
func TestStampRoundTrip(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	for _, entry := range copies {
		stamped := Stamp(entry.Want, "v0.5.0")
		assert.Equal(t, entry.Want, Body(stamped, entry.Kind), entry.Path)
		assert.Equal(t, "v0.5.0", copyStamp(stamped, entry.Kind), entry.Path)
	}
}

// TestWrapBlock checks a stamped block round-trips through the markers and
// back to its body.
func TestWrapBlock(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	for _, entry := range copies {
		if entry.Kind != KindAgentsBlock {
			continue
		}
		stamped := Stamp(entry.Want, "v0.5.0")
		wrapped := string(WrapBlock(stamped))
		assert.Equal(t,
			AgentsBlockBegin+"\n"+string(stamped)+"\n"+AgentsBlockEnd+"\n", wrapped)

		block, ok, err := blockBody([]byte("# Agents\n\n" + wrapped))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, entry.Want, Body(block, KindAgentsBlock))
	}
}

// TestNeedsWrite checks the shared decision: a matching stamped copy stays, an
// unstamped match gains a stamp, and a differing body is replaced.
func TestNeedsWrite(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	skill := proposeCopy(t, copies)
	changed := append(append([]byte{}, skill.Want...), []byte("old rule\n")...)
	assert.False(t, NeedsWrite(Stamp(skill.Want, "v0.5.0"), skill))
	assert.True(t, NeedsWrite(skill.Want, skill))
	assert.True(t, NeedsWrite(Stamp(changed, "v0.5.0"), skill))

	var block Copy
	for _, entry := range copies {
		if entry.Kind == KindAgentsBlock {
			block = entry
		}
	}
	changedBlock := append(append([]byte{}, block.Want...), []byte("old rule\n")...)
	assert.False(t, NeedsWrite(Stamp(block.Want, "v0.5.0"), block))
	assert.True(t, NeedsWrite(block.Want, block))
	assert.True(t, NeedsWrite(Stamp(changedBlock, "v0.5.0"), block))
}

// TestRepoCopiesAreCurrent guards the dogfood: this repo ships the same managed
// copies it writes into other projects, so its AGENTS.md block and
// .agents/skills must be what the source builds. A stale installed binary
// running `good-vibes update` can quietly rewrite them with older text, and
// this test is the hard stop. Inspect is the product's own comparison, so the
// guard cannot disagree with what `check` and `update` consider current.
func TestRepoCopiesAreCurrent(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	report, err := Inspect(root, "dev")
	require.NoError(t, err)

	var stale []string
	for _, res := range report.Results {
		// A copied harness folder is a local install detail, not repo content.
		if IsHarnessPath(res.Copy.Path) {
			continue
		}
		switch {
		case res.State != Current:
			stale = append(stale, fmt.Sprintf("%s is %s", res.Copy.Path, res.State))
		case res.Stamp == "":
			stale = append(stale, res.Copy.Path+" has no managed stamp")
		}
	}
	if len(stale) == 0 {
		return
	}
	t.Fatalf(
		"this repo's generated copies are not what the source writes:\n  %s\n"+
			"run `go run ./cmd/good-vibes update` from the repo root and commit the result",
		strings.Join(stale, "\n  "),
	)
}

// TestStampLeavesGuideTextClean checks the embedded skill body the guide prints
// carries no stamp.
func TestStampLeavesGuideTextClean(t *testing.T) {
	t.Parallel()
	copies, err := Copies()
	require.NoError(t, err)
	for _, entry := range copies {
		if entry.Kind != KindSkill {
			continue
		}
		assert.NotContains(t, string(entry.Want), skillStampPrefix, entry.Path)
	}
}
