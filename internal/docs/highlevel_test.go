package docs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/templates"
)

func TestAmendedEntries(t *testing.T) {
	t.Parallel()
	before := `## Run

One execution.

## Lane

One phase's worktree.
_Avoid:_ job

## Gate

The last check.

## Former

A retired name.

## Turn

One model call.
`
	after := `## Run

Two executions.

## Lane

One phase's worktree.

_Avoid:_ job, session

## Formerly

A retired name under a new heading.

## Turn

One    model
call.

## New

A term added later.
`

	assert.Equal(t, []string{"Run", "Lane", "Gate", "Former"},
		docs.AmendedEntries(docs.Entries(before), docs.Entries(after)))
}

func TestEntriesIgnoresFencedHeadings(t *testing.T) {
	t.Parallel()
	body := "# Glossary\n\n```markdown\n## Run\n\nOne execution.\n```\n\n## Lane\n\nOne worktree.\n"
	entries := docs.Entries(body)
	assert.Len(t, entries, 1)
	assert.Equal(t, "Lane", entries[0].Term)
	assert.Equal(t, "One worktree.", entries[0].Body)
}

func TestGuardFile(t *testing.T) {
	t.Parallel()
	cfg := config.HighLevelDoc{Path: "ARCHITECTURE.md", Guard: config.GuardFile}

	if _, blocked := docs.Guard("architecture", cfg, []byte("a\n"), []byte("a\n"), false); blocked {
		t.Fatal("an unchanged file must not be a violation")
	}
	violation, blocked := docs.Guard("architecture", cfg, []byte("a\n"), []byte("b\n"), false)
	assert.True(t, blocked)
	assert.Equal(t, "architecture", violation.Doc)
	assert.Empty(t, violation.Terms)
	assert.Contains(t, violation.Message(), "architecture")

	_, blocked = docs.Guard("architecture", cfg, []byte("a\n"), []byte("b\n"), true)
	assert.False(t, blocked, "an accepted amending change allows the edit")
}

func TestGuardEntries(t *testing.T) {
	t.Parallel()
	cfg := config.HighLevelDoc{Path: "GLOSSARY.md", Guard: config.GuardEntries}
	before := "## Run\n\nOne execution.\n"

	_, blocked := docs.Guard("glossary", cfg, []byte(before), []byte(before+"\n## Lane\n\nOne worktree.\n"), false)
	assert.False(t, blocked, "adding a term is free")

	violation, blocked := docs.Guard("glossary", cfg, []byte(before), []byte("## Run\n\nTwo executions.\n"), false)
	assert.True(t, blocked)
	assert.Equal(t, []string{"Run"}, violation.Terms)
	assert.Contains(t, violation.Message(), "Run")

	_, blocked = docs.Guard("glossary", cfg, []byte(before), []byte("## Run\n\nTwo executions.\n"), true)
	assert.False(t, blocked)
}

func TestGuardOff(t *testing.T) {
	t.Parallel()
	cfg := config.HighLevelDoc{Path: "NOTES.md", Guard: config.GuardOff}
	_, blocked := docs.Guard("notes", cfg, nil, []byte("anything\n"), false)
	assert.False(t, blocked)
}

func TestIsStarter(t *testing.T) {
	t.Parallel()
	starter := []byte("# Architecture\n\n## Overview\n\nv1\n")

	assert.True(t, docs.IsStarter(nil, starter), "an absent file is a starter")
	assert.True(t, docs.IsStarter(starter, starter), "the rendered starter matches")
	assert.True(
		t,
		docs.IsStarter([]byte("# Architecture\n\n## Overview\n\nv1\r\n"), starter),
		"CRLF does not end the exemption",
	)
	assert.True(
		t,
		docs.IsStarter([]byte("#   Architecture\n\n## Overview\n\nv1\n"), starter),
		"a reflow does not end the exemption",
	)
	assert.False(t, docs.IsStarter([]byte("# Architecture\n\n## Overview\n\nv2\n"), starter),
		"one word of real content ends the exemption")
}

func TestGuardOnDiskStarter(t *testing.T) {
	t.Parallel()
	starter, err := templates.HighLevelStarter("architecture", "architecture.md")
	require.NoError(t, err)
	filled := []byte("# Architecture\n\n## Overview\n\nv1\n")

	tests := []struct {
		name       string
		cfg        config.HighLevelDoc
		before     []byte
		after      []byte
		writeAfter bool
		blocked    bool
	}{
		{
			name:       "a starter edited before its first commit is free",
			cfg:        config.HighLevelDoc{Path: "ARCHITECTURE.md", Template: "architecture.md"},
			before:     starter,
			after:      []byte("# Architecture\n\n## Overview\n\nfirst fill\n"),
			writeAfter: true,
		},
		{
			name:       "a file missing before is a starter",
			cfg:        config.HighLevelDoc{Path: "ARCHITECTURE.md", Template: "architecture.md"},
			after:      []byte("# Architecture\n\n## Overview\n\nfirst fill\n"),
			writeAfter: true,
		},
		{
			name:       "an edit to a committed fill is guarded",
			cfg:        config.HighLevelDoc{Path: "ARCHITECTURE.md", Template: "architecture.md"},
			before:     filled,
			after:      []byte("# Architecture\n\n## Overview\n\nv2\n"),
			writeAfter: true,
			blocked:    true,
		},
		{
			name:    "deleting a committed fill is guarded",
			cfg:     config.HighLevelDoc{Path: "ARCHITECTURE.md", Template: "architecture.md"},
			before:  filled,
			blocked: true,
		},
		{
			name:       "no template means every edit is guarded",
			cfg:        config.HighLevelDoc{Path: "ARCHITECTURE.md"},
			before:     starter,
			after:      []byte("# Architecture\n\n## Overview\n\nv1\n"),
			writeAfter: true,
			blocked:    true,
		},
		{
			name:       "no template and no before copy is still guarded",
			cfg:        config.HighLevelDoc{Path: "ARCHITECTURE.md"},
			after:      []byte("# Architecture\n\n## Overview\n\nv1\n"),
			writeAfter: true,
			blocked:    true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			afterPath := filepath.Join(t.TempDir(), "ARCHITECTURE.md")
			if test.writeAfter {
				require.NoError(t, os.WriteFile(afterPath, test.after, 0o600))
			}
			violation, blocked, err := docs.GuardOnDisk(
				"architecture",
				test.cfg,
				test.before,
				afterPath,
				false,
			)
			require.NoError(t, err)
			assert.Equal(t, test.blocked, blocked)
			if test.blocked {
				assert.Contains(t, violation.Message(), "architecture")
			}
		})
	}
}
