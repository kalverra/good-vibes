package docs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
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
